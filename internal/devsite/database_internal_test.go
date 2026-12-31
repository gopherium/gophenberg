// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
)

// databaseText returns the text of the file called name in folder, "missing" when it is not there.
func databaseText(t *testing.T, folder, name string) string {
	t.Helper()

	text, err := os.ReadFile(filepath.Join(folder, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "missing"
	}
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(text)
}

// ranLines returns the lines the stand-in core adds to its database for migration files with these texts.
func ranLines(texts ...string) string {
	var lines strings.Builder
	for index, text := range texts {
		_, _ = fmt.Fprintf(&lines, "ran %d %q\n", index+1, text)
	}
	return lines.String()
}

// filesWith returns the migration files of a plugin that hold these texts.
func filesWith(texts ...string) migrationFiles {
	textByName := map[string]string{}
	for index, text := range texts {
		textByName[fmt.Sprintf("%05d_change.sql", index+1)] = text
	}
	return migrationFiles{pluginmigrations.FilesOf(textByName)}
}

// databaseWith returns the database of a site in a new folder that holds text.
func databaseWith(t *testing.T, text string) *database {
	t.Helper()

	siteDatabase := &database{folder: t.TempDir()}
	siteDatabase.recordedVersion = func(ctx context.Context) (string, error) {
		return standInVersion(ctx, "sqlite:"+filepath.Join(siteDatabase.folder, databaseName), "notes")
	}
	writeDatabase(t, siteDatabase, text)
	return siteDatabase
}

// writeDatabase replaces what d holds with text.
func writeDatabase(t *testing.T, d *database, text string) {
	t.Helper()

	writeFiles(t, d.folder, map[string]string{databaseName: text})
}

// mustCopyBeforeNewFiles copies the database before new ones of files run on it, failing the test on an error.
func mustCopyBeforeNewFiles(t *testing.T, d *database, files migrationFiles) {
	t.Helper()

	if err := d.copyBeforeNewFiles(t.Context(), files); err != nil {
		t.Fatalf("copyBeforeNewFiles() = %v, want none", err)
	}
}

// mustRestoreCopy puts the copy in place of the database and returns the name of the replaced one.
func mustRestoreCopy(t *testing.T, d *database) string {
	t.Helper()

	replacedName, err := d.restoreCopy()
	if err != nil {
		t.Fatalf("restoreCopy() = %v, want the copy", err)
	}
	return replacedName
}

func TestTheCopyIsTheDatabaseFromBeforeANewFileRan(t *testing.T) {
	t.Parallel()

	olderText := ranLines("create") + "one note\n"
	newerText := ranLines("create", "half") + "one note\nan hour of work\n"
	siteDatabase := databaseWith(t, olderText)
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "half"))
	writeDatabase(t, siteDatabase, newerText)

	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "whole"))

	if !siteDatabase.hasCopyFor(filesWith("create", "whole")) {
		t.Fatal("hasCopyFor() of the finished file = false, want the copy from before it ran")
	}
	firstReplacedName := mustRestoreCopy(t, siteDatabase)
	if got := databaseText(t, siteDatabase.folder, databaseName); got != olderText {
		t.Errorf("the database holds %q, want it as before the file ran", got)
	}
	if siteDatabase.hasCopyFor(filesWith("create", "whole")) {
		t.Error("hasCopyFor() on the copy itself = true, want none, as going back again changes nothing")
	}

	writeDatabase(t, siteDatabase, "2 ran again")
	time.Sleep(2 * time.Millisecond)
	secondReplacedName := mustRestoreCopy(t, siteDatabase)
	for name, want := range map[string]string{
		databaseName: olderText, firstReplacedName: newerText, secondReplacedName: "2 ran again",
	} {
		if got := databaseText(t, siteDatabase.folder, name); got != want {
			t.Errorf("%s holds %q after the second time, want %q", name, got, want)
		}
	}
}

func TestTheCopyStaysUntilAllItsNewFilesRan(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, "demo posts\n")
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "a typing mistake"))
	writeDatabase(t, siteDatabase, "demo posts\n"+ranLines("create"))

	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "fill"))

	if got := databaseText(t, siteDatabase.folder, databaseCopyName); got != "demo posts\n" {
		t.Errorf("the copy holds %q, want the database from before both files", got)
	}

	textOfBoth := "demo posts\n" + ranLines("create", "fill")
	writeDatabase(t, siteDatabase, textOfBoth)
	siteDatabase.isCopyOutdated = true
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "fill", "tag"))
	if got := databaseText(t, siteDatabase.folder, databaseCopyName); got != textOfBoth {
		t.Errorf("the copy holds %q, want the database from before the third file", got)
	}

	writeDatabase(t, siteDatabase, "demo posts\n"+ranLines("create", "fill", "tag"))
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "fill", "tag", "link"))
	if got := databaseText(t, siteDatabase.folder, databaseCopyName); got != textOfBoth {
		t.Errorf("the copy holds %q after a fourth file, want it unchanged while the third can still change", got)
	}
}

func TestARestoredCopyIsKeptUntilAllItsNewFilesRanAgain(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, ranLines("create"))
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "add color", "index color"))
	writeDatabase(t, siteDatabase, ranLines("create", "add color", "index color"))
	siteDatabase.isCopyOutdated = true
	mustRestoreCopy(t, siteDatabase)
	writeDatabase(t, siteDatabase, ranLines("create", "add tint"))

	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "add tint", "index tint"))

	if got := databaseText(t, siteDatabase.folder, databaseCopyName); got != ranLines("create") {
		t.Errorf("the copy holds %q, want the database from before both files", got)
	}
	if !siteDatabase.hasCopyFor(filesWith("create", "add shade", "index shade")) {
		t.Error("hasCopyFor() of the first file changed again = false, want the copy")
	}
}

func TestTheCopyIsMadeAnewAsLongAsNoneOfItsFilesRan(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, "the morning\n")
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("a typing mistake"))
	writeDatabase(t, siteDatabase, "the morning\nthe afternoon\n")

	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create"))

	if got := databaseText(t, siteDatabase.folder, databaseCopyName); got != "the morning\nthe afternoon\n" {
		t.Errorf("the copy holds %q, want all that was typed until now", got)
	}
}

func TestNoCopyIsMadeWithoutANewFile(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		ranTexts []string
		files    migrationFiles
	}{
		"no file at all":          {nil, nil},
		"the files are the same":  {[]string{"create"}, filesWith("create")},
		"the newest file is gone": {[]string{"create", "fill"}, filesWith("create")},
		"an older file changed":   {[]string{"create"}, filesWith("create more", "fill")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			siteDatabase := databaseWith(t, ranLines(tc.ranTexts...))

			mustCopyBeforeNewFiles(t, siteDatabase, tc.files)

			if got := databaseText(t, siteDatabase.folder, databaseCopyName); got != "missing" {
				t.Errorf("%s holds %q, want no copy", databaseCopyName, got)
			}
			if siteDatabase.hasCopyFor(tc.files) {
				t.Error("hasCopyFor() = true, want none")
			}
		})
	}
}

func TestTheCopyIsNoneForAPluginWhoseOlderFileChanged(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, ranLines("create"))
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "fill"))
	writeDatabase(t, siteDatabase, ranLines("create", "fill"))

	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create more", "fill"))

	if siteDatabase.hasCopyFor(filesWith("create more", "fill")) {
		t.Error("hasCopyFor() with the older file changed = true, want none, the copy holds what it made")
	}
}

func TestAnOpenDatabaseIsReplacedByAnotherFile(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, "one note")
	writeFiles(t, siteDatabase.folder, map[string]string{
		databaseName + "-wal": "last note", databaseName + "-shm": "index", databaseCopyName: "none",
	})
	openDatabase, err := os.Open(filepath.Join(siteDatabase.folder, databaseName))
	if err != nil {
		t.Fatalf("opening the database: %v", err)
	}
	defer func() { _ = openDatabase.Close() }()

	replacedName := mustRestoreCopy(t, siteDatabase)

	if text, err := io.ReadAll(openDatabase); string(text) != "one note" {
		t.Errorf("the program that has the database open reads %q, %v, want the replaced one", text, err)
	}
	for name, want := range map[string]string{
		databaseName: "none", databaseName + "-wal": "missing", databaseName + "-shm": "missing",
		replacedName: "one note", replacedName + "-wal": "last note", replacedName + "-shm": "index",
	} {
		if got := databaseText(t, siteDatabase.folder, name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
}

func TestTheUnwrittenPartOfADatabaseIsCopiedWithIt(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		databaseName: "posts", databaseName + walSuffix: "last post", databaseCopyName + walSuffix: "of an older copy",
	})

	if err := copyDatabase(folder, databaseName, databaseCopyName); err != nil {
		t.Fatalf("copyDatabase() = %v, want a copy", err)
	}
	if got := databaseText(t, folder, databaseCopyName+walSuffix); got != "last post" {
		t.Errorf("the copy's log holds %q, want the one of the database", got)
	}

	removeFile(t, folder, databaseName+walSuffix)
	if err := copyDatabase(folder, databaseName, databaseCopyName); err != nil {
		t.Fatalf("copyDatabase() without a log = %v, want a copy", err)
	}
	if got := databaseText(t, folder, databaseCopyName+walSuffix); got != "missing" {
		t.Errorf("the copy's log holds %q, want none as the database has none", got)
	}
}

func TestACopyWithoutTheUnwrittenPartIsAnError(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{databaseName: "posts", databaseName + walSuffix + "/file": ""})

	if err := copyDatabase(folder, databaseName, databaseCopyName); err == nil {
		t.Error("copyDatabase() with a log that cannot be read = nil, want an error")
	}
}

func TestACopyThatFailedIsNoCopy(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, ranLines("create"))
	mustCopyBeforeNewFiles(t, siteDatabase, filesWith("create", "fill"))
	writeDatabase(t, siteDatabase, ranLines("create", "fill"))
	siteDatabase.isCopyOutdated = true
	removeFile(t, siteDatabase.folder, databaseCopyName)
	writeFiles(t, siteDatabase.folder, map[string]string{databaseCopyName + "/file": ""})

	err := siteDatabase.copyBeforeNewFiles(t.Context(), filesWith("create", "fill", "tag"))

	if err == nil || !strings.Contains(err.Error(), "copying the database") {
		t.Errorf("copyBeforeNewFiles() over a folder = %v, want an error on the copy", err)
	}
	if siteDatabase.hasCopyFor(filesWith("create", "fill more", "tag")) {
		t.Error("hasCopyFor() after a copy that failed = true, want none")
	}
}

func TestADatabaseThatCannotBeMovedStays(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("running as root, which writes to a folder whatever its mode says")
	}
	siteDatabase := databaseWith(t, "an hour of work")
	folder := siteDatabase.folder
	writeFiles(t, folder, map[string]string{databaseCopyName: "one note", nextDatabaseName: "of a try that failed"})
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatalf("closing the folder to changes: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	_, err := siteDatabase.restoreCopy()

	if err == nil || !strings.Contains(err.Error(), "replacing the database") {
		t.Errorf("restoreCopy() in a folder that takes no change = %v, want an error on the move", err)
	}
	if got := databaseText(t, folder, databaseName); got != "an hour of work" {
		t.Errorf("the database holds %q, want it untouched", got)
	}
}

func TestADatabaseIsReplacedWithItsWholeLogOrNotAtAll(t *testing.T) {
	t.Parallel()

	const replacedName = "site-replaced.db"
	textByName := map[string]string{
		databaseName: "posts", databaseName + walSuffix: "last post", databaseName + shmSuffix: "index",
		nextDatabaseName: "older posts", nextDatabaseName + walSuffix: "older last post",
	}
	for _, suffix := range []string{"", walSuffix, shmSuffix} {
		folder := t.TempDir()
		writeFiles(t, folder, textByName)
		writeFiles(t, folder, map[string]string{replacedName + suffix + "/file": ""})

		err := replaceDatabase(folder, replacedName)

		if err == nil || !strings.Contains(err.Error(), "replacing the database of the site: ") ||
			strings.Count(err.Error(), "rename ") != 1 {
			t.Errorf("replaceDatabase() with a folder at %s = %v, want the one move that failed", replacedName+suffix, err)
		}
		for name, want := range textByName {
			if got := databaseText(t, folder, name); got != want {
				t.Errorf("%s holds %q after the move to %s failed, want %q", name, got, replacedName+suffix, want)
			}
		}
	}
}

func TestRenamingsAreUndoneFromTheLastToTheFirst(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		databaseName: "posts", nextDatabaseName: "older posts", databaseCopyName: "a copy", "taken/file": "",
	})

	err := renameAll(folder, []renaming{
		{from: databaseName, to: "site-replaced.db"}, {from: nextDatabaseName, to: databaseName},
		{from: databaseCopyName, to: "taken"},
	})

	if err == nil {
		t.Error("renameAll() to the name of a folder = nil, want an error")
	}
	for name, want := range map[string]string{
		databaseName: "posts", nextDatabaseName: "older posts", databaseCopyName: "a copy", "site-replaced.db": "missing",
	} {
		if got := databaseText(t, folder, name); got != want {
			t.Errorf("%s holds %q after the last renaming failed, want %q", name, got, want)
		}
	}
}

func TestADatabaseStaysWhenItsCopyCannotBeRead(t *testing.T) {
	t.Parallel()

	siteDatabase := databaseWith(t, "an hour of work")

	if _, err := siteDatabase.restoreCopy(); err == nil {
		t.Error("restoreCopy() without a copy = nil, want an error")
	}
	if got := databaseText(t, siteDatabase.folder, databaseName); got != "an hour of work" {
		t.Errorf("the database holds %q, want it untouched", got)
	}
}
