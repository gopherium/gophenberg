// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gopherium/gophenberg/internal/server"
)

// unreadableIndex is a web bundle whose index.html cannot be read, the way an operator's folder breaks when the
// file's permissions change or the file is removed while the server runs.
type unreadableIndex struct{ fs.FS }

func (u unreadableIndex) Open(name string) (fs.File, error) {
	if name == "index.html" {
		return nil, fs.ErrPermission
	}
	return u.FS.Open(name)
}

func unreadableIndexServer(t *testing.T) http.Handler {
	t.Helper()
	return server.NewServer(server.Config{
		Users: newFakeUserStore(),
		Web: unreadableIndex{fstest.MapFS{
			"index.html":          {Data: []byte("<!doctype html><title>Gophenberg</title>")},
			"assets/app.js":       {Data: []byte("console.log('app')")},
			"private-notes.txt":   {Data: []byte("operator notes")},
			"languages/en.json":   {Data: []byte(`{"hello":"Hello"}`)},
			"assets/vendor/a.css": {Data: []byte("body{}")},
		}},
	})
}

func TestAdminAnswersAnErrorWhenThePageCannotBeRead(t *testing.T) {
	t.Parallel()

	recorder := doRequest(t, unreadableIndexServer(t), http.MethodGet, "/admin/", "")

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if body := recorder.Body.String(); strings.Contains(body, "private-notes.txt") {
		t.Errorf("body = %q, want no folder listing", body)
	}
}

func TestAppRouteAnswersAnErrorWhenThePageCannotBeRead(t *testing.T) {
	t.Parallel()

	recorder := doRequest(t, unreadableIndexServer(t), http.MethodGet, "/admin/content/post/1/edit", "")

	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	if body := recorder.Body.String(); strings.Contains(body, "private-notes.txt") {
		t.Errorf("body = %q, want no folder listing", body)
	}
}

func TestAssetStillServesWhenThePageCannotBeRead(t *testing.T) {
	t.Parallel()

	recorder := doRequest(t, unreadableIndexServer(t), http.MethodGet, "/admin/assets/app.js", "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "console.log") {
		t.Errorf("body = %q, want the asset contents", body)
	}
}
