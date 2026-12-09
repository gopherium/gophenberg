// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// sendBackupDelete sends a DELETE of name as the signed-in account of backupSite, with header, and returns the answer.
func sendBackupDelete(backupSite backupServer, name string, header http.Header) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodDelete, backupPath(name), nil)
	maps.Copy(request.Header, header)
	request.AddCookie(backupSite.cookie)
	recorder := httptest.NewRecorder()
	backupSite.handler.ServeHTTP(recorder, request)
	return recorder
}

// newBackupServerAsRoleCarrying returns a backup server holding backupName, under a role carrying capability alone.
func newBackupServerAsRoleCarrying(t *testing.T, capability role.Capability) backupServer {
	t.Helper()
	roles := role.Registry()
	if err := roles.Grant("operations", "operator", string(capability)); err != nil {
		t.Fatalf("Grant() = %v, want the plugin role granted", err)
	}
	folder := newBackupsFolder(t)
	writeBackupFile(t, folder, backupName, backupBody)
	return backupServerOver(t, server.Config{Roles: roles, SQLiteBackupFolder: backupfiles.Folder(folder)}, "operator")
}

// failUnlessStatusAndCode fails the test unless the answer to the request requestText names is status with code.
func failUnlessStatusAndCode(
	t *testing.T, requestText string, recorder *httptest.ResponseRecorder, status int, code string,
) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("%s = %d %q, want %d %s", requestText, recorder.Code, recorder.Body.String(), status, code)
	}
	if got := errorResponseOf(t, recorder); got.Code != code {
		t.Errorf("%s = %d %s, want %d %s", requestText, recorder.Code, recorder.Body.String(), status, code)
	}
}

// failUnlessEntryExists fails the test unless an entry stands at path, a link read as the link itself.
func failUnlessEntryExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("reading %s after the delete: %v, want the entry kept", path, err)
	}
}

// failUnlessEntryGone fails the test unless no entry stands at path.
func failUnlessEntryGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("reading %s after its delete: %v, want it gone", path, err)
	}
}

// failUnlessEntriesTheNamesReachExist fails unless the entries writeEntriesTheNamesReach wrote and site.db still stand.
func failUnlessEntriesTheNamesReachExist(t *testing.T, folder string) {
	t.Helper()
	for _, name := range slices.Concat(fileNamesThatAreNoBackup, []string{linkBackupName, folderBackupName}) {
		failUnlessEntryExists(t, filepath.Join(folder, name))
	}
	failUnlessEntryExists(t, filepath.Join(filepath.Dir(folder), "site.db"))
}

func TestABackupDeleteRemovesTheFileAndAnswersNoContent(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	updateBackupName := "0.20.0-20261205T080000Z-update.sqlite"
	writeBackupFile(t, backupSite.folder, updateBackupName, backupBody)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	recorder := sendBackupDelete(backupSite, backupName, nil)

	if recorder.Code != http.StatusNoContent || recorder.Body.Len() != 0 {
		t.Fatalf("DELETE %s = %d %q, want 204 and no body", backupPath(backupName), recorder.Code,
			recorder.Body.String())
	}
	failUnlessEntryGone(t, filepath.Join(backupSite.folder, backupName))
	listedBackups := listedBackupsOf(t, sendBackupGet(backupSite, sqliteBackupsRoute, nil))
	if len(listedBackups) != 1 || listedBackups[0]["name"] != updateBackupName {
		t.Errorf("the list after the delete names %v, want the other backup %s alone", listedBackups,
			updateBackupName)
	}
}

func TestABackupDeleteAnswersNotFoundForANameThatIsNoBackup(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	writeEntriesTheNamesReach(t, backupSite.folder)
	if firstDelete := sendBackupDelete(backupSite, backupName, nil); firstDelete.Code != http.StatusNoContent {
		t.Fatalf("DELETE %s = %d %q, want the route to delete a backup first", backupPath(backupName),
			firstDelete.Code, firstDelete.Body.String())
	}

	for _, name := range slices.Concat(namesThatAreNoBackup, []string{backupName}) {
		recorder := sendBackupDelete(backupSite, name, nil)

		failUnlessStatusAndCode(t, "DELETE "+backupPath(name), recorder, http.StatusNotFound, "sqlite_backup_not_found")
		if body := recorder.Body.String(); strings.Contains(body, filepath.Dir(backupSite.folder)) ||
			strings.Contains(body, "site.db") {
			t.Errorf("DELETE %s answers %s, want no name and no path", backupPath(name), body)
		}
	}

	failUnlessEntriesTheNamesReachExist(t, backupSite.folder)
	if lines := logLinesOf(backupSite, "backup deleted"); len(lines) != 1 {
		t.Errorf("the log holds %q, want the one delete of %s", lines, backupName)
	}
}

func TestABackupDeleteAnswersRouteNotFoundWithNoBackupsFolder(t *testing.T) {
	t.Parallel()

	backupSite := backupServerOver(t, server.Config{}, role.Admin)

	recorder := sendBackupDelete(backupSite, backupName, nil)

	failUnlessStatusAndCode(t, "DELETE "+backupPath(backupName)+" with no backups folder", recorder,
		http.StatusNotFound, "route_not_found")
}

func TestABackupDeleteAnswersUnauthorizedWithoutASession(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	recorder := httptest.NewRecorder()

	backupSite.handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, backupPath(backupName), nil))

	failUnlessStatusAndCode(t, "DELETE "+backupPath(backupName)+" with no session", recorder,
		http.StatusUnauthorized, "session_absent")
	failUnlessEntryExists(t, filepath.Join(backupSite.folder, backupName))
	if logText := backupSite.logs.String(); logText != "" {
		t.Errorf("the log holds %q after a request with no session, want nothing", logText)
	}
}

func TestABackupDeleteAnswersForbiddenToARoleCarryingDownloadBackupsAlone(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAsRoleCarrying(t, role.DownloadBackups)

	recorder := sendBackupDelete(backupSite, backupName, nil)

	failUnlessStatusAndCode(t, "DELETE "+backupPath(backupName)+" as a role carrying download_backups alone",
		recorder, http.StatusForbidden, "capability_missing")
	failUnlessCapabilityMissing(t, recorder, role.DeleteBackups)
	failUnlessEntryExists(t, filepath.Join(backupSite.folder, backupName))
	if logText := backupSite.logs.String(); logText != "" {
		t.Errorf("the log holds %q after a role without delete_backups asked, want nothing", logText)
	}
}

func TestARoleCarryingDeleteBackupsAloneDeletesABackup(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAsRoleCarrying(t, role.DeleteBackups)

	recorder := sendBackupDelete(backupSite, backupName, nil)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("DELETE %s as a role carrying delete_backups alone = %d %q, want 204", backupPath(backupName),
			recorder.Code, recorder.Body.String())
	}
	failUnlessEntryGone(t, filepath.Join(backupSite.folder, backupName))
}

func TestABackupDeleteKeepsEveryAnswerOutOfCaches(t *testing.T) {
	t.Parallel()

	folder := newBackupsFolder(t)
	writeBackupFile(t, folder, backupName, backupBody)
	cfg := server.Config{SQLiteBackupFolder: backupfiles.Folder(folder)}
	adminSite, editorSite := backupServerOver(t, cfg, role.Admin), backupServerOver(t, cfg, role.Editor)
	tests := map[string]struct {
		backupSite   backupServer
		nameToDelete string
		want         int
		cache        string
	}{
		"a delete of a backup":         {adminSite, backupName, http.StatusNoContent, "private, no-store"},
		"a delete by an editor":        {editorSite, backupName, http.StatusForbidden, "no-store"},
		"a delete of a missing backup": {adminSite, missingBackupName, http.StatusNotFound, "no-store"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupDelete(test.backupSite, test.nameToDelete, nil)

			if cache := recorder.Header().Get("Cache-Control"); recorder.Code != test.want || cache != test.cache {
				t.Errorf("DELETE %s = %d with Cache-Control %q, want %d with %q", backupPath(test.nameToDelete),
					recorder.Code, cache, test.want, test.cache)
			}
		})
	}
}

func TestABackupDeleteLogsTheNameTheSizeAndTheAccount(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	recorder := sendBackupDelete(backupSite, backupName, nil)

	lines := logLinesOf(backupSite, "backup deleted")
	if recorder.Code != http.StatusNoContent || len(lines) != 1 {
		t.Fatalf("DELETE %s = %d and the log %q, want 204 and one delete", backupPath(backupName), recorder.Code,
			lines)
	}
	want := `level=INFO msg="backup deleted" name=` + backupName + " size=300 account_id=" +
		backupSite.account.ID.String() + " email=" + backupSite.account.Email + " role=admin client_ip=192.0.2.1"
	if _, fields, _ := strings.Cut(strings.TrimSpace(lines[0]), " "); fields != want {
		t.Errorf("the log line is %q, want the time then %q", lines[0], want)
	}
}

func TestABackupDeleteLogsAFailedDelete(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("running as root, which deletes a file whatever the mode of its folder says")
	}

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	if err := os.Chmod(backupSite.folder, 0o500); err != nil {
		t.Fatalf("taking the write right off the backups folder: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(backupSite.folder, 0o700) })

	recorder := sendBackupDelete(backupSite, backupName, nil)

	failUnlessStatusAndCode(t, "DELETE "+backupPath(backupName)+" in a folder of mode 0500", recorder,
		http.StatusInternalServerError, "internal")
	failUnlessEntryExists(t, filepath.Join(backupSite.folder, backupName))
	lines := logLinesOf(backupSite, "backup delete failed")
	if len(lines) != 1 {
		t.Fatalf("the log holds %q, want one failed delete", lines)
	}
	failUnlessLogLineHolds(t, lines[0], append(accountFieldsOf(backupSite), "level=WARN", "name="+backupName)...)
	if !strings.Contains(lines[0], " err=") {
		t.Errorf("the log line %q names no error", lines[0])
	}
	if deleteLines := logLinesOf(backupSite, "backup deleted"); len(deleteLines) != 0 {
		t.Errorf("the log holds %q after a failed delete, want no delete", deleteLines)
	}
}

func TestABackupDeleteLogsNothingForANameThatIsNoBackup(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	writeEntriesTheNamesReach(t, backupSite.folder)
	firstDelete := sendBackupDelete(backupSite, backupName, nil)
	if lines := logLinesOf(backupSite, "backup deleted"); firstDelete.Code != http.StatusNoContent || len(lines) != 1 {
		t.Fatalf("DELETE %s = %d and the log %q, want 204 and one delete first", backupPath(backupName),
			firstDelete.Code, lines)
	}
	logBefore := backupSite.logs.String()

	for _, name := range slices.Concat(namesThatAreNoBackup, []string{backupName}) {
		sendBackupDelete(backupSite, name, nil)
	}

	if logAfter := backupSite.logs.String(); logAfter != logBefore || strings.Contains(logAfter, "forged") {
		t.Errorf("the log after names that are no backup is %q, want it as it was, %q", logAfter, logBefore)
	}
}

func TestABackupDeleteFromAnotherSiteAnswersForbidden(t *testing.T) {
	t.Parallel()

	tests := map[string]http.Header{
		"a request from another site":                    {"Sec-Fetch-Site": {"cross-site"}},
		"a request from a site under the same domain":    {"Sec-Fetch-Site": {"same-site"}},
		"an older browser's request from another origin": {"Origin": {"https://example.org"}},
	}

	for name, header := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			backupSite := newBackupServerAs(t, role.Admin)
			writeBackupFile(t, backupSite.folder, backupName, backupBody)

			recorder := sendBackupDelete(backupSite, backupName, header)

			failUnlessStatusAndCode(t, "DELETE "+backupPath(backupName)+" as "+name, recorder,
				http.StatusForbidden, "request_cross_origin")
			failUnlessEntryExists(t, filepath.Join(backupSite.folder, backupName))
			if lines := logLinesOf(backupSite, "backup deleted"); len(lines) != 0 {
				t.Errorf("the log holds %q after %s, want no delete", lines, name)
			}
		})
	}
}

func TestABackupDeleteAsksForTheCapabilityBeforeTheName(t *testing.T) {
	t.Parallel()

	sqliteSite := newBackupServerAs(t, role.Editor)
	writeBackupFile(t, sqliteSite.folder, backupName, backupBody)
	postgresSite := backupServerOver(t, server.Config{}, role.Editor)
	var answers []string

	for _, backupSite := range []backupServer{sqliteSite, postgresSite} {
		for _, name := range []string{backupName, missingBackupName, "..%2Fsite.db"} {
			recorder := sendBackupDelete(backupSite, name, nil)

			failUnlessStatusAndCode(t, "DELETE "+backupPath(name)+" as an editor", recorder, http.StatusForbidden,
				"capability_missing")
			failUnlessCapabilityMissing(t, recorder, role.DeleteBackups)
			answers = append(answers, recorder.Body.String())
		}
	}

	for _, answer := range answers[1:] {
		if answer != answers[0] {
			t.Errorf("an editor got %s and %s, want one answer for every name on both engines", answers[0], answer)
		}
	}
	failUnlessEntryExists(t, filepath.Join(sqliteSite.folder, backupName))
	if logText := sqliteSite.logs.String() + postgresSite.logs.String(); logText != "" {
		t.Errorf("the log holds %q after an editor asked, want nothing", logText)
	}
}

func TestABackupDeleteFromTheSiteGoesOn(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	header := http.Header{"Sec-Fetch-Site": {"same-origin"}, "Sec-Fetch-Mode": {"cors"}}

	recorder := sendBackupDelete(backupSite, backupName, header)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("DELETE %s from a script on the site = %d %q, want 204", backupPath(backupName), recorder.Code,
			recorder.Body.String())
	}
	failUnlessEntryGone(t, filepath.Join(backupSite.folder, backupName))
	if lines := logLinesOf(backupSite, "backup deleted"); len(lines) != 1 {
		t.Errorf("the log holds %q, want one delete", lines)
	}
}
