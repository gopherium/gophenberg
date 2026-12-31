// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"database/sql"
	"maps"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"
)

const (
	// autoDraftVersion is the migration that makes auto-draft a status a content item may hold.
	autoDraftVersion = 32
	// writerID is the account that wrote every item of the migration tests.
	writerID = "019a0000-0000-7000-8000-000000000001"
)

// coreProvider returns a goose provider over the core migrations, those written in Go included.
func coreProvider(t *testing.T, database *sql.DB) *goose.Provider {
	t.Helper()
	provider, err := goose.NewProvider(goose.DialectSQLite3, database, migrationSource, goose.WithTableName(versionTable),
		goose.WithDisableGlobalRegistry(true), goose.WithGoMigrations(goMigrations()...))
	if err != nil {
		t.Fatalf("building the migration provider: %v", err)
	}
	return provider
}

// databaseBeforeAutoDrafts returns a database with one account before auto-drafts and its migration provider.
func databaseBeforeAutoDrafts(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	database, provider := databaseBeforePauseSteps(t)
	if _, err := database.ExecContext(t.Context(), `INSERT INTO auth_users
		(id, email, name, password_hash, disabled, created_at)
		VALUES (?, 'maria@example.com', 'Maria Perez', 'placeholder-hash', 0, 1)`, writerID); err != nil {
		t.Fatalf("storing the account: %v", err)
	}
	if _, err := provider.UpTo(t.Context(), autoDraftVersion-1); err != nil {
		t.Fatalf("migrating to the shape before auto-drafts: %v", err)
	}
	return database, provider
}

// insertPost stores a dated post with the status under the parent, its id standing as its slug and address.
func insertPost(t *testing.T, database *sql.DB, id, status string, parentID *string) error {
	t.Helper()
	_, err := database.ExecContext(t.Context(), `INSERT INTO core_content
		(id, type, status, slug, author_id, published_at, created_at, updated_at, parent_id, path)
		VALUES (?1, 'post', ?2, ?1, ?3, 1, 1, 1, ?4, ?1)`, id, status, writerID, parentID)
	return err
}

// mustInsertPosts stores a post for each id with its status, failing the test on an error.
func mustInsertPosts(t *testing.T, database *sql.DB, statuses map[string]string) {
	t.Helper()
	for id, status := range statuses {
		if err := insertPost(t, database, id, status, nil); err != nil {
			t.Fatalf("storing the post %s with the status %s: %v", id, status, err)
		}
	}
}

// storedStatuses returns the status of every stored post by its id.
func storedStatuses(t *testing.T, database *sql.DB) map[string]string {
	t.Helper()
	rows, err := database.QueryContext(t.Context(), "SELECT id, status FROM core_content")
	if err != nil {
		t.Fatalf("reading the posts: %v", err)
	}
	defer func() { _ = rows.Close() }()
	statuses := make(map[string]string)
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			t.Fatalf("reading a post: %v", err)
		}
		statuses[id] = status
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading the posts: %v", err)
	}
	return statuses
}

func TestAutoDraftMigrationKeepsEachPostWithItsChildAndRevision(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeAutoDrafts(t)
	mustInsertPosts(t, database, map[string]string{"parent": "draft"})
	parentID := "parent"
	if err := insertPost(t, database, "child", "pending", &parentID); err != nil {
		t.Fatalf("storing the child: %v", err)
	}
	const insertRevision = `INSERT INTO core_content_revisions (id, content_id, kind, author_id, created_at)
		VALUES ('revision', 'parent', 'revision', ?, 1)`
	if _, err := database.ExecContext(t.Context(), insertRevision, writerID); err != nil {
		t.Fatalf("storing the revision: %v", err)
	}

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating the stored posts: %v, want nil", err)
	}

	want := map[string]string{"parent": "draft", "child": "pending"}
	if got := storedStatuses(t, database); !maps.Equal(got, want) {
		t.Errorf("the stored posts = %v, want %v", got, want)
	}
	var revisions int
	err := database.QueryRowContext(t.Context(), "SELECT count(*) FROM core_content_revisions").Scan(&revisions)
	if err != nil || revisions != 1 {
		t.Errorf("%d revisions are stored (%v), want the one kept", revisions, err)
	}
}

func TestAutoDraftMigrationAddsTheOneStatus(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeAutoDrafts(t)
	errBefore := insertPost(t, database, "before", "auto-draft", nil)

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating: %v, want nil", err)
	}

	if errBefore == nil || !strings.Contains(errBefore.Error(), "content_status_check") {
		t.Errorf("an auto-draft before the migration = %v, want one naming content_status_check", errBefore)
	}
	if err := insertPost(t, database, "after", "auto-draft", nil); err != nil {
		t.Errorf("an auto-draft after the migration = %v, want nil", err)
	}
	errUnknownStatus := insertPost(t, database, "unknown", "archived", nil)
	if errUnknownStatus == nil || !strings.Contains(errUnknownStatus.Error(), "content_status_check") {
		t.Errorf("an unknown status after the migration = %v, want one naming content_status_check", errUnknownStatus)
	}
}

func TestAutoDraftMigrationDeletesTheAutoDraftsOnTheWayDown(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeAutoDrafts(t)
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating: %v, want nil", err)
	}
	earlierStatuses := map[string]string{
		"first": "draft", "second": "pending", "third": "private",
		"fourth": "scheduled", "fifth": "published", "sixth": "trash",
	}
	mustInsertPosts(t, database, earlierStatuses)
	mustInsertPosts(t, database, map[string]string{"new": "auto-draft"})

	if _, err := provider.DownTo(t.Context(), autoDraftVersion-1); err != nil {
		t.Fatalf("migrating down: %v, want nil", err)
	}

	if got := storedStatuses(t, database); !maps.Equal(got, earlierStatuses) {
		t.Errorf("the stored posts = %v, want %v", got, earlierStatuses)
	}
	err := insertPost(t, database, "again", "auto-draft", nil)
	if err == nil || !strings.Contains(err.Error(), "content_status_check") {
		t.Errorf("an auto-draft after the way down = %v, want one naming content_status_check", err)
	}
}

func TestAutoDraftMigrationReportsAStatementThatFails(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeAutoDrafts(t)
	if _, err := database.ExecContext(t.Context(),
		"ALTER TABLE core_content DROP CONSTRAINT content_status_check"); err != nil {
		t.Fatalf("dropping the check: %v", err)
	}

	_, err := provider.Up(t.Context())

	if err == nil || !strings.Contains(err.Error(), "content_status_check") {
		t.Errorf("migrating a table without the check = %v, want an error naming content_status_check", err)
	}
}
