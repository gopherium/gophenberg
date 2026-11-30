// SPDX-License-Identifier: Apache-2.0

package makefile_test

import (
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

func TestMakeE2EOnSQLiteStopsOnAnEmptyFolder(t *testing.T) {
	t.Parallel()

	for name, sqliteDir := range map[string]string{"an empty folder": "", "a folder of spaces": "  "} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			args := []string{"-n", "e2e-db-reset", "E2E_ENGINE=sqlite", "E2E_SQLITE_DIR=" + sqliteDir}

			out, err := makeIn(t, makefileRepo(t), false, args...)

			if err == nil || !strings.Contains(out, "E2E_SQLITE_DIR") || strings.Contains(out, "rm -rf") {
				t.Errorf("make %v = %v with output %q, want it stopped on E2E_SQLITE_DIR before any rm -rf", args, err,
					out)
			}
		})
	}
}
