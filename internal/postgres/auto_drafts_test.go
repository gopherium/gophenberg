// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/content/contenttest"
	"github.com/gopherium/gophenberg/internal/postgres"
)

// autoDraftVersion is the migration that makes auto-draft a status a content item may hold.
const autoDraftVersion = 32

// databaseBeforeAutoDrafts returns a database before auto-drafts and its migration provider.
func databaseBeforeAutoDrafts(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	database, provider := databaseBeforePauseSteps(t)
	if _, err := provider.UpTo(t.Context(), autoDraftVersion-1); err != nil {
		t.Fatalf("migrating to the shape before auto-drafts: %v", err)
	}
	return database, provider
}

// storedStatuses returns the status of every stored content item in alphabetical order.
func storedStatuses(t *testing.T, database *sql.DB) []string {
	t.Helper()
	var joinedStatuses string
	if err := database.QueryRowContext(t.Context(),
		`SELECT COALESCE(string_agg(status, ',' ORDER BY status), '') FROM core.content`).Scan(&joinedStatuses); err != nil {
		t.Fatalf("reading the statuses: %v", err)
	}
	return strings.Split(joinedStatuses, ",")
}

func TestAutoDraftMigrationAddsTheOneStatus(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeAutoDrafts(t)
	author := insertAuthor(t, database)
	errBefore := insertContent(database, author, "auto-draft", "before", nil)

	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating: %v, want nil", err)
	}

	if code := pgErrorCode(errBefore); code != checkViolation {
		t.Errorf("an auto-draft before the migration = %v with code %q, want %q", errBefore, code, checkViolation)
	}
	if err := insertContent(database, author, "auto-draft", "after", nil); err != nil {
		t.Errorf("an auto-draft after the migration = %v, want nil", err)
	}
}

func TestAutoDraftMigrationDeletesTheAutoDraftsOnTheWayDown(t *testing.T) {
	t.Parallel()

	database, provider := databaseBeforeAutoDrafts(t)
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("migrating: %v, want nil", err)
	}
	author := insertAuthor(t, database)
	publishedAt := time.Now().UTC()
	earlierStatuses := []string{"draft", "pending", "private", "published", "scheduled", "trash"}
	for _, status := range append(slices.Clone(earlierStatuses), "auto-draft") {
		if err := insertContent(database, author, status, "a-"+status, &publishedAt); err != nil {
			t.Fatalf("storing an item with the status %s: %v", status, err)
		}
	}

	if _, err := provider.DownTo(t.Context(), autoDraftVersion-1); err != nil {
		t.Fatalf("migrating down: %v, want nil", err)
	}

	if got := storedStatuses(t, database); !slices.Equal(got, earlierStatuses) {
		t.Errorf("the stored statuses = %v, want %v", got, earlierStatuses)
	}
	err := insertContent(database, author, "auto-draft", "again", nil)
	if code := pgErrorCode(err); code != checkViolation {
		t.Errorf("an auto-draft after the way down = %v with code %q, want %q", err, code, checkViolation)
	}
}

func TestDeleteAutoDraftsKeepsAnAutoDraftSavedMeanwhile(t *testing.T) {
	t.Parallel()

	store, author, pool := newContentStoreWithPool(t)
	hourAgo := time.Now().UTC().Add(-time.Hour)
	savedPost := contenttest.MustCreateAutoDraft(t, store, contenttest.PostType(), "", author, hourAgo)
	unsavedPost := contenttest.MustCreateAutoDraft(t, store, contenttest.PostType(), "", author, hourAgo)
	rival := rivalTransaction(t, pool)
	if _, err := rival.Exec(t.Context(),
		`UPDATE core.content SET status = 'draft' WHERE id = $1`, savedPost.ID); err != nil {
		t.Fatalf("saving the auto-draft: %v", err)
	}
	type answer struct {
		deleted int
		err     error
	}
	answers := make(chan answer, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		deleted, err := store.DeleteAutoDrafts(ctx, time.Now().UTC())
		answers <- answer{deleted, err}
	}()
	waitingOn(t, pool, "%DELETE FROM core.content%")

	if err := rival.Commit(t.Context()); err != nil {
		t.Fatalf("committing the save: %v", err)
	}

	if got := <-answers; got.err != nil || got.deleted != 1 {
		t.Errorf("DeleteAutoDrafts() = %d, %v, want 1 deleted and no error", got.deleted, got.err)
	}
	if !stillStored(t, store, savedPost) || stillStored(t, store, unsavedPost) {
		t.Error("the store lost the wrong items, want the saved one kept and the other one gone")
	}
}

func TestDeleteAutoDraftsReportsDatabaseFailures(t *testing.T) {
	t.Parallel()

	store, _, pool := newContentStoreWithPool(t)
	pool.Close()

	_, err := store.DeleteAutoDrafts(t.Context(), time.Now().UTC())

	if err == nil || !strings.Contains(err.Error(), "postgres: delete auto-drafts") {
		t.Errorf("DeleteAutoDrafts() on a closed pool error = %v, want the delete auto-drafts prefix", err)
	}
}

func TestDeletingATypeKeepsItWhenItsAutoDraftWasSavedMeanwhile(t *testing.T) {
	t.Parallel()

	store, author, pool := newContentStoreWithPool(t)
	types := postgres.NewTypeStore(pool)
	contenttest.StoreType(t, types, "car")
	savedCar := contenttest.MustCreateAutoDraft(t, store, carType(t), "", author, time.Now().UTC())
	rival := rivalTransaction(t, pool)
	for _, statement := range []string{
		`SELECT route_word FROM core.content_types WHERE key = 'car' FOR KEY SHARE`,
		`UPDATE core.content SET status = 'draft' WHERE type = 'car'`,
	} {
		if _, err := rival.Exec(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	answers := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		answers <- types.Delete(ctx, "car")
	}()
	waitingOn(t, pool, "%core.content_types%")

	if err := rival.Commit(t.Context()); err != nil {
		t.Fatalf("committing the save: %v", err)
	}

	if err := <-answers; !errors.Is(err, content.ErrTypeInUse) {
		t.Errorf("Delete() error = %v, want %v", err, content.ErrTypeInUse)
	}
	if !stillStored(t, store, savedCar) {
		t.Error("the saved item is gone, want it kept with its type")
	}
}
