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

func TestMakeE2EOnSQLiteNamesTheFileByAnAbsolutePath(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		sqliteDirArgs []string
		wantFolder    string
	}{
		"the default folder": {wantFolder: ".e2e-sqlite"},
		"a relative folder":  {sqliteDirArgs: []string{"E2E_SQLITE_DIR=.e2e-custom"}, wantFolder: ".e2e-custom"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root := makefileRepo(t)
			args := append([]string{"-n", "e2e-serve-mail", "E2E_ENGINE=sqlite"}, testCase.sqliteDirArgs...)

			out, err := makeIn(t, root, false, args...)

			want := `GOPHENBERG_DATABASE_URL="sqlite:` + filepath.Join(root, testCase.wantFolder, "site.db") + `"`
			if err != nil || !strings.Contains(out, want) {
				t.Errorf("make %v = %v with output %q, want %s", args, err, out, want)
			}
		})
	}
}
