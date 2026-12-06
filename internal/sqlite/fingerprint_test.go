// SPDX-License-Identifier: Apache-2.0

package sqlite_test

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gopherium/gouncer"
	authkitsqlite "github.com/gopherium/gouncer/authkit/sqlite"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/update"
)

const (
	// updateCheckTimeout is how long an update check of these tests waits for its update site and its store.
	updateCheckTimeout = 5 * time.Second
	// updateSerials is the text an update check stores for the serials it took.
	updateSerials = `{"keys":{"https://updates.example.com":5},"index":{"https://updates.example.com stable":9}}`
)

var (
	// sessionTokenHash is the token hash of the session these tests store and delete.
	sessionTokenHash = []byte("session token hash")
	// inviteTokenHash is the token hash of the invite link these tests store.
	inviteTokenHash = []byte("invite token hash")
)

// fileChange changes the file behind db, which holds the account with the id account.
type fileChange func(t *testing.T, db *sql.DB, account uuid.UUID)

// fingerprintOf returns the data fingerprint of db, failing t on an error.
func fingerprintOf(t *testing.T, db *sql.DB) string {
	t.Helper()
	fingerprint, err := sqlite.DataFingerprint(t.Context(), db)
	if err != nil {
		t.Fatalf("DataFingerprint() error = %v, want nil", err)
	}
	return fingerprint
}

// writeNothing is the file change that writes nothing.
func writeNothing(*testing.T, *sql.DB, uuid.UUID) {}

// takeAndSettleCronJob takes the lease of a cron job in db and settles its run.
func takeAndSettleCronJob(t *testing.T, db *sql.DB, _ uuid.UUID) {
	t.Helper()
	store := sqlite.NewCronStore(db)
	lease, isTaken, err := store.Take(t.Context(), tidyLease())
	if err != nil || !isTaken {
		t.Fatalf("Take() = %v, %v, want the lease handed over", isTaken, err)
	}
	outcome := cron.Outcome{NextRun: cronStart.Add(time.Hour), Finished: cronStart}
	if err := store.Settle(t.Context(), lease, outcome); err != nil {
		t.Fatalf("Settle() error = %v, want nil", err)
	}
}

// storeSession stores a session of account in db, as a sign-in does.
func storeSession(t *testing.T, db *sql.DB, account uuid.UUID) {
	t.Helper()
	err := authkitsqlite.NewUserStore(db).CreateSession(t.Context(), gouncer.Session{
		TokenHash: sessionTokenHash, UserID: account, CreatedAt: accountsOpened, ExpiresAt: accountsOpened.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateSession() error = %v, want nil", err)
	}
}

// deleteSession deletes the session storeSession stored in db, as a sign-out does.
func deleteSession(t *testing.T, db *sql.DB, _ uuid.UUID) {
	t.Helper()
	if err := authkitsqlite.NewUserStore(db).DeleteSession(t.Context(), sessionTokenHash); err != nil {
		t.Fatalf("DeleteSession() error = %v, want nil", err)
	}
}

// storeInviteLink stores an invite link for account in db.
func storeInviteLink(t *testing.T, db *sql.DB, account uuid.UUID) {
	t.Helper()
	err := authkitsqlite.NewUserStore(db).CreateToken(t.Context(), gouncer.Token{
		TokenHash: inviteTokenHash, UserID: account, Purpose: gouncer.PurposeInvite,
		CreatedAt: accountsOpened, ExpiresAt: accountsOpened.Add(time.Hour),
	}, 1)
	if err != nil {
		t.Fatalf("CreateToken() error = %v, want nil", err)
	}
}

// settingChange returns the change that saves value under key as a site setting of db.
func settingChange(key, value string) fileChange {
	return func(t *testing.T, db *sql.DB, _ uuid.UUID) {
		t.Helper()
		if err := sqlite.NewSettingStore(db).Save(t.Context(), map[string]string{key: value}); err != nil {
			t.Fatalf("Save(%q) error = %v, want nil", key, err)
		}
	}
}

// startUpdateSite starts an update site that answers 404 to every path, closed when t ends, and returns its address.
func startUpdateSite(t *testing.T) *url.URL {
	t.Helper()
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	address, err := update.ParseAddress(server.URL)
	if err != nil {
		t.Fatalf("ParseAddress(%q) error = %v, want nil", server.URL, err)
	}
	return address
}

// runUpdateCheckThatFails runs an update check of the site in db at checkTime against updateSite, which answers 404.
func runUpdateCheckThatFails(t *testing.T, db *sql.DB, updateSite *url.URL, checkTime time.Time) {
	t.Helper()
	check := update.Config{
		Address: updateSite, Channel: "stable", Client: update.NewClient(updateCheckTimeout),
		Site: update.Site{Running: thisBuild.Version}, Now: func() time.Time { return checkTime },
	}
	_, err := update.Run(t.Context(), check, sqlite.NewSettingStore(db))
	if err == nil || errors.Is(err, update.ErrNotStored) {
		t.Fatalf("update.Run() against an update site that answers 404 error = %v, want the failed fetch, its result stored",
			err)
	}
}

func TestTheDataFingerprintStaysWhenOnlyBookkeepingChanges(t *testing.T) {
	t.Parallel()

	updateSite := startUpdateSite(t)
	checkTime := time.Date(2026, time.December, 1, 3, 15, 0, 0, time.UTC)
	runFirstCheck := func(t *testing.T, db *sql.DB, _ uuid.UUID) {
		runUpdateCheckThatFails(t, db, updateSite, checkTime)
	}
	runSecondCheck := func(t *testing.T, db *sql.DB, _ uuid.UUID) {
		runUpdateCheckThatFails(t, db, updateSite, checkTime.Add(time.Hour))
	}
	for _, tc := range []struct {
		name                           string
		prepareFile, changeBookkeeping fileChange
	}{
		{"a cron job taken and settled", writeNothing, takeAndSettleCronJob},
		{"a sign-in", writeNothing, storeSession},
		{"a sign-out", storeSession, deleteSession},
		{"an invite link", writeNothing, storeInviteLink},
		{"an update check that fails", runFirstCheck, runSecondCheck},
		{"the update serials saved", writeNothing, settingChange("update_serials", updateSerials)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db := migrated(t)
			account := addAuthor(t, db, "Maria Perez")
			tc.prepareFile(t, db, account)
			want := fingerprintOf(t, db)

			tc.changeBookkeeping(t, db, account)

			if got := fingerprintOf(t, db); got != want {
				t.Errorf("DataFingerprint() after %s = %s, want %s, the fingerprint before it", tc.name, got, want)
			}
		})
	}
}

func TestTheDataFingerprintMovesWhenTheSitesDataChanges(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		changeData fileChange
	}{
		{"a second account", func(t *testing.T, db *sql.DB, _ uuid.UUID) { addAuthor(t, db, "Second Account") }},
		{"the content.per_page setting", settingChange("content.per_page", "20")},
		{"the site_id setting", settingChange("site_id", "0123456789abcdef0123456789abcdef")},
		{"a new build", func(t *testing.T, db *sql.DB, _ uuid.UUID) { recordMigratedBy(t, db, thisBuild) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db := migrated(t)
			account := addAuthor(t, db, "Maria Perez")
			firstFingerprint := fingerprintOf(t, db)

			tc.changeData(t, db, account)

			if got := fingerprintOf(t, db); got == firstFingerprint {
				t.Errorf("DataFingerprint() after %s = %s, want another one than before it", tc.name, got)
			}
		})
	}
}
