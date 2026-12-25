// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	// createItemsSQL is the text of a migration file that creates one table.
	createItemsSQL = "-- +goose Up\nCREATE TABLE plugin_notes__items (title TEXT NOT NULL);\n"
	// indexTitlesSQL is the text of a migration file that indexes the titles of that table.
	indexTitlesSQL = "-- +goose Up\nCREATE INDEX plugin_notes__items_title ON plugin_notes__items (title);\n"
	// createTagsSQL is the text of a migration file that creates a second table.
	createTagsSQL = "-- +goose Up\nCREATE TABLE plugin_notes__tags (title TEXT NOT NULL);\n"
	// createItemsVersion is the version of the one file 00001 holding createItemsSQL.
	createItemsVersion = "1:8a850cddc0ac1b0aae45a1390861d7a20afb837a46f4c375533be2c06f68f262"
	// indexTitlesVersion is the version of the file 00001 holding createItemsSQL and 00002 holding indexTitlesSQL.
	indexTitlesVersion = "2:9b81db1953fdc7cdcf05f67d3b002fe447b071c5ba5e02a55a886ff0795ddf66"
	// createTagsVersion is the version of those two files and 00003 holding createTagsSQL.
	createTagsVersion = "3:0dd1973262b6f09072a53f0c47b1e6d7d3a5bf8af39625ced69bff3e199fdb44"
)

// unreadableFiles is a file system whose file or folder at unreadablePath fails to open.
type unreadableFiles struct {
	fs.FS
	unreadablePath string
}

// Open fails for the unreadable path and opens every other name in the embedded file system.
func (u unreadableFiles) Open(name string) (fs.File, error) {
	if name == u.unreadablePath {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return u.FS.Open(name)
}

// rootFiles returns files holding each text at its name, at the root.
func rootFiles(textByName map[string]string) fstest.MapFS {
	files := fstest.MapFS{}
	for name, text := range textByName {
		files[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return files
}

// filesInOrderOf returns the migration files at the root of files in number order, stopping t when it cannot read them.
func filesInOrderOf(t *testing.T, files fs.FS) []migrationFile {
	t.Helper()
	filesInOrder, err := migrationFilesOf(files)
	if err != nil {
		t.Fatalf("migrationFilesOf: %v", err)
	}
	return filesInOrder
}

func TestVersionOfIsTheHighestNumberThenTheHashOfEachNumberLengthAndText(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		textByName  map[string]string
		wantVersion string
	}{
		"one file": {
			textByName:  map[string]string{"00001_create_items.sql": createItemsSQL},
			wantVersion: createItemsVersion,
		},
		"two files": {
			textByName:  map[string]string{"00001_create_items.sql": createItemsSQL, "00002_index_titles.sql": indexTitlesSQL},
			wantVersion: indexTitlesVersion,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			version := versionOf(filesInOrderOf(t, rootFiles(testCase.textByName))).String()
			if version != testCase.wantVersion {
				t.Errorf("versionOf(%v) = %q, want %q", slices.Sorted(maps.Keys(testCase.textByName)), version,
					testCase.wantVersion)
			}
		})
	}
}

func TestVersionOfLeavesOutFileNamesAndWindowsLineEndings(t *testing.T) {
	t.Parallel()

	for name, textByName := range map[string]map[string]string{
		"another name":                      {"00001_create_reservations.sql": createItemsSQL},
		"fewer leading zeros":               {"1_create_items.sql": createItemsSQL},
		"Windows line endings":              {"00001_create_items.sql": strings.ReplaceAll(createItemsSQL, "\n", "\r\n")},
		"a Windows line ending on one line": {"00001_create_items.sql": strings.Replace(createItemsSQL, "\n", "\r\n", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if version := versionOf(filesInOrderOf(t, rootFiles(textByName))).String(); version != createItemsVersion {
				t.Errorf("versionOf = %q, want %q", version, createItemsVersion)
			}
		})
	}
}

func TestVersionOfChangesWithEachNumberAndByte(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct{ firstFiles, secondFiles map[string]string }{
		"a byte of a file": {
			firstFiles:  map[string]string{"00001_create_items.sql": createItemsSQL},
			secondFiles: map[string]string{"00001_create_items.sql": createItemsSQL + "\n"},
		},
		"a lone carriage return": {
			firstFiles:  map[string]string{"00001_create_items.sql": createItemsSQL},
			secondFiles: map[string]string{"00001_create_items.sql": createItemsSQL + "\r"},
		},
		"the number of a file below the highest": {
			firstFiles:  map[string]string{"00001_create_items.sql": createItemsSQL, "00003_index_titles.sql": indexTitlesSQL},
			secondFiles: map[string]string{"00002_create_items.sql": createItemsSQL, "00003_index_titles.sql": indexTitlesSQL},
		},
		"a byte moved into the next file": {
			firstFiles:  map[string]string{"00001_create_items.sql": "ab", "00002_index_titles.sql": "c"},
			secondFiles: map[string]string{"00001_create_items.sql": "a", "00002_index_titles.sql": "bc"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			firstVersion := versionOf(filesInOrderOf(t, rootFiles(testCase.firstFiles)))
			secondVersion := versionOf(filesInOrderOf(t, rootFiles(testCase.secondFiles)))
			if firstVersion == secondVersion {
				t.Errorf("versionOf gives %q for both, want two versions", firstVersion)
			}
		})
	}
}

func TestVersionUpToCoversOnlyTheFilesNumberedUpToIt(t *testing.T) {
	t.Parallel()

	filesInOrder := filesInOrderOf(t, rootFiles(map[string]string{
		"00001_create_items.sql": createItemsSQL,
		"00002_index_titles.sql": indexTitlesSQL,
		"00005_create_tags.sql":  createTagsSQL,
	}))
	fullVersion := versionOf(filesInOrder).String()
	if !strings.HasPrefix(fullVersion, "5:") {
		t.Errorf("versionOf(files) = %q, want the version of all three files", fullVersion)
	}
	for maxNumber, wantVersion := range map[int64]string{
		1: createItemsVersion, 2: indexTitlesVersion, 4: indexTitlesVersion, 5: fullVersion,
	} {
		if version := versionUpTo(filesInOrder, maxNumber).String(); version != wantVersion {
			t.Errorf("versionUpTo(files, %d) = %q, want %q", maxNumber, version, wantVersion)
		}
	}
}

func TestVersionsByFileNumberHoldsTheVersionOfTheFilesUpToEachNumber(t *testing.T) {
	t.Parallel()

	filesInOrder := filesInOrderOf(t, rootFiles(map[string]string{
		"00001_create_items.sql": strings.ReplaceAll(createItemsSQL, "\n", "\r\n"),
		"00002_index_titles.sql": indexTitlesSQL,
		"00003_create_tags.sql":  createTagsSQL,
		"00007_create_items.sql": createItemsSQL,
	}))

	versions := versionsByFileNumber(filesInOrder)

	wantVersions := map[int64]string{
		1: createItemsVersion, 2: indexTitlesVersion, 3: createTagsVersion, 7: versionOf(filesInOrder).String(),
	}
	if !maps.Equal(versions, wantVersions) {
		t.Errorf("versionsByFileNumber(files) = %v, want %v", versions, wantVersions)
	}
}

func TestMigrationFilesOfReadsEachFileAtTheRootInNumberOrder(t *testing.T) {
	t.Parallel()

	filesInOrder := filesInOrderOf(t, rootFiles(map[string]string{
		"10_index_titles.sql": indexTitlesSQL,
		"2_create_items.sql":  createItemsSQL,
	}))

	wantFiles := []migrationFile{{number: 2, text: createItemsSQL}, {number: 10, text: indexTitlesSQL}}
	if !slices.Equal(filesInOrder, wantFiles) {
		t.Errorf("migrationFilesOf = %v, want %v", filesInOrder, wantFiles)
	}
}

func TestMigrationFilesOfRejectsWhatItCannotRead(t *testing.T) {
	t.Parallel()

	files := rootFiles(map[string]string{"00001_create_items.sql": createItemsSQL})
	for name, testCase := range map[string]struct {
		files       fs.FS
		wantErrText string
	}{
		"a root it cannot list": {
			files:       unreadableFiles{FS: files, unreadablePath: "."},
			wantErrText: "reading the migration files: open .: permission denied",
		},
		"a file it cannot read": {
			files:       unreadableFiles{FS: files, unreadablePath: "00001_create_items.sql"},
			wantErrText: "reading 00001_create_items.sql: open 00001_create_items.sql: permission denied",
		},
		"a name with no number": {
			files:       rootFiles(map[string]string{"create_items.sql": createItemsSQL}),
			wantErrText: "create_items.sql does not start with a migration number",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := migrationFilesOf(testCase.files); err == nil || err.Error() != testCase.wantErrText {
				t.Errorf("migrationFilesOf error = %v, want %q", err, testCase.wantErrText)
			}
		})
	}
}

func TestRecordedVersionOfReadsBackTheTextOfEachVersion(t *testing.T) {
	t.Parallel()

	for _, text := range []string{createItemsVersion, indexTitlesVersion} {
		version, isReadable := recordedVersionOf(text)
		if !isReadable || version.String() != text {
			t.Errorf("recordedVersionOf(%q) = %q, %v, want the same text, true", text, version, isReadable)
		}
	}
}

func TestRecordedVersionOfCannotReadATextNoVersionWrites(t *testing.T) {
	t.Parallel()

	filesHash := strings.TrimPrefix(indexTitlesVersion, "2:")
	for name, text := range map[string]string{
		"no text":                      "",
		"no colon":                     "2" + filesHash,
		"no number":                    ":" + filesHash,
		"a number of zero":             "0:" + filesHash,
		"a number below zero":          "-2:" + filesHash,
		"a number with a leading zero": "02:" + filesHash,
		"a number with a plus sign":    "+2:" + filesHash,
		"a number past 64 bits":        "9223372036854775808:" + filesHash,
		"a space before the number":    " 2:" + filesHash,
		"a short hash":                 "2:" + filesHash[:62],
		"a long hash":                  "2:" + filesHash + "00",
		"a hash in capitals":           "2:" + strings.ToUpper(filesHash),
		"a hash that is not hex":       "2:" + strings.Repeat("g", 64),
		"a second colon":               indexTitlesVersion + ":1",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if version, isReadable := recordedVersionOf(text); isReadable {
				t.Errorf("recordedVersionOf(%q) = %q, true, want false", text, version)
			}
		})
	}
}
