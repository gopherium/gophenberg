// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSourceFilesAreTheFilesASiteIsBuiltFrom(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		"notes.go": "", "go.mod": "", ".env": "", "store/store.go": "", "migrations/shared/00001_create.sql": "",
		"notes_test.go": "", ".notes.go.swp": "", "notes.go~": "", ".git/HEAD": "", "store/.env": "",
		"node_modules/a/index.js": "", "vendor/example.com/a/a.go": "", "store/testdata/a.go": "", "dev.log": "",
	})

	got := slices.Sorted(maps.Keys(sourceFilesIn(folder)))

	want := []string{".env", "go.mod", "migrations/shared/00001_create.sql", "notes.go", "store/store.go"}
	if !slices.Equal(got, want) {
		t.Errorf("sourceFilesIn() = %q, want %q", got, want)
	}
}

func TestAWrittenFileIsAChangedFile(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"notes.go": "package notes\n"})
	file := filepath.Join(folder, "notes.go")
	writeTime := time.Date(2026, time.March, 4, 10, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, writeTime, writeTime); err != nil {
		t.Fatalf("setting the time of notes.go: %v", err)
	}
	files := sourceFilesIn(folder)

	if got := files.changedFile(sourceFilesIn(folder)); got != "" {
		t.Errorf("changedFile() of the same files = %q, want none", got)
	}

	laterTime := writeTime.Add(time.Second)
	if err := os.Chtimes(file, laterTime, laterTime); err != nil {
		t.Fatalf("setting the time of notes.go: %v", err)
	}
	if got := files.changedFile(sourceFilesIn(folder)); got != "notes.go" {
		t.Errorf("changedFile() after notes.go was written = %q, want notes.go", got)
	}

	writeFiles(t, folder, map[string]string{"notes.go": "package notes\n\nvar a int\n"})
	if err := os.Chtimes(file, writeTime, writeTime); err != nil {
		t.Fatalf("setting the time of notes.go: %v", err)
	}
	if got := files.changedFile(sourceFilesIn(folder)); got != "notes.go" {
		t.Errorf("changedFile() after notes.go grew = %q, want notes.go", got)
	}
}

func TestTheChangedFileIsTheFirstByNameOfThoseThatDiffer(t *testing.T) {
	t.Parallel()

	files := sourceFiles{"b.go": {modifiedAt: 1}, "c.go": {modifiedAt: 1}, "d.go": {modifiedAt: 1}}

	for name, tc := range map[string]struct {
		laterFiles sourceFiles
		want       string
	}{
		"a new file":     {sourceFiles{"a.go": {modifiedAt: 2}, "b.go": {modifiedAt: 1}, "c.go": {modifiedAt: 1}}, "a.go"},
		"a deleted file": {sourceFiles{"b.go": {modifiedAt: 1}, "d.go": {modifiedAt: 2}}, "c.go"},
	} {
		if got := files.changedFile(tc.laterFiles); got != tc.want {
			t.Errorf("changedFile() with %s = %q, want %q", name, got, tc.want)
		}
	}
}

func TestSourceFilesOfAFolderThatIsGoneAreNone(t *testing.T) {
	t.Parallel()

	if got := sourceFilesIn(filepath.Join(t.TempDir(), "gone")); len(got) != 0 {
		t.Errorf("sourceFilesIn() of a folder that is gone = %v, want none", got)
	}
}

func TestAFileReachedByALinkChangesWithTheFileItself(t *testing.T) {
	t.Parallel()

	folder, linkedFolder := t.TempDir(), t.TempDir()
	writeFiles(t, linkedFolder, map[string]string{"notes.go": "package notes\n"})
	linkedFile := filepath.Join(linkedFolder, "notes.go")
	for name, target := range map[string]string{"notes.go": linkedFile, "more": linkedFolder} {
		if err := os.Symlink(target, filepath.Join(folder, name)); err != nil {
			t.Fatalf("making the link %s: %v", name, err)
		}
	}
	files := sourceFilesIn(folder)
	if names := slices.Collect(maps.Keys(files)); !slices.Equal(names, []string{"notes.go"}) {
		t.Errorf("sourceFilesIn() = %q, want the linked file and no linked folder", names)
	}

	writeFiles(t, linkedFolder, map[string]string{"notes.go": "package notes\n\nvar a int\n"})

	if got := files.changedFile(sourceFilesIn(folder)); got != "notes.go" {
		t.Errorf("changedFile() after the linked file was written = %q, want notes.go", got)
	}
}

func TestMigrationFilesAreOlderWhenNoFolderHoldsTheLastOneThatRan(t *testing.T) {
	t.Parallel()

	firstFile, bothFiles := filesWith("create")[0], filesWith("create", "fill")[0]
	version, err := databaseWith(t, ranLines("create", "fill")).recordedVersion(t.Context())
	if err != nil {
		t.Fatalf("recordedVersion() = %v, want the version of both files", err)
	}

	for name, tc := range map[string]struct {
		files migrationFiles
		want  bool
	}{
		"no folder":                          {nil, false},
		"a folder without the last file":     {migrationFiles{firstFile}, true},
		"a folder with it":                   {migrationFiles{bothFiles}, false},
		"two folders without it":             {migrationFiles{firstFile, firstFile}, true},
		"two folders, one of them with it":   {migrationFiles{firstFile, bothFiles}, false},
		"two folders, the other one with it": {migrationFiles{bothFiles, firstFile}, false},
	} {
		if got := tc.files.areOlderThan(version); got != tc.want {
			t.Errorf("areOlderThan() of %s = %t, want %t", name, got, tc.want)
		}
	}
}

func TestMigrationFilesAreTheOnesTheSiteRuns(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		textByName map[string]string
		want       bool
	}{
		"the files that ran, in both folders": {map[string]string{
			"migrations/shared/00001_create.sql": "create", "migrations/sqlite/00002_fill.sql": "fill"}, false},
		"a new file": {map[string]string{
			"migrations/shared/00001_create.sql": "create", "migrations/sqlite/00002_fill.sql": "fill",
			"migrations/sqlite/00003_tag.sql": "tag"}, true},
		"a new file in a package of its own": {map[string]string{
			"store/migrations/sqlite/00001_create.sql": "create", "store/migrations/sqlite/00002_fill.sql": "fill",
			"store/migrations/sqlite/00003_tag.sql": "tag"}, true},
		"files a site on SQLite does not run": {map[string]string{
			"migrations/sqlite/00001_create.sql": "create", "migrations/sqlite/00002_fill.sql": "fill",
			"migrations/postgres/00003_tag.sql": "tag", "migrations/00003_tag.sql": "tag", "queries/sqlite/00003_tag.sql": "tag",
			"migrations/sqlite/00003_tag.md": "tag", "migrations/sqlite/.00003_tag.sql": "tag"}, false},
		"files of two packages that are new only together": {map[string]string{
			"a/migrations/sqlite/00001_create.sql": "create", "b/migrations/sqlite/00002_fill.sql": "fill",
			"b/migrations/sqlite/00003_tag.sql": "tag"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			folder := t.TempDir()
			writeFiles(t, folder, tc.textByName)
			version, err := databaseWith(t, ranLines("create", "fill")).recordedVersion(t.Context())
			if err != nil {
				t.Fatalf("recordedVersion() = %v, want the version of both files", err)
			}

			if got := migrationFilesOf(folder, sourceFilesIn(folder)).hasNewFilesSince(version); got != tc.want {
				t.Errorf("hasNewFilesSince(%q) = %t, want %t", version, got, tc.want)
			}
		})
	}
}
