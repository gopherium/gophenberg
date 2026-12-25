// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/gopherium/gophenberg/sdk"
)

// pluginFiles returns migration files in each folder, each holding a statement that names its path.
func pluginFiles() fstest.MapFS {
	files := fstest.MapFS{}
	for _, filePath := range []string{
		"migrations/shared/00001_create_items.sql",
		"migrations/shared/00003_create_tags.sql",
		"migrations/shared/old/00009_create_drafts.sql",
		"migrations/postgres/00002_index_titles.sql",
		"migrations/sqlite/00002_index_titles_on_sqlite.sql",
	} {
		files[filePath] = &fstest.MapFile{Data: []byte("-- +goose Up\nSELECT '" + filePath + "';\n")}
	}
	return files
}

// postgresMigrations returns the migration files of pluginFiles that a PostgreSQL site runs.
func postgresMigrations(t *testing.T) fs.FS {
	t.Helper()

	engineView, err := EngineMigrations(pluginFiles(), sdk.Postgres)
	if err != nil {
		t.Fatalf("EngineMigrations() error = %v, want nil", err)
	}
	return engineView
}

func TestEngineMigrationsPutsTheEngineFilesAndTheSharedOnesAtOneRoot(t *testing.T) {
	t.Parallel()

	for engine, wantPathByName := range map[sdk.Engine]map[string]string{
		sdk.Postgres: {
			"00001_create_items.sql": "migrations/shared/00001_create_items.sql",
			"00002_index_titles.sql": "migrations/postgres/00002_index_titles.sql",
			"00003_create_tags.sql":  "migrations/shared/00003_create_tags.sql",
		},
		sdk.SQLite: {
			"00001_create_items.sql":           "migrations/shared/00001_create_items.sql",
			"00002_index_titles_on_sqlite.sql": "migrations/sqlite/00002_index_titles_on_sqlite.sql",
			"00003_create_tags.sql":            "migrations/shared/00003_create_tags.sql",
		},
	} {
		t.Run(string(engine), func(t *testing.T) {
			t.Parallel()

			files := pluginFiles()
			engineView, err := EngineMigrations(files, engine)
			if err != nil {
				t.Fatalf("EngineMigrations() error = %v, want nil", err)
			}

			wantNames := slices.Sorted(maps.Keys(wantPathByName))
			if err := fstest.TestFS(engineView, wantNames...); err != nil {
				t.Errorf("fstest.TestFS() = %v, want a file system that keeps the io/fs contract", err)
			}
			if names, err := fs.Glob(engineView, "*.sql"); err != nil || !slices.Equal(names, wantNames) {
				t.Errorf("fs.Glob(*.sql) = %q, %v, want %q", names, err, wantNames)
			}
			for name, sourcePath := range wantPathByName {
				if text, err := fs.ReadFile(engineView, name); err != nil || string(text) != string(files[sourcePath].Data) {
					t.Errorf("fs.ReadFile(%s) = %q, %v, want the text of %s", name, text, err, sourcePath)
				}
			}
		})
	}
}

func TestEngineMigrationsAnswersAnEmptyRootWhenNeitherFolderHoldsAFile(t *testing.T) {
	t.Parallel()

	engineView, err := EngineMigrations(migrationFiles("postgres/00001_create_items.sql"), sdk.SQLite)
	if err != nil {
		t.Fatalf("EngineMigrations() error = %v, want nil", err)
	}

	if err := fstest.TestFS(engineView); err != nil {
		t.Errorf("fstest.TestFS() = %v, want an empty file system that keeps the io/fs contract", err)
	}
}

func TestEngineMigrationsRejectsWhatItCannotPutAtOneRoot(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		files       fs.FS
		wantErrText string
	}{
		"one name in the shared folder and the engine folder": {
			files: migrationFiles("shared/00001_create_items.sql", "postgres/00001_create_items.sql"),
			wantErrText: "migrations/shared/00001_create_items.sql and migrations/postgres/00001_create_items.sql " +
				"have the same name",
		},
		"a shared folder it cannot read": {
			files:       unreadableFiles{FS: pluginFiles(), unreadablePath: "migrations/shared"},
			wantErrText: "reading the folder migrations/shared: open migrations/shared: permission denied",
		},
		"an engine folder it cannot read": {
			files:       unreadableFiles{FS: pluginFiles(), unreadablePath: "migrations/postgres"},
			wantErrText: "reading the folder migrations/postgres: open migrations/postgres: permission denied",
		},
		"no file system": {
			files:       nil,
			wantErrText: "returns nil from Migrations instead of its migration files",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := EngineMigrations(testCase.files, sdk.Postgres)
			if err == nil || err.Error() != testCase.wantErrText {
				t.Errorf("EngineMigrations() error = %v, want %q", err, testCase.wantErrText)
			}
		})
	}
}

func TestEngineMigrationsFindsNoNameOutsideItsRoot(t *testing.T) {
	t.Parallel()

	engineView := postgresMigrations(t)

	for _, name := range []string{
		"migrations/shared/00001_create_items.sql", "00002_index_titles_on_sqlite.sql", "old", "missing.sql",
	} {
		if _, err := fs.Stat(engineView, name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("fs.Stat(%s) error = %v, want fs.ErrNotExist", name, err)
		}
	}
	if _, err := fs.ReadDir(engineView, "old"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("fs.ReadDir(old) error = %v, want fs.ErrNotExist", err)
	}
}

func TestEngineMigrationsRootIsAFolderThatListsInPagesAndCannotBeRead(t *testing.T) {
	t.Parallel()

	engineView := postgresMigrations(t)
	root, err := engineView.Open(".")
	if err != nil {
		t.Fatalf("Open(.) error = %v, want nil", err)
	}
	defer func() { _ = root.Close() }()

	if _, err := root.Read(make([]byte, 1)); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("Read() on the root error = %v, want fs.ErrInvalid", err)
	}
	info, err := root.Stat()
	if err != nil || info.Name() != "." || !info.IsDir() || info.Mode() != fs.ModeDir|0o555 || info.Size() != 0 ||
		!info.ModTime().IsZero() || info.Sys() != nil {
		t.Errorf("Stat() on the root = %v, %v, want the folder . with no size, time or system data", info, err)
	}

	rootDirFile, isFolder := root.(fs.ReadDirFile)
	if !isFolder {
		t.Fatalf("Open(.) = %T, want an fs.ReadDirFile", root)
	}
	for _, page := range []struct {
		count     int
		wantCount int
		wantErr   error
	}{
		{count: 2, wantCount: 2},
		{count: 2, wantCount: 1},
		{count: 2, wantErr: io.EOF},
		{count: -1},
	} {
		entries, err := rootDirFile.ReadDir(page.count)
		if len(entries) != page.wantCount || !errors.Is(err, page.wantErr) {
			t.Errorf("ReadDir(%d) = %d entries, %v, want %d entries, %v", page.count, len(entries), err,
				page.wantCount, page.wantErr)
		}
	}
}
