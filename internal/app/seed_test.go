// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/gonsole"
	accounts "github.com/gopherium/framework/gonsole/auth"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/gouncer"
	authkitpg "github.com/gopherium/gouncer/authkit/postgres"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/content/contenttest"
	"github.com/gopherium/gophenberg/internal/media"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/seed"
)

func TestSeedGivesTheAdminTheAdminRole(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()

	held, err := authkitpg.NewUserStore(pool).UserByEmail(t.Context(), seed.AdminEmail)

	if err != nil {
		t.Fatalf("UserByEmail() error = %v, want nil", err)
	}
	if held.Role != role.Admin {
		t.Errorf("role = %q, want the seeded administrator to hold %q", held.Role, role.Admin)
	}
}

func TestSeedCarriesAnAdminAcrossFromBeforeRolesExisted(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := authkitpg.Migrate(t.Context(), databaseURL); err != nil {
		t.Fatalf("migrating the auth schema: %v", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	users := authkitpg.NewUserStore(pool)
	before, err := gouncer.NewUser(seed.AdminEmail, seed.AdminName, seed.AdminPassword)
	if err != nil {
		t.Fatalf("NewUser() error = %v, want nil", err)
	}
	if before.Role != "" {
		t.Fatalf("Role = %q, want an account holding none before the seed runs", before.Role)
	}
	if err := users.CreateUser(t.Context(), before); err != nil {
		t.Fatalf("storing the account that predates roles: %v", err)
	}

	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	held, err := users.UserByEmail(t.Context(), seed.AdminEmail)
	if err != nil {
		t.Fatalf("UserByEmail() error = %v, want nil", err)
	}
	if held.Role != role.Admin {
		t.Errorf("role = %q, want the roleless administrator carried across to %q", held.Role, role.Admin)
	}
	if held.PasswordHash != before.PasswordHash {
		t.Error("password hash changed, want the repair to touch only the role")
	}
}

func TestSeedReportsEachDemoAccountItCreatedOrKept(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t)})
	var first, again strings.Builder
	if err := seedMigrated(t.Context(), env, &first); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}

	if err := seedDemoData(t.Context(), postgresDemoStores(poolOf(t, env)), env, &again); err != nil {
		t.Fatalf("second seedDemoData() error = %v, want nil", err)
	}

	closing := "seeded demo data, an account created above signs in with " + seed.AdminPassword +
		", a kept account keeps its own password\n"
	created := "created " + seed.AdminEmail + "\ncreated " + seed.EditorEmail + "\ncreated " + seed.AuthorEmail +
		"\ncreated " + seed.MemberEmail + "\n"
	kept := "kept " + seed.AdminEmail + "\nkept " + seed.EditorEmail + "\nkept " + seed.AuthorEmail +
		"\nkept " + seed.MemberEmail + "\n"
	if first.String() != created+closing {
		t.Errorf("first seed printed %q, want %q", first.String(), created+closing)
	}
	if again.String() != kept+closing {
		t.Errorf("second seed printed %q, want %q", again.String(), kept+closing)
	}
}

func TestSeedStoresAnAccountUnderEveryRole(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	var stdout strings.Builder
	if err := seedMigrated(t.Context(), testkit.Getenv(env), &stdout); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	users := authkitpg.NewUserStore(pool)

	for _, email := range []string{seed.EditorEmail, seed.AuthorEmail, seed.MemberEmail} {
		if !strings.Contains(stdout.String(), email) {
			t.Errorf("output = %q, want it to name the seeded %q", stdout.String(), email)
		}
	}
	for email, want := range map[string]string{
		seed.AdminEmail:  role.Admin,
		seed.EditorEmail: role.Editor,
		seed.AuthorEmail: role.Author,
		seed.MemberEmail: role.Member,
	} {
		held, err := users.UserByEmail(t.Context(), email)
		if err != nil {
			t.Fatalf("UserByEmail(%q) error = %v, want nil", email, err)
		}
		if held.Role != want {
			t.Errorf("%q holds %q, want %q", email, held.Role, want)
		}
	}
}

// execSQL runs statement against the database at databaseURL.
func execSQL(t *testing.T, databaseURL, statement string) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(t.Context(), statement); err != nil {
		t.Fatalf("exec %q: %v", statement, err)
	}
}

// seededCounts returns the seeded posts of each status.
func seededCounts(t *testing.T, databaseURL string) map[content.Status]int {
	t.Helper()
	return seededCountsOf(t, databaseURL, content.TypePost)
}

// seededCountsOf returns the seeded items of the type in each status.
func seededCountsOf(t *testing.T, databaseURL, typeKey string) map[content.Status]int {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	rows, err := pool.Query(t.Context(),
		"SELECT status, count(*) FROM core.content WHERE type = $1 GROUP BY status", typeKey)
	if err != nil {
		t.Fatalf("counting the seeded items: %v", err)
	}
	defer rows.Close()
	counts := map[content.Status]int{}
	for rows.Next() {
		var status string
		var total int
		if err := rows.Scan(&status, &total); err != nil {
			t.Fatalf("reading a seeded count: %v", err)
		}
		counts[content.Status(status)] = total
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading the seeded counts: %v", err)
	}
	return counts
}

func TestSeedStoresTheDemoPosts(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	var stdout strings.Builder

	if err := seedMigrated(t.Context(), testkit.Getenv(env), &stdout); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	counts := seededCounts(t, databaseURL)
	if want := seed.DemoStatuses(); !maps.Equal(counts, want) {
		t.Errorf("counts = %v, want %v", counts, want)
	}
	if !strings.Contains(stdout.String(), seed.AdminEmail) {
		t.Errorf("output = %q, want the admin credentials", stdout.String())
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	first := seededCounts(t, databaseURL)
	var stdout strings.Builder

	if err := seedMigrated(t.Context(), testkit.Getenv(env), &stdout); err != nil {
		t.Fatalf("second seedMigrated() error = %v, want nil", err)
	}

	second := seededCounts(t, databaseURL)
	for status, total := range first {
		if second[status] != total {
			t.Errorf("counts[%q] = %d after reseeding, want %d", status, second[status], total)
		}
	}
	if !strings.Contains(stdout.String(), "kept "+seed.AdminEmail) {
		t.Errorf("output = %q, want it to report the existing admin", stdout.String())
	}
}

func TestSeedStoresTheDemoMediaInTheDataFolderWhenNothingNamesAMediaFolder(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	dataDir := t.TempDir()
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL, "GOPHENBERG_DATA_DIR": dataDir}

	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	items, total, err := postgres.NewMediaStore(pool).List(t.Context(), media.Filter{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}
	if total != 12 {
		t.Fatalf("stored media = %d, want the eleven demo pictures and the document", total)
	}
	mediaDir := filepath.Join(dataDir, "data", "media")
	documentCount := 0
	authorNames := make(map[string]bool)
	for _, item := range items {
		authorNames[item.AuthorName] = true
		if _, err := os.Stat(filepath.Join(mediaDir, filepath.FromSlash(item.File))); err != nil {
			t.Errorf("the file of %q is missing from the media folder of the data folder: %v", item.Title, err)
		}
		if item.Type != media.TypeImage {
			documentCount++
			continue
		}
		if item.AltText == "" {
			t.Errorf("%q carries no alt text, want every demo picture described", item.Title)
		}
		if len(item.Sizes) == 0 {
			t.Errorf("%q carries no sub-sizes, want them derived by the pipeline", item.Title)
		}
	}
	if documentCount != 1 {
		t.Errorf("stored %d documents, want the one demo document", documentCount)
	}
	if len(authorNames) != 3 {
		t.Errorf("the demo media names %d authors, want the three demo accounts", len(authorNames))
	}
}

func TestSeedReportsAFailingMediaDirectory(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("in the way"), 0o644); err != nil {
		t.Fatalf("planting the blocking file: %v", err)
	}
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL, "GOPHENBERG_MEDIA_DIR": blocked}

	err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard)

	if err == nil {
		t.Error("seedMigrated() into a blocked media directory error = nil, want a failure")
	}
}

func TestSeedStoresBlockContent(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()

	posts, total, err := postgres.NewContentStore(pool).List(
		t.Context(),
		content.Filter{Type: content.TypePost, Statuses: []content.Status{content.StatusPublished}, Page: 1, PerPage: 10},
	)

	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}
	if total != 23 || len(posts) != 10 {
		t.Fatalf("published posts = %d of %d, want a full page of 23", len(posts), total)
	}
	stored, err := postgres.NewContentStore(pool).ByID(t.Context(), posts[0].ID)
	if err != nil {
		t.Fatalf("ByID() error = %v, want nil", err)
	}
	if !strings.Contains(stored.Content, "<!-- wp:") {
		t.Errorf("content = %q, want serialized block markup", stored.Content)
	}
	if stored.PublishedAt == nil {
		t.Error("PublishedAt = nil, want a published post to carry its date")
	}
}

// applySteps applies every schema step the migrate command takes to the PostgreSQL database getenv names.
func applySteps(ctx context.Context, getenv func(string) string) error {
	for _, step := range migrations(getenv) {
		if err := step.Apply(ctx, getenv("GOPHENBERG_DATABASE_URL"), nil); err != nil {
			return err
		}
	}
	return nil
}

// seedMigrated applies every schema step to the database getenv names, then stores the demo data on a pool there.
func seedMigrated(ctx context.Context, getenv func(string) string, stdout io.Writer) error {
	if err := applySteps(ctx, getenv); err != nil {
		return err
	}
	handle, err := openPostgres(settingsEnv(getenv), getenv("GOPHENBERG_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() { _ = handle.Close() }()
	return seedDemoData(ctx, postgresDemoStores(handle.Pool), getenv, stdout)
}

// postgresDemoStores returns the PostgreSQL stores over pool the demo data set is stored through.
func postgresDemoStores(pool *pgxpool.Pool) demoStores {
	return demoStores{
		users: authkitpg.NewUserStore(pool), types: postgres.NewTypeStore(pool), content: postgres.NewContentStore(pool),
		settings: postgres.NewSettingStore(pool), media: postgres.NewMediaStore(pool),
	}
}

// poolOf returns a capped pool on the database getenv names, closed when t ends.
func poolOf(t *testing.T, getenv func(string) string) *pgxpool.Pool {
	t.Helper()
	handle, err := openPostgres(settingsEnv(getenv), getenv("GOPHENBERG_DATABASE_URL"))
	if err != nil {
		t.Fatalf("openPostgres() error = %v, want a pool", err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	return handle.Pool
}

// composedSite applies every schema step to the database getenv names and composes the site the way a run does.
func composedSite(t *testing.T, getenv func(string) string) (gonsole.Program, gonsole.Loaded) {
	t.Helper()
	if err := applySteps(t.Context(), getenv); err != nil {
		t.Fatalf("applySteps() error = %v, want nil", err)
	}
	program := Program(getenv, noPlugins)
	loaded, err := program.Plugins(t.Context(), gonsole.Call{Env: settingsEnv(getenv)})
	if err != nil {
		t.Fatalf("Plugins() error = %v, want the site composed", err)
	}
	return program, loaded
}

func TestSeedStoresTheDemoDataThroughTheSiteTheRunComposed(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	program, loaded := composedSite(t, testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}))
	t.Cleanup(func() { _ = loaded.Release(context.WithoutCancel(t.Context())) })

	err := program.Seed(t.Context(), gonsole.Call{Env: settingsEnv(testkit.Getenv(nil)), Stdout: io.Discard})

	if counts := seededCounts(t, databaseURL); err != nil || !maps.Equal(counts, seed.DemoStatuses()) {
		t.Errorf("Seed() with no database setting of its own = %v with the posts %v, want the demo data stored "+
			"through the site the run composed", err, counts)
	}
}

func TestSeedOpensNoPoolOfItsOwn(t *testing.T) {
	t.Parallel()

	getenv := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t)})
	program, loaded := composedSite(t, getenv)
	if err := loaded.Release(t.Context()); err != nil {
		t.Fatalf("Release() error = %v, want the site closed", err)
	}

	err := program.Seed(t.Context(), gonsole.Call{Env: settingsEnv(getenv), Stdout: io.Discard})

	if err == nil || !strings.Contains(err.Error(), "closed pool") {
		t.Errorf("Seed() after the site closed = %v, want the closed pool of the site, not a pool of its own", err)
	}
}

func TestSeedYesValidatesItsEnvironment(t *testing.T) {
	t.Parallel()

	tests := map[string]map[string]string{
		"missing database url": {},
		"malformed database url": {
			"GOPHENBERG_DATABASE_URL": "not a url \x00",
		},
		"unreachable database": {
			"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
		},
	}

	for testName, env := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			got := testkit.Run(t, Program(testkit.Getenv(env), noPlugins), "", "seed", "-yes")

			if got.Code != gonsole.ExitFailed {
				t.Errorf("seed -yes = %d with stderr %q, want 1", got.Code, got.Stderr)
			}
		})
	}
}

func TestSeedYesNamesTheDatabaseSettingItCannotUse(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		env  map[string]string
		want string
	}{
		"no database address": {map[string]string{}, "gophenberg: GOPHENBERG_DATABASE_URL is required\n"},
		"a database address it cannot parse": {
			map[string]string{"GOPHENBERG_DATABASE_URL": "not a url \x00"},
			"gophenberg: migrate accounts: GOPHENBERG_DATABASE_URL: " + dbkit.ErrAddress.Error() +
				": pgx cannot parse the address or one of its settings\n",
		},
		"a pool cap in the database address": {
			map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL + "&pool_max_conns=4"},
			"gophenberg: migrate accounts: " + poolSettingError("pool_max_conns") + "\n",
		},
		"a connection cap of one": {
			map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL, "GOPHENBERG_DATABASE_MAX_CONNS": "1"},
			"gophenberg: migrate accounts: GOPHENBERG_DATABASE_MAX_CONNS: must be 2 or more, got \"1\"\n",
		},
	}
	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			got := testkit.Run(t, Program(testkit.Getenv(tc.env), noPlugins), "", "seed", "-yes")

			if got.Code != gonsole.ExitFailed || got.Stderr != tc.want {
				t.Errorf("seed -yes = %d with stderr %q, want 1 and %q", got.Code, got.Stderr, tc.want)
			}
		})
	}
}

func TestSeedYesReadsAPaddedDatabaseAddress(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": "  " + emptyDatabaseURL(t) + "  "})

	got := testkit.Run(t, Program(env, noPlugins), "", "seed", "-yes")

	if got.Code != gonsole.ExitDone {
		t.Errorf("seed -yes over a padded address = %d with stderr %q, want 0", got.Code, got.Stderr)
	}
}

func TestSeedYesReportsMigrationFailures(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	execSQL(t, databaseURL, "CREATE SCHEMA core")
	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL})

	got := testkit.Run(t, Program(env, noPlugins), "", "seed", "-yes")

	if got.Code != gonsole.ExitFailed {
		t.Errorf("seed -yes over a conflicting schema = %d with stderr %q, want 1", got.Code, got.Stderr)
	}
}

func TestSeedLeavesTheSchemaToTheCommandLine(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	getenv := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL})

	err := seedDemoData(t.Context(), postgresDemoStores(poolOf(t, getenv)), getenv, io.Discard)

	if held := schemaHeld(t, databaseURL, "core"); err == nil || held {
		t.Errorf("seedDemoData() over an empty database = %v with the core schema held %v, want a failure and no schema",
			err, held)
	}
}

func TestSeedLeavesTheDevelopmentWarningToTheCommandLine(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t)})

	got := testkit.Run(t, Program(env, noPlugins), "", "seed", "-yes")

	if got.Code != gonsole.ExitDone || strings.Count(got.Stdout+got.Stderr, "development only") != 1 ||
		!strings.Contains(got.Stderr, "demo data is for development only") {
		t.Errorf("seed -yes = %d, stdout %q, stderr %q, want 0 and one development warning on stderr",
			got.Code, got.Stdout, got.Stderr)
	}
}

func TestSeedReportsAFieldDepthItCannotStand(t *testing.T) {
	t.Parallel()

	getenv := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
		"GOPHENBERG_FIELD_DEPTH":  "0",
	})

	err := seedDemoData(t.Context(), postgresDemoStores(poolOf(t, getenv)), getenv, io.Discard)

	if err == nil || !strings.Contains(err.Error(), "GOPHENBERG_FIELD_DEPTH") {
		t.Errorf("seedDemoData() error = %v, want GOPHENBERG_FIELD_DEPTH refused", err)
	}
}

func TestSeedReportsDemoFieldsDeeperThanTheFieldDepthAllows(t *testing.T) {
	t.Parallel()

	err := seedMigrated(t.Context(), testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t),
		"GOPHENBERG_FIELD_DEPTH":  "1",
	}), io.Discard)

	if !errors.Is(err, content.ErrFieldTooDeep) {
		t.Errorf("seedMigrated() error = %v, want the demo layouts refused past one container", err)
	}
}

func TestSeedReportsAdminFailures(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DROP TABLE auth.users CASCADE")

	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err == nil {
		t.Error("seed() without the users table error = nil, want a failure")
	}
}

func TestSeedReportsContentFailures(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DROP TABLE core.content CASCADE")

	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err == nil {
		t.Error("seed() without the content table error = nil, want a failure")
	}
}

// seededTypes returns the registry the seeding left behind.
func seededTypes(t *testing.T, databaseURL string) []content.Type {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	registered, err := postgres.NewTypeStore(pool).List(t.Context())
	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}
	return registered
}

// seededAddress returns the address the seeding stored content at.
func seededAddress(t *testing.T, databaseURL, title string) string {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	var path string
	row := pool.QueryRow(t.Context(), `SELECT path FROM core.content WHERE title = $1`, title)
	if err := row.Scan(&path); err != nil {
		t.Fatalf("reading the address of %q: %v", title, err)
	}
	return path
}

func TestSeedRegistersThePageType(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	var stdout strings.Builder

	if err := seedMigrated(t.Context(), testkit.Getenv(env), &stdout); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	registered := seededTypes(t, databaseURL)
	var page content.Type
	for _, listed := range registered {
		if listed.Key == "page" {
			page = listed
		}
	}
	if page.Key != "page" {
		t.Fatalf("registry = %v, want a page type beside the built-in post type", registered)
	}
	if page.RouteWord != "pages" || !page.Hierarchical {
		t.Errorf("page = %+v, want it nesting under pages", page)
	}
	if page.Default {
		t.Error("the page type carries the default flag, want the post type to keep the root")
	}
}

func TestSeedDescribesTheTypesItRegisters(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}

	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	if described, want := descriptionsOf(seededTypes(t, databaseURL)), demoDescriptions(); !maps.Equal(described, want) {
		t.Errorf("descriptions = %v, want %v", described, want)
	}
}

// descriptionsOf returns the description of each type, by key.
func descriptionsOf(types []content.Type) map[string]string {
	described := make(map[string]string, len(types))
	for _, listed := range types {
		described[listed.Key] = listed.Description
	}
	return described
}

// demoDescriptions returns the description of each type the seed registers, by key.
func demoDescriptions() map[string]string {
	return map[string]string{
		content.TypePost:     "Manage the posts on this site.",
		seed.PageTypeKey:     "Manage the pages on this site.",
		seed.CategoryTypeKey: "Manage the categories on this site.",
	}
}

func TestSeedStoresAPageHoldingAChild(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	var stdout strings.Builder

	if err := seedMigrated(t.Context(), testkit.Getenv(env), &stdout); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	if got := seededAddress(t, databaseURL, "About"); got != "pages/about" {
		t.Errorf("About answers at %q, want %q", got, "pages/about")
	}
	if got := seededAddress(t, databaseURL, "Team"); got != "pages/about/team" {
		t.Errorf("Team answers at %q, want %q", got, "pages/about/team")
	}
	if got := seededAddress(t, databaseURL, "Volunteers"); got != "pages/about/team/volunteers" {
		t.Errorf("Volunteers answers at %q, want %q", got, "pages/about/team/volunteers")
	}
}

func TestSeedListsThePostsOfEveryDemoAccountByName(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	if err := seedMigrated(t.Context(), testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}),
		io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()

	posts, _, err := postgres.NewContentStore(pool).List(t.Context(), content.Filter{
		Type: content.TypePost, OrderBy: content.OrderByAuthor, Order: content.OrderAsc, Page: 1, PerPage: 100,
	})

	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}
	var named []string
	for _, post := range posts {
		if !slices.Contains(named, post.AuthorName) {
			named = append(named, post.AuthorName)
		}
	}
	if want := []string{seed.AdminName, seed.AuthorName, seed.EditorName}; !slices.Equal(named, want) {
		t.Errorf("authors = %v, want every demo account in name order %v", named, want)
	}
}

func TestSeedKeepsAPageInTheTrashBesideThePosts(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	if err := seedMigrated(t.Context(), testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}),
		io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	counts := seededCountsOf(t, databaseURL, seed.PageTypeKey)

	if counts[content.StatusTrash] != 1 || counts[content.StatusPublished] != 3 {
		t.Errorf("page counts = %v, want three published pages and one in the trash", counts)
	}
}

func TestSeedFeaturesSomePostsThroughAListedSwitch(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	if err := seedMigrated(t.Context(), testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}),
		io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()

	_, featured, err := postgres.NewContentStore(pool).List(t.Context(), content.Filter{
		Type: content.TypePost, Fields: map[string]any{seed.FeaturedFieldKey: true}, Page: 1, PerPage: 10,
	})

	if err != nil {
		t.Fatalf("List() error = %v, want nil", err)
	}
	if featured != 5 {
		t.Errorf("featured posts = %d, want 5", featured)
	}
}

// refusingUserStore is a user store that refuses to store an account.
type refusingUserStore struct {
	gouncer.Store
}

// UserByEmail reports that no account carries the email.
func (refusingUserStore) UserByEmail(context.Context, string) (gouncer.User, error) {
	return gouncer.User{}, gouncer.ErrUserNotFound
}

// CreateUser refuses to store the account.
func (refusingUserStore) CreateUser(context.Context, gouncer.User) error {
	return context.DeadlineExceeded
}

func TestSeedNamesTheDemoAccountItCouldNotStore(t *testing.T) {
	t.Parallel()

	err := accounts.EnsureAccounts(t.Context(), refusingUserStore{}, demoAccounts(), io.Discard)

	if err == nil || !strings.Contains(err.Error(), seed.AdminEmail) {
		t.Errorf("EnsureAccounts() error = %v, want the admin demo account named", err)
	}
}

func TestDemoAccountsHoldEveryCoreRoleUnderOnePassword(t *testing.T) {
	t.Parallel()

	var roles []string
	for _, account := range demoAccounts() {
		roles = append(roles, account.Role)
		if account.Password != seed.AdminPassword {
			t.Errorf("%s signs in with %q, want the demo password", account.Email, account.Password)
		}
	}

	if core := []string{role.Admin, role.Editor, role.Author, role.Member}; !slices.Equal(roles, core) {
		t.Errorf("demo accounts hold %v, want one account under each core role %v", roles, core)
	}
}

func TestSeedReportsContentItCannotRegister(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DROP TABLE core.content_types CASCADE")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the missing registry reported")
	}
}

func TestSeedReportsAnAccountItCannotStore(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content WHERE author_id = "+
		"(SELECT id FROM auth.users WHERE email = '"+seed.EditorEmail+"')")
	execSQL(t, databaseURL, "DELETE FROM auth.users WHERE email = '"+seed.EditorEmail+"'")
	execSQL(t, databaseURL,
		"ALTER TABLE auth.users ADD CONSTRAINT no_editor CHECK (email <> '"+seed.EditorEmail+"')")

	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err == nil {
		t.Error("seedMigrated() error = nil, want the refused account reported")
	}
}

func TestSeedReportsCategoriesItCannotStore(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content WHERE type = 'category'")
	execSQL(t, databaseURL,
		"ALTER TABLE core.content ADD CONSTRAINT no_categories CHECK (type <> 'category')")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the refused category reported")
	}
}

func TestSeedReportsPagesItCannotStore(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content WHERE type = 'page'")
	execSQL(t, databaseURL, "ALTER TABLE core.content ADD CONSTRAINT no_pages CHECK (type <> 'page')")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the refused page reported")
	}
}

func TestSeedReportsContainersItCannotDeclare(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content_fields WHERE key IN ('team', 'name', 'role')")
	execSQL(t, databaseURL,
		"ALTER TABLE core.content_fields ADD CONSTRAINT no_team CHECK (key <> 'team')")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the refused container reported")
	}
}

func TestSeedReportsAFlexibleItCannotDeclare(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content_fields WHERE key IN ('features', 'hero', 'quote')")
	execSQL(t, databaseURL,
		"ALTER TABLE core.content_fields ADD CONSTRAINT no_features CHECK (key <> 'features')")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the refused flexible reported")
	}
}

func TestSeedReportsAConditionItCannotDeclare(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content_fields WHERE key IN ('on-sale', 'sale-note')")
	execSQL(t, databaseURL,
		"ALTER TABLE core.content_fields ADD CONSTRAINT no_on_sale CHECK (key <> 'on-sale')")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the refused condition reported")
	}
}

func TestSeedReportsAFeaturedSwitchItCannotDeclare(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("first seedMigrated() error = %v, want nil", err)
	}
	execSQL(t, databaseURL, "DELETE FROM core.content_fields WHERE key = '"+seed.FeaturedFieldKey+"'")
	execSQL(t, databaseURL,
		"ALTER TABLE core.content_fields ADD CONSTRAINT no_featured CHECK (key <> '"+seed.FeaturedFieldKey+"')")

	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()

	if err := seedDemoContent(t.Context(), postgresDemoStores(pool), content.DefaultFieldDepth); err == nil {
		t.Error("seedDemoContent() error = nil, want the refused switch reported")
	}
}

func TestSeedStandsTheBacklinksFieldOnARelationTheRegistryResolves(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)
	env := map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}
	if err := seedMigrated(t.Context(), testkit.Getenv(env), io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer pool.Close()
	types := content.NewRegistry(postgres.NewTypeStore(pool))

	held, groups, listed := seededBacklinks(t, types)

	holder, found := groupHolding(groups, held.Key)
	if !found {
		t.Fatalf("no group holds %s, so nothing would list what points at a category", held.Key)
	}
	source, err := content.BacklinksSource(groups, listed, holder, held, types.Params(t.Context()))
	if err != nil {
		t.Fatalf("BacklinksSource() error = %v, want the relation the seeded field reads", err)
	}
	if source.Key != seed.CategoriesFieldKey {
		t.Errorf("BacklinksSource() = %q, want %q", source.Key, seed.CategoriesFieldKey)
	}
}

// seededBacklinks returns the seeded backlinks field with the stored groups and types behind it.
func seededBacklinks(t *testing.T, types *content.Registry) (content.Field, []content.Group, []content.Type) {
	t.Helper()
	categoryType, err := types.ByKey(t.Context(), seed.CategoryTypeKey)
	if err != nil {
		t.Fatalf("ByKey() error = %v, want the seeded category type", err)
	}
	groups, err := types.Groups(t.Context())
	if err != nil {
		t.Fatalf("Groups() error = %v, want the seeded groups", err)
	}
	listed, err := types.All(t.Context())
	if err != nil {
		t.Fatalf("All() error = %v, want the seeded types", err)
	}
	for _, f := range categoryType.Fields {
		if f.Key == seed.PostsFiledFieldKey {
			return f, groups, listed
		}
	}
	t.Fatalf("the category carries %+v, want the seeded %s", categoryType.Fields, seed.PostsFiledFieldKey)
	return content.Field{}, nil, nil
}

// groupHolding returns the group declaring the field key, or reports that none does.
func groupHolding(groups []content.Group, key string) (content.Group, bool) {
	for _, g := range groups {
		for _, f := range g.Fields {
			if f.Key == key {
				return g, true
			}
		}
	}
	return content.Group{}, false
}

func TestSeedDeclaresTheDemoFieldsInOneGroupPerType(t *testing.T) {
	t.Parallel()

	databaseURL := emptyDatabaseURL(t)

	if err := seedMigrated(t.Context(), testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": databaseURL}),
		io.Discard); err != nil {
		t.Fatalf("seedMigrated() error = %v, want nil", err)
	}

	if got, want := seededGroupShapes(t, databaseURL), demoGroupShapes(); !reflect.DeepEqual(got, want) {
		t.Errorf("stored groups = %+v, want %+v", got, want)
	}
}

// demoGroupShapes returns what the seed stores of every field group, in position order.
func demoGroupShapes() []seededGroupShape {
	return []seededGroupShape{{
		Key: "post-fields", Title: "Post fields", Location: locatedOn(content.TypePost), Position: 1, Active: true,
		Fields: []string{
			seed.FeaturedFieldKey, seed.CategoriesFieldKey, seed.TeamFieldKey, seed.FeaturesFieldKey,
			seed.OnSaleFieldKey, seed.SaleNoteFieldKey,
		},
	}, {
		Key: "category-fields", Title: "Category fields", Location: locatedOn(seed.CategoryTypeKey), Position: 2,
		Active: true, Fields: []string{seed.PostsFiledFieldKey},
	}}
}

// seededGroupShape is what the seeding stored of one field group, apart from its identity and dates.
type seededGroupShape struct {
	Key      string
	Title    string
	Location content.Rules
	Position int
	Active   bool
	Origin   string
	Fields   []string
}

// seededGroupShapes returns what the seeding stored of every field group, in position order.
func seededGroupShapes(t *testing.T, databaseURL string) []seededGroupShape {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), databaseURL)
	if err != nil {
		t.Fatalf("connecting pool: %v", err)
	}
	defer pool.Close()
	groups, err := postgres.NewTypeStore(pool).ListGroups(t.Context())
	if err != nil {
		t.Fatalf("ListGroups() error = %v, want nil", err)
	}
	return groupShapesOf(groups)
}

// groupShapesOf returns what each group holds apart from its identity and dates, in the order given.
func groupShapesOf(groups []content.Group) []seededGroupShape {
	shapes := make([]seededGroupShape, len(groups))
	for i, g := range groups {
		keys := make([]string, len(g.Fields))
		for j, f := range g.Fields {
			keys[j] = f.Key
		}
		shapes[i] = seededGroupShape{
			Key: g.Key, Title: g.Title, Location: g.Location, Position: g.Position,
			Active: g.Active, Origin: g.Origin, Fields: keys,
		}
	}
	return shapes
}

// locatedOn is the shared fixture under the name these tests use.
var locatedOn = contenttest.LocationOf
