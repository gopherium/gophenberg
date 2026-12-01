// SPDX-License-Identifier: Apache-2.0

package makefile_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// makefileRepo returns a directory holding only the Makefile, with its path free of symbolic links.
func makefileRepo(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolving the temporary folder: %v", err)
	}
	makefile, err := os.ReadFile(filepath.Join("..", "..", "Makefile"))
	if err != nil {
		t.Fatalf("reading the Makefile: %v", err)
	}
	writeFile(t, filepath.Join(root, "Makefile"), string(makefile))
	return root
}

func TestMakeE2EOnSQLiteResetsAndServesOneFileByItsAbsolutePath(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		sqliteDirOf  func(root string) string
		wantFolderOf func(root string) string
	}{
		"the default folder": {
			sqliteDirOf:  func(string) string { return "" },
			wantFolderOf: func(root string) string { return filepath.Join(root, ".e2e-sqlite") },
		},
		"a relative folder": {
			sqliteDirOf:  func(string) string { return ".e2e-custom" },
			wantFolderOf: func(root string) string { return filepath.Join(root, ".e2e-custom") },
		},
		"an absolute folder with a space": {
			sqliteDirOf:  func(root string) string { return filepath.Join(root, "e2e data") },
			wantFolderOf: func(root string) string { return filepath.Join(root, "e2e data") },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := makefileRepo(t)
			args := []string{"-n", "e2e-db-reset", "e2e-serve-mail", "E2E_ENGINE=sqlite"}
			if sqliteDir := testCase.sqliteDirOf(root); sqliteDir != "" {
				args = append(args, "E2E_SQLITE_DIR="+sqliteDir)
			}

			out, err := makeIn(t, root, false, args...)

			wantFile := filepath.Join(testCase.wantFolderOf(root), "site.db")
			for _, want := range []string{`touch "` + wantFile + `"`, `GOPHENBERG_DATABASE_URL="sqlite:` + wantFile + `"`} {
				if err != nil || !strings.Contains(out, want) {
					t.Errorf("make %v = %v with output %q, want %s", args, err, out, want)
				}
			}
		})
	}
}

func TestMakeE2EOnSQLiteResetRemovesOnlyTheSiteFilesFromItsFolder(t *testing.T) {
	t.Parallel()

	for name, folderOf := range map[string]func(root string) string{
		"the checkout folder":   func(root string) string { return root },
		"a folder with a space": func(root string) string { return filepath.Join(root, "e2e data") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := makefileRepo(t)
			folder := folderOf(root)
			filesToKeep := map[string]string{"notes.txt": "notes", "site.db.sql": "a dump of the site"}
			for name, body := range filesToKeep {
				writeFile(t, filepath.Join(folder, name), body)
			}
			writeFile(t, filepath.Join(folder, "site.db"), "old site")
			for _, name := range []string{"site.db-wal", "site.db-shm", "site.db-journal", "site.db.migrate.lock"} {
				writeFile(t, filepath.Join(folder, name), "old")
			}
			writeFile(t, filepath.Join(folder, "site.db.backups", "old.sqlite"), "old backup")
			args := []string{"e2e-db-reset", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR=" + folder}

			out, err := makeIn(t, root, false, args...)

			if err != nil {
				t.Fatalf("make %v = %v with output %q", args, err, out)
			}
			for name, body := range filesToKeep {
				if bodyAfterReset, err := os.ReadFile(filepath.Join(folder, name)); err != nil || string(bodyAfterReset) != body {
					t.Errorf("%s after the reset = %q, %v, want %q kept", name, bodyAfterReset, err, body)
				}
			}
			if siteDatabase, err := os.ReadFile(filepath.Join(folder, "site.db")); err != nil || len(siteDatabase) != 0 {
				t.Errorf("site.db after the reset = %q, %v, want an empty file", siteDatabase, err)
			}
			for _, entry := range []string{"site.db-wal", "site.db-shm", "site.db-journal", "site.db.migrate.lock",
				"site.db.backups"} {
				if _, err := os.Stat(filepath.Join(folder, entry)); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("%s after the reset: %v, want it removed", entry, err)
				}
			}
		})
	}
}

func TestMakeE2EOnSQLiteStopsOnAnEmptyFolder(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][]string{
		"the reset on an empty folder":     {"-n", "e2e-db-reset", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR="},
		"the reset on a folder of spaces":  {"-n", "e2e-db-reset", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR=  "},
		"the mail site on an empty folder": {"-n", "e2e-serve-mail", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR="},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out, err := makeIn(t, makefileRepo(t), false, args...)

			if err == nil || !strings.Contains(out, "E2E_SQLITE_DIR") || strings.Contains(out, "rm -rf") ||
				strings.Contains(out, "./gophenberg") {
				t.Errorf("make %v = %v with output %q, want it stopped on E2E_SQLITE_DIR before any command", args, err,
					out)
			}
		})
	}
}

func TestMakeTestRunsOnSQLiteWithAnEmptyE2EFolder(t *testing.T) {
	t.Parallel()

	args := []string{"-n", "test", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR="}

	out, err := makeIn(t, makefileRepo(t), false, args...)

	if err != nil || !strings.Contains(out, "go test ./...") {
		t.Errorf("make %v = %v with output %q, want the go test command", args, err, out)
	}
}

func TestMakeE2EMediaRunsOnSQLiteWithAnEmptyE2EFolder(t *testing.T) {
	t.Parallel()

	root := makefileRepo(t)
	mediaDir := filepath.Join(root, ".e2e-media")
	args := []string{"e2e-media", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR=", "E2E_MEDIA_DIR=" + mediaDir}

	out, err := makeIn(t, root, false, args...)

	if info, statErr := os.Stat(mediaDir); err != nil || statErr != nil || !info.IsDir() {
		t.Errorf("make %v = %v with output %q and the media folder %v, want the media folder made", args, err, out,
			statErr)
	}
}
