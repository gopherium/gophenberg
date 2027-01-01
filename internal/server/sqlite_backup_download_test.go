// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// rangeFrom returns the Range header asking for a backup from byte offset to its end.
func rangeFrom(offset int) http.Header {
	return http.Header{"Range": {"bytes=" + strconv.Itoa(offset) + "-"}}
}

// ifModifiedSince returns the If-Modified-Since header asking for a backup only when it changed after modTime.
func ifModifiedSince(modTime time.Time) http.Header {
	return http.Header{"If-Modified-Since": {modTime.Format(http.TimeFormat)}}
}

// requestEndingRecorder records an answer and ends its request after the status and bodyWritesBeforeEnd body writes.
type requestEndingRecorder struct {
	*httptest.ResponseRecorder
	endRequest          context.CancelFunc
	bodyWritesBeforeEnd int
}

// WriteHeader records the status and ends the request when no body write has to go out first.
func (w *requestEndingRecorder) WriteHeader(status int) {
	w.ResponseRecorder.WriteHeader(status)
	if w.bodyWritesBeforeEnd == 0 {
		w.endRequest()
	}
}

// Write records the bytes and ends the request once the last body write it waits for went out.
func (w *requestEndingRecorder) Write(body []byte) (int, error) {
	byteCount, err := w.ResponseRecorder.Write(body)
	w.bodyWritesBeforeEnd--
	if w.bodyWritesBeforeEnd == 0 {
		w.endRequest()
	}
	return byteCount, err
}

// sendBackupGetEndingAfter sends a GET of path that ends after bodyWrites body writes, and returns the answer.
func sendBackupGetEndingAfter(
	backupSite backupServer, path string, header http.Header, bodyWrites int,
) *httptest.ResponseRecorder {
	ctx, endRequest := context.WithCancel(context.Background())
	defer endRequest()
	recorder := &requestEndingRecorder{
		ResponseRecorder: httptest.NewRecorder(), endRequest: endRequest, bodyWritesBeforeEnd: bodyWrites,
	}
	backupSite.handler.ServeHTTP(recorder, backupRequest(backupSite, path, header).WithContext(ctx))
	return recorder.ResponseRecorder
}

// writeDeadlineRecordingWriter is a response writer that notes the last write deadline it is given.
type writeDeadlineRecordingWriter struct {
	http.ResponseWriter
	deadline *time.Time
}

// SetWriteDeadline notes the deadline.
func (w writeDeadlineRecordingWriter) SetWriteDeadline(deadline time.Time) error {
	*w.deadline = deadline
	return nil
}

// loggedNumber returns the number a log line writes under key.
func loggedNumber(t *testing.T, line, key string) int64 {
	t.Helper()
	_, textAfterKey, isFound := strings.Cut(line, " "+key+"=")
	value, _, _ := strings.Cut(strings.TrimSpace(textAfterKey), " ")
	number, err := strconv.ParseInt(value, 10, 64)
	if !isFound || err != nil {
		t.Fatalf("the log line %q writes no number under %s", line, key)
	}
	return number
}

func TestABackupDownloadSendsTheFileAsAnAttachment(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	recorder := sendBackupGet(backupSite, backupPath(backupName), nil)

	want := http.Header{
		"Content-Type":           {"application/vnd.sqlite3"},
		"Content-Disposition":    {"attachment; filename=" + backupName},
		"X-Content-Type-Options": {"nosniff"},
		"Content-Length":         {"300"},
		"Accept-Ranges":          {"bytes"},
		"Last-Modified":          {backupModTime.Format(http.TimeFormat)},
	}
	if recorder.Code != http.StatusOK || !bytes.Equal(recorder.Body.Bytes(), backupBody) {
		t.Fatalf("GET %s = %d %q, want 200 and every byte of the backup", backupPath(backupName), recorder.Code,
			recorder.Body.String())
	}
	for name, values := range want {
		if got := recorder.Header().Values(name); !reflect.DeepEqual(got, values) {
			t.Errorf("the download sends %s %v, want %v", name, got, values)
		}
	}
	if etag := recorder.Header().Get("Etag"); etag != "" {
		t.Errorf("the download sends the ETag %q, want none", etag)
	}
}

func TestABackupDownloadAsksAFrontProxyNotToBuffer(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	tests := map[string]struct {
		name   string
		header http.Header
		want   string
	}{
		"a whole download":       {backupName, nil, "no"},
		"a part from byte 100":   {backupName, rangeFrom(100), "no"},
		"a missing backup":       {missingBackupName, nil, ""},
		"a range past the end":   {backupName, rangeFrom(900), ""},
		"a backup left the same": {backupName, ifModifiedSince(backupModTime), ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupGet(backupSite, backupPath(test.name), test.header)

			if got := recorder.Header().Get("X-Accel-Buffering"); got != test.want {
				t.Errorf("the answer %d sends X-Accel-Buffering %q, want %q", recorder.Code, got, test.want)
			}
		})
	}
}

func TestABackupDownloadSendsNoAttachmentWithAnError(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	tests := map[string]struct {
		header http.Header
		want   int
	}{
		"a backup changed since the date asked": {
			http.Header{"If-Unmodified-Since": {backupModTime.Add(-time.Hour).Format(http.TimeFormat)}},
			http.StatusPreconditionFailed,
		},
		"a range past the end": {rangeFrom(900), http.StatusRequestedRangeNotSatisfiable},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupGet(backupSite, backupPath(backupName), test.header)

			disposition := recorder.Header().Get("Content-Disposition")
			if recorder.Code != test.want || disposition != "" {
				t.Errorf("GET %s = %d with Content-Disposition %q, want %d and none", backupPath(backupName),
					recorder.Code, disposition, test.want)
			}
		})
	}
}

func TestABackupDownloadResumesFromARange(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	unchangedRange := rangeFrom(100)
	unchangedRange.Set("If-Range", backupModTime.Format(http.TimeFormat))
	changedRange := rangeFrom(100)
	changedRange.Set("If-Range", backupModTime.Add(-time.Hour).Format(http.TimeFormat))
	tests := map[string]struct {
		header    http.Header
		want      int
		wantBody  []byte
		wantRange string
	}{
		"a range from byte 100": {rangeFrom(100), http.StatusPartialContent, backupBody[100:], "bytes 100-299/300"},
		"a range of a backup unchanged since the date asked": {
			unchangedRange, http.StatusPartialContent, backupBody[100:], "bytes 100-299/300",
		},
		"a range of a backup changed since the date asked": {changedRange, http.StatusOK, backupBody, ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupGet(backupSite, backupPath(backupName), test.header)

			contentRange := recorder.Header().Get("Content-Range")
			if recorder.Code != test.want || !bytes.Equal(recorder.Body.Bytes(), test.wantBody) ||
				contentRange != test.wantRange {
				t.Errorf("GET %s = %d %q with Content-Range %q, want %d %q with %q", backupPath(backupName),
					recorder.Code, recorder.Body.String(), contentRange, test.want, test.wantBody, test.wantRange)
			}
		})
	}
}

func TestABackupDownloadKeepsEveryAnswerOutOfCaches(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	tests := map[string]struct {
		name   string
		header http.Header
		want   int
		cache  string
	}{
		"a whole download":       {backupName, nil, http.StatusOK, "private, no-store"},
		"a part":                 {backupName, rangeFrom(100), http.StatusPartialContent, "private, no-store"},
		"a backup left the same": {backupName, ifModifiedSince(backupModTime), http.StatusNotModified, "private, no-store"},
		"a missing backup":       {missingBackupName, nil, http.StatusNotFound, "no-store"},
		"a range past the end":   {backupName, rangeFrom(900), http.StatusRequestedRangeNotSatisfiable, "no-store"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupGet(backupSite, backupPath(test.name), test.header)

			if cache := recorder.Header().Get("Cache-Control"); recorder.Code != test.want || cache != test.cache {
				t.Errorf("GET %s = %d with Cache-Control %q, want %d with %q", backupPath(test.name), recorder.Code,
					cache, test.want, test.cache)
			}
		})
	}
}

func TestABackupDownloadAsksForTheCapabilityOnEveryRangeRequest(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	firstPart := http.Header{"Range": {"bytes=0-99"}}
	firstPartAnswer := sendBackupGet(backupSite, backupPath(backupName), firstPart)
	if firstPartAnswer.Code != http.StatusPartialContent {
		t.Fatalf("the first part answered %d, want 206", firstPartAnswer.Code)
	}
	if err := backupSite.users.SetUserRole(t.Context(), backupSite.account.ID, role.Editor, nil); err != nil {
		t.Fatalf("making the administrator an editor: %v", err)
	}

	recorder := sendBackupGet(backupSite, backupPath(backupName), rangeFrom(100))

	failUnlessCapabilityMissing(t, recorder, role.DownloadBackups)
}

func TestABackupDownloadAnswersForbiddenToARequestFromAnotherSite(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	for _, fetchSite := range []string{"cross-site", "same-site"} {
		header := http.Header{"Sec-Fetch-Site": {fetchSite}, "Sec-Fetch-Mode": {"navigate"}}
		recorder := sendBackupGet(backupSite, backupPath(backupName), header)

		got := errorResponseOf(t, recorder)
		if recorder.Code != http.StatusForbidden || got.Code != "download_source_not_allowed" {
			t.Errorf("GET %s from %s = %d %s, want 403 download_source_not_allowed", backupPath(backupName),
				fetchSite, recorder.Code, recorder.Body.String())
		}
		if cache := recorder.Header().Get("Cache-Control"); cache != "no-store" {
			t.Errorf("the stop of a request from %s sends Cache-Control %q, want no-store", fetchSite, cache)
		}
	}
	if lines := logLinesOf(backupSite, "backup download"); len(lines) != 0 {
		t.Errorf("the log holds %q, want no download", lines)
	}
}

func TestABackupDownloadAnswersForbiddenToAScriptRequest(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	for _, fetchMode := range []string{"cors", "same-origin", "no-cors"} {
		header := http.Header{"Sec-Fetch-Site": {"same-origin"}, "Sec-Fetch-Mode": {fetchMode}}
		recorder := sendBackupGet(backupSite, backupPath(backupName), header)

		got := errorResponseOf(t, recorder)
		if recorder.Code != http.StatusForbidden || got.Code != "download_source_not_allowed" {
			t.Errorf("GET %s by a script in mode %s = %d %s, want 403 download_source_not_allowed",
				backupPath(backupName), fetchMode, recorder.Code, recorder.Body.String())
		}
	}
	if lines := logLinesOf(backupSite, "backup download"); len(lines) != 0 {
		t.Errorf("the log holds %q, want no download", lines)
	}
}

func TestABackupDownloadLogsTheStatusTheSizeAndTheBytesSent(t *testing.T) {
	t.Parallel()

	largeBody := bytes.Repeat([]byte("a large backup "), 8000)
	tests := map[string]struct {
		body       []byte
		header     http.Header
		bodyWrites int
		fields     []string
	}{
		"a whole download": {backupBody, nil, -1, []string{"status=200", "size=300", "sent_bytes=300", `content_range=""`}},
		"a part from byte 100": {backupBody, rangeFrom(100), -1,
			[]string{"status=206", "size=300", "sent_bytes=200", `content_range="bytes 100-299/300"`}},
		"a range past the end": {backupBody, rangeFrom(900), -1,
			[]string{"status=416", "size=300", "sent_bytes=0", `content_range="bytes */300"`}},
		"a request for several ranges": {backupBody, http.Header{"Range": {"bytes=0-9,20-29"}}, -1,
			[]string{"status=200", "size=300", "sent_bytes=300", `content_range=""`}},
		"a client that broke off after the first part": {largeBody, nil, 1,
			[]string{"status=200", "size=120000", `content_range=""`}},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			backupSite := newBackupServerAs(t, role.Admin)
			writeBackupFile(t, backupSite.folder, backupName, test.body)

			recorder := sendBackupGetEndingAfter(backupSite, backupPath(backupName), test.header, test.bodyWrites)

			lines := logLinesOf(backupSite, "backup download")
			if len(lines) != 1 {
				t.Fatalf("the log holds %q, want one download", lines)
			}
			failUnlessLogLineHolds(t, lines[0], append(accountFieldsOf(backupSite), "level=INFO", "name="+backupName,
				"role=admin")...)
			failUnlessLogLineHolds(t, lines[0], test.fields...)
			sentBytes := loggedNumber(t, lines[0], "sent_bytes")
			if recorder.Code < http.StatusBadRequest && sentBytes != int64(recorder.Body.Len()) {
				t.Errorf("the log says %d bytes went out, want the %d the client got", sentBytes, recorder.Body.Len())
			}
			if test.bodyWrites > 0 && (sentBytes == 0 || sentBytes >= int64(len(test.body))) {
				t.Errorf("the log says %d bytes went out to a client that broke off, want fewer than the size",
					sentBytes)
			}
		})
	}
}

func TestABackupDownloadLogsTheStopOfARequestFromAnotherSite(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	for count, fetchSite := range []string{"cross-site", "same-site"} {
		sendBackupGet(backupSite, backupPath(backupName), http.Header{
			"Sec-Fetch-Site": {fetchSite}, "Sec-Fetch-Mode": {"navigate"},
		})

		lines := logLinesOf(backupSite, "backup download stopped")
		if len(lines) != count+1 {
			t.Fatalf("the log holds %q after the stop of a request from %s, want %d stops", lines, fetchSite, count+1)
		}
		failUnlessLogLineHolds(t, lines[count], append(accountFieldsOf(backupSite), "level=WARN",
			"reason=fetch-site", "path="+backupPath(backupName), "fetch_site="+fetchSite, "fetch_mode=navigate")...)
	}
	if lines := logLinesOf(backupSite, "backup download"); len(lines) != 0 {
		t.Errorf("the log holds %q, want no download", lines)
	}
}

func TestABackupDownloadLogsTheStopOfAScriptRequestByItsMode(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	sendBackupGet(backupSite, backupPath(backupName), http.Header{
		"Sec-Fetch-Site": {"same-origin"}, "Sec-Fetch-Mode": {"cors"},
	})

	lines := logLinesOf(backupSite, "backup download stopped")
	if len(lines) != 1 {
		t.Fatalf("the log holds %q, want one stop", lines)
	}
	failUnlessLogLineHolds(t, lines[0], append(accountFieldsOf(backupSite), "level=WARN", "reason=fetch-mode",
		"fetch_site=same-origin", "fetch_mode=cors")...)
}

func TestABackupDownloadLogsAFailedOpen(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("running as root, which opens a file whatever its mode says")
	}

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	if err := os.Chmod(filepath.Join(backupSite.folder, backupName), 0o000); err != nil {
		t.Fatalf("taking every right off the backup: %v", err)
	}

	recorder := sendBackupGet(backupSite, backupPath(backupName), nil)

	if got := errorResponseOf(t, recorder); recorder.Code != http.StatusInternalServerError || got.Code != "internal" {
		t.Errorf("GET %s of a backup of mode 0000 = %d %s, want 500 internal", backupPath(backupName),
			recorder.Code, recorder.Body.String())
	}
	lines := logLinesOf(backupSite, "backup download failed")
	if len(lines) != 1 {
		t.Fatalf("the log holds %q, want one failed download", lines)
	}
	failUnlessLogLineHolds(t, lines[0], append(accountFieldsOf(backupSite), "level=WARN", "name="+backupName)...)
	if !strings.Contains(lines[0], " err=") {
		t.Errorf("the log line %q names no error", lines[0])
	}
}

func TestABackupDownloadLogsNoRawRangeHeader(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	header := http.Header{"Range": {"bytes=" + strings.Repeat("0", 64<<10) + "100-"}}

	recorder := sendBackupGet(backupSite, backupPath(backupName), header)

	lines := logLinesOf(backupSite, "backup download")
	if recorder.Code != http.StatusPartialContent || len(lines) != 1 {
		t.Fatalf("GET %s with a long range = %d and the log %q, want 206 and one download", backupPath(backupName),
			recorder.Code, lines)
	}
	failUnlessLogLineHolds(t, lines[0], `content_range="bytes 100-299/300"`)
	if strings.Contains(lines[0], strings.Repeat("0", 64)) {
		t.Errorf("the log line holds the raw Range header, %d bytes long, want only the Content-Range sent",
			len(lines[0]))
	}
}

func TestABackupDownloadSendsNothingOnceTheRequestEnded(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)

	recorder := sendBackupGetEndingAfter(backupSite, backupPath(backupName), nil, 0)

	lines := logLinesOf(backupSite, "backup download")
	if recorder.Body.Len() != 0 || len(lines) != 1 {
		t.Fatalf("a request that ended once its status went out got %d bytes and the log %q, want none and one line",
			recorder.Body.Len(), lines)
	}
	failUnlessLogLineHolds(t, lines[0], "status=200", "sent_bytes=0")
}

func TestABackupDownloadGivesEachWriteAMinuteWhenTheSiteNamesNoWriteTimeout(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	var deadline time.Time
	startTime := time.Now()

	backupSite.handler.ServeHTTP(
		writeDeadlineRecordingWriter{ResponseWriter: httptest.NewRecorder(), deadline: &deadline},
		backupRequest(backupSite, backupPath(backupName), nil),
	)

	want := server.DefaultBackupDownloadWriteTimeout
	deadlineAfterStart := deadline.Sub(startTime)
	if want != time.Minute || deadlineAfterStart < want || deadlineAfterStart > want+5*time.Second {
		t.Errorf("the write deadline moved %v past the start with the default %v, want a minute", deadlineAfterStart, want)
	}
}

func TestABackupDownloadEndsWhenTheClientStopsReading(t *testing.T) {
	t.Parallel()

	folder := newBackupsFolder(t)
	largeBody := bytes.Repeat([]byte{'z'}, 32<<20)
	writeBackupFile(t, folder, backupName, largeBody)
	backupSite := backupServerOver(t, server.Config{
		SQLiteBackupFolder: backupfiles.Folder(folder), BackupDownloadWriteTimeout: 100 * time.Millisecond,
	}, role.Admin)
	handlerReturned := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(handlerReturned)
		backupSite.handler.ServeHTTP(w, r)
	}))
	t.Cleanup(site.Close)
	connection := dialAndStopReading(t, site, backupSite)

	select {
	case <-handlerReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("the download still ran 2s after the client stopped reading, want it ended at the write timeout")
	}
	_ = connection.Close()
	lines := logLinesOf(backupSite, "backup download")
	if len(lines) != 1 {
		t.Fatalf("the log holds %q, want one download", lines)
	}
	if sentBytes := loggedNumber(t, lines[0], "sent_bytes"); sentBytes >= int64(len(largeBody)) {
		t.Errorf("the log says %d bytes went out, want fewer than the %d of the backup", sentBytes, len(largeBody))
	}
}

// dialAndStopReading asks site for the backup over its own connection, reads 8 KB and returns the connection open.
func dialAndStopReading(t *testing.T, site *httptest.Server, backupSite backupServer) *net.TCPConn {
	t.Helper()
	address, err := net.ResolveTCPAddr("tcp", site.Listener.Addr().String())
	if err != nil {
		t.Fatalf("reading the address of the site: %v", err)
	}
	connection, err := net.DialTCP("tcp", nil, address)
	if err != nil {
		t.Fatalf("dialing the site: %v", err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := connection.SetReadBuffer(4096); err != nil {
		t.Fatalf("shrinking the read buffer: %v", err)
	}
	request := "GET " + backupPath(backupName) + " HTTP/1.1\r\nHost: " + address.String() + "\r\nCookie: " +
		backupSite.cookie.Name + "=" + backupSite.cookie.Value + "\r\n\r\n"
	if _, err := io.WriteString(connection, request); err != nil {
		t.Fatalf("sending the request: %v", err)
	}
	if err := connection.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("bounding the read: %v", err)
	}
	if _, err := io.ReadFull(connection, make([]byte, 8<<10)); err != nil {
		t.Fatalf("reading the start of the answer: %v", err)
	}
	return connection
}

func TestABackupDownloadClearsItsWriteDeadline(t *testing.T) {
	t.Parallel()

	folder := newBackupsFolder(t)
	writeBackupFile(t, folder, backupName, backupBody)
	backupSite := backupServerOver(t, server.Config{
		SQLiteBackupFolder: backupfiles.Folder(folder), BackupDownloadWriteTimeout: 500 * time.Millisecond,
	}, role.Admin)
	site := httptest.NewServer(backupSite.handler)
	t.Cleanup(site.Close)
	client := &http.Client{Transport: &http.Transport{}}
	t.Cleanup(client.CloseIdleConnections)
	downloadStatus, _ := getOverConnection(t, client, site.URL+backupPath(backupName), backupSite.cookie)
	if downloadStatus != http.StatusOK {
		t.Fatalf("the download answered %d, want 200", downloadStatus)
	}
	time.Sleep(700 * time.Millisecond)

	listStatus, isReused := getOverConnection(t, client, site.URL+sqliteBackupsRoute, backupSite.cookie)

	if listStatus != http.StatusOK || !isReused {
		t.Errorf("the list after the deadline passed answered %d over a kept connection %v, want 200 over it",
			listStatus, isReused)
	}
}

// getOverConnection sends a GET of address with cookie and returns its status and whether a kept connection carried it.
func getOverConnection(t *testing.T, client *http.Client, address string, cookie *http.Cookie) (int, bool) {
	t.Helper()
	var isReused bool
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { isReused = info.Reused }}
	ctx := httptrace.WithClientTrace(t.Context(), trace)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		t.Fatalf("building the request: %v", err)
	}
	request.AddCookie(cookie)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("GET %s: %v", address, err)
	}
	defer func() { _ = response.Body.Close() }()
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatalf("reading the answer of %s: %v", address, err)
	}
	return response.StatusCode, isReused
}

func TestABackupDownloadServesANavigationOrAToolRequest(t *testing.T) {
	t.Parallel()

	backupSite := newBackupServerAs(t, role.Admin)
	writeBackupFile(t, backupSite.folder, backupName, backupBody)
	tests := map[string]http.Header{
		"a click on the link":              {"Sec-Fetch-Site": {"same-origin"}, "Sec-Fetch-Mode": {"navigate"}},
		"an address typed in the browser":  {"Sec-Fetch-Site": {"none"}, "Sec-Fetch-Mode": {"navigate"}},
		"a tool sending no Fetch Metadata": nil,
	}

	for name, header := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			recorder := sendBackupGet(backupSite, backupPath(backupName), header)

			if recorder.Code != http.StatusOK || !bytes.Equal(recorder.Body.Bytes(), backupBody) {
				t.Errorf("GET %s = %d %s, want 200 and every byte", backupPath(backupName), recorder.Code,
					recorder.Body.String())
			}
		})
	}
}
