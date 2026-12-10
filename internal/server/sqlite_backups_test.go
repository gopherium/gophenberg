// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gouncer"
	"github.com/gopherium/gouncer/authkit"
	"github.com/gopherium/gouncer/authkit/testkit"

	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// sqliteBackupsRoute is the address listing the backups of a SQLite site.
const sqliteBackupsRoute = "/api/sqlite-backups"

// backupName is the name of the manual backup the download tests ask for.
const backupName = "0.21.0-20261207T101500Z-manual.sqlite"

// missingBackupName is a backup name no file in the backups folder carries.
const missingBackupName = "0.21.0-20261207T101600Z-manual.sqlite"

// linkBackupName is a backup name a link to the SQLite file beside the backups folder carries.
const linkBackupName = "0.21.0-20261206T101500Z-manual.sqlite"

// folderBackupName is a backup name a folder inside the backups folder carries.
const folderBackupName = "0.21.0-20261205T101500Z-manual.sqlite"

// backupModTime is when every backup a test writes last changed, as its Last-Modified tells.
var backupModTime = time.Date(2026, time.December, 7, 10, 15, 2, 0, time.UTC)

// backupBody is what the backup the download tests ask for holds, 300 bytes.
var backupBody = bytes.Repeat([]byte("sqlite backup bytes "), 15)

// tooLongBackupName is a name backupfiles.Read takes whose pre-release holds 300 letters, too long for a file.
var tooLongBackupName = "0.21.0-" + strings.Repeat("a", 300) + "-20261207T101500Z-manual.sqlite"

// fileNamesThatAreNoBackup are names of files a backups folder may hold beside the backups, none of them a backup.
var fileNamesThatAreNoBackup = []string{
	".dbkit-snapshot.lock",
	backupName + ".dbkit-snapshot.partial",
	backupName + "-journal",
	"0.21.0-20261207T101500Z.dump",
	strings.ToUpper(backupName),
}

// namesThatAreNoBackup are names a request may send, escaped as sent, that name no backup the folder holds.
var namesThatAreNoBackup = slices.Concat(
	[]string{"..%2Fsite.db", "x%0Alevel=WARN%20msg=forged.sqlite"},
	fileNamesThatAreNoBackup,
	[]string{tooLongBackupName, missingBackupName, linkBackupName, folderBackupName},
)

// backupServer is a server a backup test signs in to, with the account, its cookie, the backups folder and the log.
type backupServer struct {
	handler http.Handler
	cookie  *http.Cookie
	account gouncer.User
	users   *testkit.Store
	folder  string
	logs    *bytes.Buffer
}

// backupServerOver returns a backup server over cfg, signed in as an account it adds under roleName.
func backupServerOver(t *testing.T, cfg server.Config, roleName string) backupServer {
	t.Helper()
	users := newFakeUserStore()
	account := addWithRole(t, users, roleName+"@example.com", "Maria Perez", roleName)
	logs := &bytes.Buffer{}
	cfg.Users = users
	cfg.Logger = slog.New(slog.NewTextHandler(logs, nil))
	handler := server.NewServer(cfg)
	recorder := doLogin(t, handler, `{"email":"`+account.Email+`","password":"`+testPassword+`"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login as %s status = %d, want %d", roleName, recorder.Code, http.StatusOK)
	}
	return backupServer{
		handler: handler, cookie: sessionCookie(t, recorder), account: account, users: users,
		folder: string(cfg.SQLiteBackupFolder), logs: logs,
	}
}

// newBackupsFolder returns a new empty backups folder beside a SQLite file, as a site with no data folder keeps it.
func newBackupsFolder(t *testing.T) string {
	t.Helper()
	siteFolder := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteFolder, "site.db"), []byte("the live SQLite file"), 0o600); err != nil {
		t.Fatalf("writing the SQLite file: %v", err)
	}
	folder := filepath.Join(siteFolder, "site.db.backups")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatalf("making the backups folder: %v", err)
	}
	return folder
}

// newBackupServerAs returns a backup server over a new backups folder, signed in under roleName.
func newBackupServerAs(t *testing.T, roleName string) backupServer {
	t.Helper()
	return backupServerOver(t, server.Config{SQLiteBackupFolder: backupfiles.Folder(newBackupsFolder(t))}, roleName)
}

// writeBackupFile writes a backup file named name holding body into folder, last changed at backupModTime.
func writeBackupFile(t *testing.T, folder, name string, body []byte) {
	t.Helper()
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("writing the backup %s: %v", name, err)
	}
	if err := os.Chtimes(path, backupModTime, backupModTime); err != nil {
		t.Fatalf("dating the backup %s: %v", name, err)
	}
}

// writeEntriesTheNamesReach writes into folder an entry at each path a name of namesThatAreNoBackup reaches.
func writeEntriesTheNamesReach(t *testing.T, folder string) {
	t.Helper()
	for _, name := range fileNamesThatAreNoBackup {
		writeBackupFile(t, folder, name, []byte("no backup"))
	}
	if err := os.Symlink(filepath.Join("..", "site.db"), filepath.Join(folder, linkBackupName)); err != nil {
		t.Fatalf("linking a backup name to the SQLite file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(folder, folderBackupName), 0o700); err != nil {
		t.Fatalf("making a folder with a backup name: %v", err)
	}
}

// backupPath returns the address of the backup name, which a test may send escaped.
func backupPath(name string) string {
	return sqliteBackupsRoute + "/" + name
}

// backupRequest returns a GET of path carrying the cookie of backupSite and every header of header.
func backupRequest(backupSite backupServer, path string, header http.Header) *http.Request {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	maps.Copy(request.Header, header)
	request.AddCookie(backupSite.cookie)
	return request
}

// sendBackupGet sends a GET of path as the signed-in account of backupSite, with header, and returns the answer.
func sendBackupGet(backupSite backupServer, path string, header http.Header) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	backupSite.handler.ServeHTTP(recorder, backupRequest(backupSite, path, header))
	return recorder
}

// listedBackupsOf returns the backups a list answer names, each as the JSON object it sent.
func listedBackupsOf(t *testing.T, recorder *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	var answer struct {
		Backups []map[string]any `json:"backups"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatalf("decoding the backup list %q: %v", recorder.Body.String(), err)
	}
	return answer.Backups
}

// logLinesOf returns the lines of the log of backupSite whose message is message.
func logLinesOf(backupSite backupServer, message string) []string {
	var lines []string
	for line := range strings.Lines(backupSite.logs.String()) {
		if strings.Contains(line, ` msg="`+message+`" `) {
			lines = append(lines, line)
		}
	}
	return lines
}

// failUnlessLogLineHolds fails the test unless line holds each of fields, each a key=value pair as the log writes it.
func failUnlessLogLineHolds(t *testing.T, line string, fields ...string) {
	t.Helper()
	paddedLine := " " + strings.TrimSpace(line) + " "
	for _, field := range fields {
		if !strings.Contains(paddedLine, " "+field+" ") {
			t.Errorf("the log line %q lacks %s", line, field)
		}
	}
}

// accountFieldsOf returns the fields every backup log line writes about the account of backupSite.
func accountFieldsOf(backupSite backupServer) []string {
	return []string{
		"account_id=" + backupSite.account.ID.String(), "email=" + backupSite.account.Email, "client_ip=192.0.2.1",
	}
}

// errorResponseOf returns the error body a recorded answer carries.
func errorResponseOf(t *testing.T, recorder *httptest.ResponseRecorder) authkit.ErrorResponse {
	t.Helper()
	var response authkit.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decoding the error body %q: %v", recorder.Body.String(), err)
	}
	return response
}

// failUnlessCapabilityMissing fails the test unless the answer is 403 capability_missing naming capability.
func failUnlessCapabilityMissing(t *testing.T, recorder *httptest.ResponseRecorder, capability role.Capability) {
	t.Helper()
	got := errorResponseOf(t, recorder)
	if capabilityName, _ := got.Meta["capability"].(string); recorder.Code != http.StatusForbidden ||
		got.Code != "capability_missing" || capabilityName != string(capability) {
		t.Errorf("the answer is %d %s, want 403 capability_missing naming %s", recorder.Code, recorder.Body.String(),
			capability)
	}
}

func TestTheSQLiteBackupListNamesEachBackupTheNewestFirst(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	scheduledName := "0.21.0-20261207T101500Z-scheduled-0123456789abcdef.sqlite"
	updateBackupName := "0.20.0-20261205T080000Z-update.sqlite"
	writeBackupFile(t, backupSite.folder, updateBackupName, bytes.Repeat([]byte("u"), 120))
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	writeBackupFile(t, backupSite.folder, scheduledName, bytes.Repeat([]byte("s"), 80))

	recorder := sendBackupGet(backupSite, sqliteBackupsRoute, nil)

	want := []map[string]any{
		{"name": scheduledName, "taken_at": "2026-12-07T10:15:00Z", "filesize": float64(80)},
		{"name": backupName, "taken_at": "2026-12-07T10:15:00Z", "filesize": float64(300)},
		{"name": updateBackupName, "taken_at": "2026-12-05T08:00:00Z", "filesize": float64(120)},
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s, want 200", sqliteBackupsRoute, recorder.Code, recorder.Body.String())
	}
	if listedBackups := listedBackupsOf(t, recorder); !reflect.DeepEqual(listedBackups, want) {
		t.Errorf("the list names %v, want %v", listedBackups, want)
	}
}

func TestTheSQLiteBackupListLeavesOutWhatIsNoBackup(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	writeEntriesTheNamesReach(t, backupSite.folder)

	recorder := sendBackupGet(backupSite, sqliteBackupsRoute, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s, want 200", sqliteBackupsRoute, recorder.Code, recorder.Body.String())
	}
	if listedBackups := listedBackupsOf(t, recorder); len(listedBackups) != 1 || listedBackups[0]["name"] != backupName {
		t.Errorf("the list names %v, want the one backup %s", listedBackups, backupName)
	}
}

func TestTheSQLiteBackupListLeavesOutABackupWhoseSizeCannotBeRead(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("running as root, which reads a folder whatever its mode says")
	}

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	if err := os.Chmod(backupSite.folder, 0o400); err != nil {
		t.Fatalf("taking the search right off the backups folder: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(backupSite.folder, 0o700) })

	recorder := sendBackupGet(backupSite, sqliteBackupsRoute, nil)

	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s, want 200", sqliteBackupsRoute, recorder.Code, recorder.Body.String())
	}
	if listedBackups := listedBackupsOf(t, recorder); len(listedBackups) != 0 {
		t.Errorf("the list names %v in a folder of mode 0400, want no backup", listedBackups)
	}
}

func TestTheSQLiteBackupListOfAMissingFolderIsEmpty(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "site.db.backups")
	backupSite := backupServerOver(t, server.Config{SQLiteBackupFolder: backupfiles.Folder(folder)}, role.Admin)

	recorder := sendBackupGet(backupSite, sqliteBackupsRoute, nil)

	if body := strings.TrimSpace(recorder.Body.String()); recorder.Code != http.StatusOK || body != `{"backups":[]}` {
		t.Errorf("GET %s = %d %s with no backups folder yet, want 200 and an empty list", sqliteBackupsRoute,
			recorder.Code, body)
	}
}

func TestTheSQLiteBackupListNamesNoServerPath(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	recorder := sendBackupGet(backupSite, sqliteBackupsRoute, nil)

	body := recorder.Body.String()
	if recorder.Code != http.StatusOK || strings.Contains(body, filepath.Dir(backupSite.folder)) {
		t.Errorf("GET %s = %d %s, want 200 and no path of the server", sqliteBackupsRoute, recorder.Code, body)
	}
}

func TestTheSQLiteBackupListAnswersInternalWhenTheFolderIsAFile(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "site.db.backups")
	if err := os.WriteFile(folder, []byte("a file"), 0o600); err != nil {
		t.Fatalf("writing a file in place of the backups folder: %v", err)
	}
	backupSite := backupServerOver(t, server.Config{SQLiteBackupFolder: backupfiles.Folder(folder)}, role.Admin)

	recorder := sendBackupGet(backupSite, sqliteBackupsRoute, nil)

	body := recorder.Body.String()
	if got := errorResponseOf(t, recorder); recorder.Code != http.StatusInternalServerError || got.Code != "internal" ||
		strings.Contains(body, folder) {
		t.Errorf("GET %s = %d %s over a file, want 500 internal naming no path", sqliteBackupsRoute, recorder.Code,
			body)
	}
}

func TestABackupDownloadAnswersNotFoundForANameThatIsNoBackup(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	writeEntriesTheNamesReach(t, backupSite.folder)
	if backupDownload := sendBackupGet(backupSite, backupPath(backupName), nil); backupDownload.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want the route to serve a backup first", backupPath(backupName), backupDownload.Code)
	}

	for _, name := range namesThatAreNoBackup {
		recorder := sendBackupGet(backupSite, backupPath(name), nil)

		body := recorder.Body.String()
		if got := errorResponseOf(t, recorder); recorder.Code != http.StatusNotFound || got.Code != "route_not_found" {
			t.Errorf("GET %s = %d %s, want 404 route_not_found", backupPath(name), recorder.Code, body)
		}
		if strings.Contains(body, filepath.Dir(backupSite.folder)) || strings.Contains(body, "site.db") {
			t.Errorf("GET %s answers %s, want no name and no path", backupPath(name), body)
		}
	}
}

func TestABackupDownloadAnswersInternalWhenTheFolderIsAFile(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "site.db.backups")
	if err := os.WriteFile(folder, []byte("a file"), 0o600); err != nil {
		t.Fatalf("writing a file in place of the backups folder: %v", err)
	}
	backupSite := backupServerOver(t, server.Config{SQLiteBackupFolder: backupfiles.Folder(folder)}, role.Admin)

	recorder := sendBackupGet(backupSite, backupPath(backupName), nil)

	if got := errorResponseOf(t, recorder); recorder.Code != http.StatusInternalServerError || got.Code != "internal" {
		t.Errorf("GET %s = %d %s over a file, want 500 internal", backupPath(backupName), recorder.Code,
			recorder.Body.String())
	}
}

func TestABackupDownloadAnswersUnauthorizedWithoutASession(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	for _, path := range []string{sqliteBackupsRoute, backupPath(backupName)} {
		recorder := httptest.NewRecorder()
		backupSite.handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

		if got := errorResponseOf(t, recorder); recorder.Code != http.StatusUnauthorized || got.Code != "session_absent" {
			t.Errorf("GET %s with no session = %d %s, want 401 session_absent", path, recorder.Code,
				recorder.Body.String())
		}
	}
}

func TestTheBackupRoutesAnswerAVisitorAlikeOnBothEngines(t *testing.T) {
	t.Parallel()

	sqliteSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, sqliteSite.folder, backupName, backupBody)
	postgresSite := backupServerOver(t, server.Config{}, role.Admin)
	visitorCalls := []call{
		{http.MethodGet, sqliteBackupsRoute, ""},
		{http.MethodGet, backupPath(backupName), ""},
		{http.MethodGet, backupPath(missingBackupName), ""},
		{http.MethodDelete, backupPath(backupName), ""},
		{http.MethodDelete, backupPath(missingBackupName), ""},
	}

	for _, visitorCall := range visitorCalls {
		sqliteAnswer, postgresAnswer := httptest.NewRecorder(), httptest.NewRecorder()
		sqliteSite.handler.ServeHTTP(sqliteAnswer, httptest.NewRequest(visitorCall.method, visitorCall.path, nil))
		postgresSite.handler.ServeHTTP(postgresAnswer, httptest.NewRequest(visitorCall.method, visitorCall.path, nil))

		if sqliteAnswer.Code != http.StatusUnauthorized || postgresAnswer.Code != sqliteAnswer.Code ||
			postgresAnswer.Body.String() != sqliteAnswer.Body.String() {
			t.Errorf("%s %s from a visitor = %d %s on SQLite and %d %s on PostgreSQL, want one 401 on both",
				visitorCall.method, visitorCall.path, sqliteAnswer.Code, sqliteAnswer.Body.String(),
				postgresAnswer.Code, postgresAnswer.Body.String())
		}
	}
}

func TestARoleCarryingDownloadBackupsAloneReachesTheBackups(t *testing.T) {
	t.Parallel()

	roles := role.Registry()
	if err := roles.Grant("operations", "operator", string(role.DownloadBackups)); err != nil {
		t.Fatalf("Grant() = %v, want the plugin role granted", err)
	}
	folder := newBackupsFolder(t)
	writeBackupFile(t, folder, backupName, backupBody)
	backupSite := backupServerOver(t, server.Config{Roles: roles, SQLiteBackupFolder: backupfiles.Folder(folder)},
		"operator")

	list := sendBackupGet(backupSite, sqliteBackupsRoute, nil)
	download := sendBackupGet(backupSite, backupPath(backupName), nil)

	if list.Code != http.StatusOK || download.Code != http.StatusOK || !bytes.Equal(download.Body.Bytes(), backupBody) {
		t.Errorf("a role carrying download_backups alone got the list %d and the download %d, want 200 and the bytes",
			list.Code, download.Code)
	}
}

func TestABackupDownloadLogsNothingForANameThatIsNoBackup(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	writeEntriesTheNamesReach(t, backupSite.folder)
	if backupDownload := sendBackupGet(backupSite, backupPath(backupName), nil); backupDownload.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want the route to serve a backup first", backupPath(backupName), backupDownload.Code)
	}
	logBefore := backupSite.logs.String()

	for _, name := range namesThatAreNoBackup {
		sendBackupGet(backupSite, backupPath(name), nil)
	}

	if logAfter := backupSite.logs.String(); logAfter != logBefore || strings.Contains(logAfter, "forged") {
		t.Errorf("the log after names that are no backup is %q, want it as it was, %q", logAfter, logBefore)
	}
}

func TestTheBackupRoutesAnswerNotFoundWithNoBackupsFolder(t *testing.T) {
	t.Parallel()

	backupSite := backupServerOver(t, server.Config{}, role.Admin)

	for _, path := range []string{sqliteBackupsRoute, backupPath(backupName)} {
		recorder := sendBackupGet(backupSite, path, nil)

		if got := errorResponseOf(t, recorder); recorder.Code != http.StatusNotFound || got.Code != "route_not_found" {
			t.Errorf("GET %s with no backups folder = %d %s, want 404 route_not_found", path, recorder.Code,
				recorder.Body.String())
		}
	}
}

func TestABackupDownloadAsksForTheCapabilityBeforeTheName(t *testing.T) {
	t.Parallel()

	sqliteSite := newBackupServerAs(t, role.Editor)
	writeBackupFile(t, sqliteSite.folder, backupName, backupBody)
	postgresSite := backupServerOver(t, server.Config{}, role.Editor)
	paths := []string{
		sqliteBackupsRoute, backupPath(backupName), backupPath(missingBackupName), backupPath("..%2Fsite.db"),
	}
	var answers []string

	for _, backupSite := range []backupServer{sqliteSite, postgresSite} {
		for _, path := range paths {
			recorder := sendBackupGet(backupSite, path, nil)

			failUnlessCapabilityMissing(t, recorder, role.DownloadBackups)
			answers = append(answers, recorder.Body.String())
		}
	}

	for _, answer := range answers[1:] {
		if answer != answers[0] {
			t.Errorf("an editor got %s and %s, want one answer for every name on both engines", answers[0], answer)
		}
	}
	if logText := sqliteSite.logs.String() + postgresSite.logs.String(); logText != "" {
		t.Errorf("the log holds %q after an editor asked, want nothing", logText)
	}
}

func TestABackupDownloadResumesWithTheHeadersEachBrowserSends(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	tests := map[string]http.Header{
		"the resume Chrome sends": {
			"Range": {"bytes=100-"}, "If-Range": {backupModTime.Format(http.TimeFormat)},
			"Sec-Fetch-Site": {"same-origin"}, "Sec-Fetch-Mode": {"navigate"}, "Sec-Fetch-Dest": {"empty"},
		},
		"the resume Firefox sends from its downloads panel": {
			"Range": {"bytes=100-"}, "Sec-Fetch-Site": {"none"}, "Sec-Fetch-Mode": {"no-cors"}, "Sec-Fetch-Dest": {"empty"},
		},
	}

	for name, header := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupGet(backupSite, backupPath(backupName), header)

			if recorder.Code != http.StatusPartialContent || !bytes.Equal(recorder.Body.Bytes(), backupBody[100:]) {
				t.Errorf("GET %s = %d %q, want 206 and every byte from byte 100", backupPath(backupName),
					recorder.Code, recorder.Body.String())
			}
		})
	}
}
