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

// unreadableFolder is an admin folder whose files cannot be read.
type unreadableFolder struct{}

// Open answers every name with a permission error.
func (unreadableFolder) Open(string) (fs.File, error) {
	return nil, fs.ErrPermission
}

// folderWithUnreadablePage is an admin folder whose index.html cannot be read.
type folderWithUnreadablePage struct{ fs.FS }

// Open answers index.html with a permission error and every other name with the folder's own file.
func (f folderWithUnreadablePage) Open(name string) (fs.File, error) {
	if name == "index.html" {
		return nil, fs.ErrPermission
	}
	return f.FS.Open(name)
}

// adminFolder returns an admin folder with its page, an asset and a private note.
func adminFolder() fstest.MapFS {
	return fstest.MapFS{
		"index.html":        {Data: []byte("<!doctype html><title>Gophenberg</title>")},
		"assets/app.js":     {Data: []byte("console.log('app')")},
		"private-notes.txt": {Data: []byte("operator notes")},
	}
}

func TestAdminIsUnavailableWhenItsPageCannotBeRead(t *testing.T) {
	t.Parallel()

	folderWithoutPage := adminFolder()
	delete(folderWithoutPage, "index.html")

	for name, folder := range map[string]fs.FS{
		"the folder is unreadable": unreadableFolder{},
		"the page is unreadable":   folderWithUnreadablePage{adminFolder()},
		"the page is missing":      folderWithoutPage,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := server.NewServer(server.Config{Users: newFakeUserStore(), Web: folder})

			for _, path := range []string{"/admin/", "/admin/content/post/1/edit", "/admin/assets/"} {
				recorder := doRequest(t, handler, http.MethodGet, path, "")

				if recorder.Code != http.StatusServiceUnavailable {
					t.Errorf("GET %s = %d, want %d", path, recorder.Code, http.StatusServiceUnavailable)
				}
				if got, want := recorder.Body.String(), "the admin page is unavailable\n"; got != want {
					t.Errorf("GET %s = %q, want %q", path, got, want)
				}
				if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("GET %s Cache-Control = %q, want no-store", path, got)
				}
			}
		})
	}
}

func TestAssetStillServesWhenThePageCannotBeRead(t *testing.T) {
	t.Parallel()

	handler := server.NewServer(server.Config{
		Users: newFakeUserStore(),
		Web:   folderWithUnreadablePage{adminFolder()},
	})

	recorder := doRequest(t, handler, http.MethodGet, "/admin/assets/app.js", "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "console.log") {
		t.Errorf("body = %q, want the asset contents", body)
	}
}
