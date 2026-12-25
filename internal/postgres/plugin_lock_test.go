// SPDX-License-Identifier: Apache-2.0

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	dbkitpg "github.com/gopherium/framework/dbkit/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/peterldowns/pgtestdb"

	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/testdb"
)

const (
	// lockTakePrefix starts every error of a plugin migration lock that could not be taken.
	lockTakePrefix = "postgres: take the plugin migration lock: "
	// lockReleasePrefix starts every error of a plugin migration lock that could not be released.
	lockReleasePrefix = "postgres: release the plugin migration lock: "
	// secondTakeWait is how long a test lets a second take wait while the first holds the plugin migration lock.
	secondTakeWait = 300 * time.Millisecond
	// freeLockWait is how long a take may wait for a plugin migration lock that no live session holds.
	freeLockWait = 5 * time.Second
	// shortSessionTimeout is the lock, statement, transaction or idle session timeout the sessions of a test handle get.
	shortSessionTimeout = 2 * time.Second
	// waitPastSessionTimeout is how long a test waits for shortSessionTimeout to pass.
	waitPastSessionTimeout = 3 * time.Second
	// slowUnlockDefinition defines a pg_advisory_unlock that sleeps 10 seconds before it answers true.
	slowUnlockDefinition = "LANGUAGE plpgsql AS $$BEGIN PERFORM pg_sleep(10); RETURN true; END$$"
)

// sessionStartTimeouts holds timeouts the sessions of a test handle start with, each one other than the server's own.
var sessionStartTimeouts = map[string]string{
	"idle_session_timeout": "7s", "lock_timeout": "5s", "statement_timeout": "6s", "transaction_timeout": "8s",
}

// queryStartTracer is a pgx tracer that is called with the context and the text of each query before pgx sends it.
type queryStartTracer func(ctx context.Context, query string)

// TraceQueryStart calls the tracer with ctx and the text of the query that starts, and returns ctx.
func (tracer queryStartTracer) TraceQueryStart(
	ctx context.Context, _ *pgx.Conn, queryStart pgx.TraceQueryStartData,
) context.Context {
	tracer(ctx, queryStart.SQL)
	return ctx
}

// TraceQueryEnd does nothing.
func (queryStartTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// emptyDatabaseAddress returns the address of a new database holding no schema, skipping in short mode.
func emptyDatabaseAddress(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping database test in short mode")
	}
	return testdb.New(t, pgtestdb.NoopMigrator{})
}

// takePluginMigrationLock takes the plugin migration lock of db under ctx and fails t when it cannot.
func takePluginMigrationLock(t *testing.T, ctx context.Context, db *sql.DB) func() error {
	t.Helper()
	unlock, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, db)
	if err != nil {
		t.Fatalf("LockPluginMigrations() error = %v, want the lock taken", err)
	}
	return unlock
}

// lockPluginMigrationsWithUnlockCleanup calls LockPluginMigrations and adds a taken lock's unlock to t's cleanups.
func lockPluginMigrationsWithUnlockCleanup(t *testing.T, ctx context.Context, db *sql.DB) (func() error, error) {
	unlock, err := postgres.LockPluginMigrations(ctx, db)
	if err == nil {
		t.Cleanup(func() { _ = unlock() })
	}
	return unlock, err
}

// checkPluginMigrationLockIsFree fails t unless a session of its own takes the plugin migration lock at address.
func checkPluginMigrationLockIsFree(t *testing.T, address string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock, err := postgres.LockPluginMigrations(ctx, testdb.Open(t, address))
	if err != nil {
		t.Fatalf("LockPluginMigrations() on a session of its own error = %v, want the lock free", err)
	}
	if err := unlock(); err != nil {
		t.Errorf("the unlock of a session of its own error = %v, want nil", err)
	}
}

// checkPooledSessionTimeouts fails t unless the pooled session of db has the timeouts of sessionStartTimeouts.
func checkPooledSessionTimeouts(t *testing.T, db *sql.DB) {
	t.Helper()
	for name, want := range sessionStartTimeouts {
		var got string
		err := db.QueryRowContext(t.Context(), "SELECT current_setting($1)", name).Scan(&got)
		if err != nil || got != want {
			t.Errorf("the pooled session's %s = %q, %v, want %q as the session started", name, got, err, want)
		}
	}
}

// handleWithUnlockReplaced returns a handle on address whose sessions call a public pg_advisory_unlock of definition.
func handleWithUnlockReplaced(t *testing.T, address, definition string) *sql.DB {
	t.Helper()
	statement := "CREATE FUNCTION public.pg_advisory_unlock(key bigint) RETURNS boolean " + definition
	if _, err := testdb.Open(t, address).ExecContext(t.Context(), statement); err != nil {
		t.Fatalf("replacing pg_advisory_unlock: %v", err)
	}
	return handleWithSessionSettings(t, address, map[string]string{"search_path": "public, pg_catalog"})
}

// handleWithSessionSettings returns a handle of one pooled connection on address whose sessions start with settings.
func handleWithSessionSettings(t *testing.T, address string, settings map[string]string) *sql.DB {
	t.Helper()
	return handleOfOneConnection(t, address, func(config *pgxpool.Config) {
		maps.Copy(config.ConnConfig.RuntimeParams, settings)
	})
}

// handleOfOneConnection returns a handle on address over a pool of one connection whose config changeConfig adjusts.
func handleOfOneConnection(t *testing.T, address string, changeConfig func(config *pgxpool.Config)) *sql.DB {
	t.Helper()
	config, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatalf("parsing the handle address: %v", err)
	}
	config.MaxConns = 1
	changeConfig(config)
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatalf("connecting the pool: %v", err)
	}
	t.Cleanup(pool.Close)
	db := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestLockPluginMigrationsMakesASecondTakeWaitUntilTheFirstUnlocks(t *testing.T) {
	t.Parallel()

	db := testdb.Open(t, emptyDatabaseAddress(t))
	firstUnlock := takePluginMigrationLock(t, t.Context(), db)
	secondTakeError := make(chan error, 1)
	var secondUnlock func() error
	go func() {
		unlock, err := lockPluginMigrationsWithUnlockCleanup(t, t.Context(), db)
		secondUnlock = unlock
		secondTakeError <- err
	}()

	select {
	case err := <-secondTakeError:
		t.Fatalf("a second LockPluginMigrations() ended with %v while the first holds the lock, want it to wait", err)
	case <-time.After(secondTakeWait):
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	select {
	case err := <-secondTakeError:
		if err != nil {
			t.Fatalf("a second LockPluginMigrations() after the first unlocked error = %v, want the lock taken", err)
		}
	case <-time.After(freeLockWait):
		t.Fatalf("a second LockPluginMigrations() still waits %v after the first unlocked", freeLockWait)
	}
	if err := secondUnlock(); err != nil {
		t.Errorf("the second unlock error = %v, want nil", err)
	}
}

func TestLockPluginMigrationsWaitsForTheLockAnotherBuildHolds(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	otherBuildConn, err := testdb.Open(t, address).Conn(t.Context())
	if err != nil {
		t.Fatalf("taking a connection: %v", err)
	}
	defer func() { _ = otherBuildConn.Close() }()
	lockQuery := "SELECT pg_advisory_lock(hashtext('core.plugin_migrations'))"
	if _, err := otherBuildConn.ExecContext(t.Context(), lockQuery); err != nil {
		t.Fatalf("taking the plugin migration lock as another build: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), secondTakeWait)
	defer cancel()

	_, err = lockPluginMigrationsWithUnlockCleanup(t, ctx, testdb.Open(t, address))

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("LockPluginMigrations() while another build holds the lock error = %v, want the deadline", err)
	}
}

func TestLockPluginMigrationsEndsAWaitWithItsContext(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	db := testdb.Open(t, address)
	firstUnlock := takePluginMigrationLock(t, t.Context(), db)
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), secondTakeWait)
	defer cancel()

	_, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, db)
	waitTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() past its context error = %v, want the deadline under %q", err, lockTakePrefix)
	}
	if waitTime < secondTakeWait {
		t.Errorf("LockPluginMigrations() gave up after %v, want it to wait out its context of %v", waitTime, secondTakeWait)
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsEndsTheSessionOfATakeWhoseContextEndsBeforeAStatementIsSent(t *testing.T) {
	t.Parallel()

	for name, statementPart := range map[string]string{
		"before the session timeouts are turned off": "set_config",
		"before the lock is asked for":               "pg_advisory_lock",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			address := emptyDatabaseAddress(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			db := handleOfOneConnection(t, address, func(config *pgxpool.Config) {
				maps.Copy(config.ConnConfig.RuntimeParams, sessionStartTimeouts)
				config.ConnConfig.Tracer = queryStartTracer(func(_ context.Context, query string) {
					if strings.Contains(query, statementPart) {
						cancel()
					}
				})
			})

			_, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, db)

			if !errors.Is(err, context.Canceled) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
				t.Errorf("LockPluginMigrations() whose context ends %s error = %v, want %v under %q", name, err,
					context.Canceled, lockTakePrefix)
			}
			checkPooledSessionTimeouts(t, db)
			checkPluginMigrationLockIsFree(t, address)
		})
	}
}

func TestLockPluginMigrationsLetsAPluginRunAndItsRecordCompleteOnAPoolOfTwo(t *testing.T) {
	t.Parallel()

	handle, err := dbkitpg.Open(migratedAddress(t), dbkitpg.Options{MaxConns: 2})
	if err != nil {
		t.Fatalf("opening a handle of two connections: %v", err)
	}
	t.Cleanup(func() { _ = handle.Close() })
	store := postgres.NewPluginStore(handle.Pool)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	filesVersion := versionText(2, "a")

	unlock := takePluginMigrationLock(t, ctx, handle.DB)
	if _, err := store.Versions(ctx); err != nil {
		t.Fatalf("Versions() with the lock held error = %v, want nil", err)
	}
	if _, err := postgres.MigratePlugin(ctx, handle.DB, notesVersionTable, fstest.MapFS{
		"00001_create_items.sql": createItemsFile,
		"00002_create_tags.sql":  createTagsFile,
	}); err != nil {
		t.Fatalf("MigratePlugin() with the lock held error = %v, want nil", err)
	}
	if err := store.Record(ctx, "notes", filesVersion); err != nil {
		t.Fatalf("Record() with the lock held error = %v, want nil", err)
	}
	if err := unlock(); err != nil {
		t.Fatalf("the unlock error = %v, want nil", err)
	}

	if got := recordedFileNumbers(t, handle.DB); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("the plugin version table records the files %v, want 1 and 2", got)
	}
	versions, err := store.Versions(t.Context())
	if want := map[string]string{"notes": filesVersion}; err != nil || !maps.Equal(versions, want) {
		t.Errorf("Versions() = %v, %v, want %v", versions, err, want)
	}
}

func TestLockPluginMigrationsDropsAConnectionWhoseUnlockFails(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ unlockDefinition, wantCause string }{
		"the unlock answers false": {
			unlockDefinition: "LANGUAGE sql AS $$SELECT false$$",
			wantCause:        "the session did not hold the plugin migration lock",
		},
		"the unlock fails": {
			unlockDefinition: "LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'the unlock is rejected'; END$$",
			wantCause:        "ERROR: the unlock is rejected (SQLSTATE P0001)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			address := emptyDatabaseAddress(t)
			unlock := takePluginMigrationLock(t, t.Context(), handleWithUnlockReplaced(t, address, tc.unlockDefinition))

			err := unlock()

			if err == nil || err.Error() != lockReleasePrefix+tc.wantCause {
				t.Errorf("the unlock error = %v when %s, want %q under %q", err, name, tc.wantCause, lockReleasePrefix)
			}
			checkPluginMigrationLockIsFree(t, address)
		})
	}
}

func TestLockPluginMigrationsUnlocksAfterItsContextEnds(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	unlock := takePluginMigrationLock(t, ctx, testdb.Open(t, address))
	cancel()

	if err := unlock(); err != nil {
		t.Errorf("an unlock after the context of the take ended error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsEndsASlowUnlockAtTheDeadlineOfTheTake(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	db := handleWithUnlockReplaced(t, address, slowUnlockDefinition)
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock := takePluginMigrationLock(t, ctx, db)

	startTime := time.Now()
	err := unlock()
	unlockTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("a slow unlock error = %v, want the deadline under %q", err, lockReleasePrefix)
	}
	if unlockTime >= 10*time.Second {
		t.Errorf("a slow unlock ended after %v, want it ended at the deadline of the take, %v after the take began",
			unlockTime, freeLockWait)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsFreesTheLockWhenTheUnlockStartsPastTheDeadlineOfTheTake(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	db := handleWithUnlockReplaced(t, address, slowUnlockDefinition)
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock := takePluginMigrationLock(t, ctx, db)
	<-ctx.Done()

	err := unlock()

	if err != nil {
		t.Errorf("an unlock that starts past the deadline of the take error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsFreesTheLockWhenTheDeadlineOfTheTakePassesBeforeTheUnlockIsSent(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	db := handleOfOneConnection(t, address, func(config *pgxpool.Config) {
		config.ConnConfig.Tracer = queryStartTracer(func(ctx context.Context, query string) {
			if strings.Contains(query, "pg_advisory_unlock") {
				<-ctx.Done()
			}
		})
	})
	ctx, cancel := context.WithTimeout(t.Context(), freeLockWait)
	defer cancel()
	unlock := takePluginMigrationLock(t, ctx, db)

	err := unlock()

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("an unlock whose deadline passes before it is sent error = %v, want the deadline under %q", err,
			lockReleasePrefix)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsWaitsPastTheLockStatementAndTransactionTimeoutsOfItsSession(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	firstUnlock := takePluginMigrationLock(t, t.Context(), testdb.Open(t, address))
	shortTimeoutsDB := handleWithSessionSettings(t, address, map[string]string{
		"lock_timeout":        shortSessionTimeout.String(),
		"statement_timeout":   shortSessionTimeout.String(),
		"transaction_timeout": shortSessionTimeout.String(),
	})
	startTime := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), waitPastSessionTimeout)
	defer cancel()

	_, err := lockPluginMigrationsWithUnlockCleanup(t, ctx, shortTimeoutsDB)
	waitTime := time.Since(startTime)

	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() on sessions with timeouts of %v error = %v, want its own deadline under %q",
			shortSessionTimeout, err, lockTakePrefix)
	}
	if waitTime < waitPastSessionTimeout {
		t.Errorf("LockPluginMigrations() on sessions with timeouts of %v gave up after %v, want it to wait %v",
			shortSessionTimeout, waitTime, waitPastSessionTimeout)
	}
	if err := firstUnlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsKeepsTheLockPastTheIdleSessionTimeoutOfItsSession(t *testing.T) {
	t.Parallel()

	address := emptyDatabaseAddress(t)
	shortIdleTimeoutDB := handleWithSessionSettings(t, address,
		map[string]string{"idle_session_timeout": shortSessionTimeout.String()})
	unlock := takePluginMigrationLock(t, t.Context(), shortIdleTimeoutDB)
	time.Sleep(waitPastSessionTimeout)

	err := unlock()

	if err != nil {
		t.Errorf("an unlock after %v idle on a session with an idle session timeout of %v error = %v, want nil",
			waitPastSessionTimeout, shortSessionTimeout, err)
	}
	checkPluginMigrationLockIsFree(t, address)
}

func TestLockPluginMigrationsLeavesThePooledSessionsWithTheTimeoutsTheyStartedWith(t *testing.T) {
	t.Parallel()

	db := handleWithSessionSettings(t, emptyDatabaseAddress(t), sessionStartTimeouts)
	unlock := takePluginMigrationLock(t, t.Context(), db)

	if err := unlock(); err != nil {
		t.Fatalf("the unlock error = %v, want nil", err)
	}

	checkPooledSessionTimeouts(t, db)
}

func TestLockPluginMigrationsReportsAHandleItCannotUse(t *testing.T) {
	t.Parallel()

	db := testdb.Open(t, emptyDatabaseAddress(t))
	if err := db.Close(); err != nil {
		t.Fatalf("Close() error = %v, want nil", err)
	}

	_, err := postgres.LockPluginMigrations(t.Context(), db)

	if err == nil || !strings.HasPrefix(err.Error(), lockTakePrefix) {
		t.Errorf("LockPluginMigrations() on a closed handle error = %v, want it reported under %q", err, lockTakePrefix)
	}
}

func TestLockPluginMigrationsReportsASecondUnlock(t *testing.T) {
	t.Parallel()

	unlock := takePluginMigrationLock(t, t.Context(), testdb.Open(t, emptyDatabaseAddress(t)))
	if err := unlock(); err != nil {
		t.Fatalf("the first unlock error = %v, want nil", err)
	}

	err := unlock()

	if !errors.Is(err, sql.ErrConnDone) || !strings.HasPrefix(err.Error(), lockReleasePrefix) {
		t.Errorf("a second unlock error = %v, want the closed connection under %q", err, lockReleasePrefix)
	}
}
