// SPDX-License-Identifier: Apache-2.0

package backupfiles_test

import (
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// backupName is a name Read takes, the name of the backup the open and delete tests ask for.
const backupName = "0.21.0-20261207T101500Z-manual.sqlite"

// openTimeLimit is how long a test waits for Open to answer before it fails.
const openTimeLimit = 10 * time.Second

// backupBody is what the backup the open and delete tests ask for holds.
var backupBody = []byte("the bytes of a SQLite backup")

// tooLongBackupName is a name Read takes whose pre-release holds 300 letters, longer than a file name may be.
var tooLongBackupName = "0.21.0-" + strings.Repeat("a", 300) + "-20261207T101500Z-manual.sqlite"

// namesThatAreNoBackup are names a request may send that name no backup a folder can hold.
var namesThatAreNoBackup = []string{
	"../site.db",
	"backups/x.sqlite",
	".dbkit-snapshot.lock",
	backupName + ".dbkit-snapshot.partial",
	backupName + "-journal",
	"0.21.0-20261207T101500Z.dump",
	strings.ToUpper(backupName),
	"",
	tooLongBackupName,
}

// entryWithABackupName is an entry carrying a name Read takes that is no regular file, and how a test makes it.
type entryWithABackupName struct {
	kind   string
	create func(t *testing.T) (folder, name string)
}

// entriesWithABackupName are the entries no open and no delete may reach through a backup name.
var entriesWithABackupName = []entryWithABackupName{
	{"a link out of the folder", createLinkOutOfTheFolder},
	{"a link to a backup inside the folder", createLinkToABackup},
	{"a folder", createFolderWithABackupName},
	{"a pipe", createPipeWithABackupName},
	{"a socket", createSocketWithABackupName},
}

// failOnError fails t at once, naming the setup step, when err is not nil.
func failOnError(t *testing.T, step string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
}

// writeFileAt writes body into a new file at path, making its folder first, and returns path.
func writeFileAt(t *testing.T, path string, body []byte) string {
	t.Helper()
	failOnError(t, "making the folder of "+path, os.MkdirAll(filepath.Dir(path), 0o700))
	failOnError(t, "writing "+path, os.WriteFile(path, body, 0o600))
	return path
}

// writeFilesTheNamesReach writes a file at each path the names that are no backup reach from folder, and returns them.
func writeFilesTheNamesReach(t *testing.T, folder string) []string {
	t.Helper()
	var paths []string
	for _, name := range namesThatAreNoBackup {
		if name != "" && name != tooLongBackupName {
			paths = append(paths, writeFileAt(t, filepath.Join(folder, name), []byte("no backup")))
		}
	}
	return paths
}

// createLinkOutOfTheFolder makes a backups folder whose backup name links to the SQLite file beside the folder.
func createLinkOutOfTheFolder(t *testing.T) (string, string) {
	t.Helper()
	parentFolder := t.TempDir()
	siteFile := writeFileAt(t, filepath.Join(parentFolder, "site.db"), []byte("the live SQLite file"))
	folder := filepath.Join(parentFolder, "backups")
	failOnError(t, "making the backups folder", os.Mkdir(folder, 0o700))
	failOnError(t, "linking a backup name to the SQLite file", os.Symlink(siteFile, filepath.Join(folder, backupName)))
	return folder, backupName
}

// createLinkToABackup makes a backups folder holding a backup and a second backup name that links to it.
func createLinkToABackup(t *testing.T) (string, string) {
	t.Helper()
	folder := t.TempDir()
	writeFileAt(t, filepath.Join(folder, backupName), backupBody)
	const linkName = "0.21.0-20261207T111500Z-manual.sqlite"
	failOnError(t, "linking a backup name to a backup", os.Symlink(backupName, filepath.Join(folder, linkName)))
	return folder, linkName
}

// createFolderWithABackupName makes a backups folder holding a folder named like a backup.
func createFolderWithABackupName(t *testing.T) (string, string) {
	t.Helper()
	folder := t.TempDir()
	failOnError(t, "making a folder named like a backup", os.Mkdir(filepath.Join(folder, backupName), 0o700))
	return folder, backupName
}

// createPipeWithABackupName makes a backups folder holding a named pipe, named like a backup, that no process writes.
func createPipeWithABackupName(t *testing.T) (string, string) {
	t.Helper()
	folder := t.TempDir()
	failOnError(t, "making a pipe named like a backup", syscall.Mkfifo(filepath.Join(folder, backupName), 0o600))
	return folder, backupName
}

// createSocketWithABackupName makes a short folder holding a listening Unix socket named like a backup.
func createSocketWithABackupName(t *testing.T) (string, string) {
	t.Helper()
	folder, err := os.MkdirTemp("", "")
	failOnError(t, "making a short folder for a socket", err)
	t.Cleanup(func() { _ = os.RemoveAll(folder) })
	listener, err := net.Listen("unix", filepath.Join(folder, backupName))
	failOnError(t, "listening on a socket named like a backup", err)
	t.Cleanup(func() { _ = listener.Close() })
	return folder, backupName
}

// openWithinTimeLimit answers what Open answers for name in folder, failing t when it has not answered in time.
func openWithinTimeLimit(t *testing.T, folder, name string) (*os.File, fs.FileInfo, error) {
	t.Helper()
	type openAnswer struct {
		file *os.File
		info fs.FileInfo
		err  error
	}
	answers := make(chan openAnswer, 1)
	go func() {
		file, info, err := backupfiles.Folder(folder).Open(name)
		answers <- openAnswer{file: file, info: info, err: err}
	}()
	select {
	case answer := <-answers:
		return answer.file, answer.info, answer.err
	case <-time.After(openTimeLimit):
		t.Fatalf("Open(%q) in %s did not answer within %v", name, folder, openTimeLimit)
		return nil, nil, nil
	}
}

// closeFile closes file when Open answered one, failing t when the close fails.
func closeFile(t *testing.T, file *os.File) {
	t.Helper()
	if file == nil {
		return
	}
	if err := file.Close(); err != nil {
		t.Errorf("closing %s: %v", file.Name(), err)
	}
}

func TestOpenAnswersTheBackupANameNamesWithItsInfo(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFileAt(t, filepath.Join(folder, backupName), backupBody)

	file, info, err := backupfiles.Folder(folder).Open(backupName)

	if err != nil || file == nil {
		t.Fatalf("Open(%q) = %v, %v, want the backup", backupName, file, err)
	}
	t.Cleanup(func() { _ = file.Close() })
	body, readErr := io.ReadAll(file)
	if readErr != nil || string(body) != string(backupBody) {
		t.Errorf("reading the opened backup = %q, %v, want %q", body, readErr, backupBody)
	}
	if info == nil || info.Name() != backupName || info.Size() != int64(len(backupBody)) || !info.Mode().IsRegular() {
		t.Errorf("Open(%q) info = %v, want the regular file of %d bytes", backupName, info, len(backupBody))
	}
	if _, writeErr := file.Write([]byte("more bytes")); writeErr == nil {
		t.Error("writing to the opened backup error = nil, want it opened read only")
	}
}

func TestOpenAnswersNotExistForANameThatIsNoBackup(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "backups")
	writeFilesTheNamesReach(t, folder)
	for _, name := range namesThatAreNoBackup {
		file, info, err := backupfiles.Folder(folder).Open(name)

		if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), strconv.Quote(name)) || file != nil ||
			info != nil {
			t.Errorf("Open(%q) = %v, %v, %v, want no file and fs.ErrNotExist naming the name", name, file, info, err)
		}
		closeFile(t, file)
	}
}

func TestOpenAnswersNotExistForAMissingBackup(t *testing.T) {
	t.Parallel()

	for _, folder := range []string{t.TempDir(), filepath.Join(t.TempDir(), "backups")} {
		file, info, err := backupfiles.Folder(folder).Open(backupName)

		if !errors.Is(err, fs.ErrNotExist) || file != nil || info != nil {
			t.Errorf("Open(%q) in %s = %v, %v, %v, want no file and fs.ErrNotExist", backupName, folder, file, info,
				err)
		}
		closeFile(t, file)
	}
}

func TestOpenAnswersNotExistForALinkAFolderAPipeOrASocketWithABackupName(t *testing.T) {
	t.Parallel()

	for _, entry := range entriesWithABackupName {
		folder, name := entry.create(t)

		file, info, err := openWithinTimeLimit(t, folder, name)

		if !errors.Is(err, fs.ErrNotExist) || file != nil || info != nil {
			t.Errorf("Open(%q) of %s = %v, %v, %v, want no file and fs.ErrNotExist", name, entry.kind, file, info, err)
		}
		closeFile(t, file)
	}
}

func TestOpenAnswersTheErrorOfAFolderThatIsAFile(t *testing.T) {
	t.Parallel()

	fileInPlaceOfFolder := writeFileAt(t, filepath.Join(t.TempDir(), "backups"), nil)

	file, info, err := backupfiles.Folder(fileInPlaceOfFolder).Open(backupName)

	if err == nil || errors.Is(err, fs.ErrNotExist) || file != nil || info != nil {
		t.Errorf("Open(%q) in a file = %v, %v, %v, want no file and the open error", backupName, file, info, err)
	}
	closeFile(t, file)
}

// nameCharacters are the only characters a name Read takes may hold.
const nameCharacters = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ.-"

func FuzzReadTakesOnlyNamesOfDigitsLettersDotsAndHyphens(f *testing.F) {
	for _, name := range slices.Concat(namesThatAreNoBackup, []string{
		backupName,
		"0.21.0-rc.1-20261110T091500Z-scheduled-9f2c4e1a7b3d5c60.sqlite",
		"unknown-20261110T091500Z-update.sqlite",
		"0.21.0-x-y-20261110T091500Z-manual.sqlite",
		"..%2Fsite.db",
		"x%0a.sqlite",
		"0.21.0-x/../y-20261110T091500Z-manual.sqlite",
		"0.21.0-x\ny-20261110T091500Z-manual.sqlite",
		"0.21.0-x y-20261110T091500Z-manual.sqlite",
	}) {
		f.Add(name)
	}
	f.Fuzz(func(t *testing.T, name string) {
		if _, isBackup := backupfiles.Read(name); !isBackup {
			return
		}
		hasOtherCharacter := strings.ContainsFunc(name, func(r rune) bool {
			return !strings.ContainsRune(nameCharacters, r)
		})
		if filepath.Base(name) != name || strings.Contains(name, "..") || hasOtherCharacter {
			t.Errorf("Read(%q) takes the name, want only a base name of ASCII digits, letters, dots and hyphens", name)
		}
	})
}

// failUnlessPathExists fails t unless an entry stands at path after action, and the entry a link leads to.
func failUnlessPathExists(t *testing.T, path, action string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Errorf("a stat of %s after %s answers %v, want the entry kept", path, action, err)
	}
}

func TestDeleteRemovesTheBackupANameNamesAndAnswersItsInfo(t *testing.T) {
	t.Parallel()

	const otherBackupName = "0.21.0-20261206T101500Z-manual.sqlite"
	folder := t.TempDir()
	writeFileAt(t, filepath.Join(folder, backupName), backupBody)
	writeFileAt(t, filepath.Join(folder, otherBackupName), backupBody)

	info, err := backupfiles.Folder(folder).Delete(backupName)

	if err != nil || info == nil || info.Name() != backupName || info.Size() != int64(len(backupBody)) {
		t.Errorf("Delete(%q) = %v, %v, want the info of the backup of %d bytes", backupName, info, err,
			len(backupBody))
	}
	backups, listErr := backupfiles.Folder(folder).List()
	if want := []string{otherBackupName}; listErr != nil || !slices.Equal(names(backups), want) {
		t.Errorf("List() after Delete(%q) = %q, %v, want %q", backupName, names(backups), listErr, want)
	}
}

func TestDeleteAnswersNotExistForANameThatIsNoBackup(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "backups")
	filesTheNamesReach := writeFilesTheNamesReach(t, folder)
	for _, name := range namesThatAreNoBackup {
		info, err := backupfiles.Folder(folder).Delete(name)

		if !errors.Is(err, fs.ErrNotExist) || info != nil {
			t.Errorf("Delete(%q) = %v, %v, want no info and fs.ErrNotExist", name, info, err)
		}
	}
	for _, path := range append(filesTheNamesReach, folder) {
		failUnlessPathExists(t, path, "the deletes of names that are no backup")
	}
}

func TestDeleteAnswersNotExistForAMissingBackup(t *testing.T) {
	t.Parallel()

	for _, folder := range []string{t.TempDir(), filepath.Join(t.TempDir(), "backups")} {
		info, err := backupfiles.Folder(folder).Delete(backupName)

		if !errors.Is(err, fs.ErrNotExist) || info != nil {
			t.Errorf("Delete(%q) in %s = %v, %v, want no info and fs.ErrNotExist", backupName, folder, info, err)
		}
	}
}

func TestDeleteLeavesALinkAFolderAPipeOrASocketWithABackupName(t *testing.T) {
	t.Parallel()

	for _, entry := range entriesWithABackupName {
		folder, name := entry.create(t)

		info, err := backupfiles.Folder(folder).Delete(name)

		if !errors.Is(err, fs.ErrNotExist) || info != nil {
			t.Errorf("Delete(%q) of %s = %v, %v, want no info and fs.ErrNotExist", name, entry.kind, info, err)
		}
		failUnlessPathExists(t, filepath.Join(folder, name), "the delete of "+entry.kind)
	}
}

func TestDeleteAnswersTheErrorOfAFolderThatIsAFile(t *testing.T) {
	t.Parallel()

	fileInPlaceOfFolder := writeFileAt(t, filepath.Join(t.TempDir(), "backups"), nil)

	info, err := backupfiles.Folder(fileInPlaceOfFolder).Delete(backupName)

	if err == nil || errors.Is(err, fs.ErrNotExist) || info != nil {
		t.Errorf("Delete(%q) in a file = %v, %v, want no info and the stat error", backupName, info, err)
	}
	failUnlessPathExists(t, fileInPlaceOfFolder, "a delete inside it")
}

func TestDeleteAnswersTheErrorOfAFolderItCannotWrite(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root deletes files from a folder it cannot write to")
	}
	folder := t.TempDir()
	writeFileAt(t, filepath.Join(folder, backupName), backupBody)
	failOnError(t, "making the folder read only", os.Chmod(folder, 0o500))
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })

	info, err := backupfiles.Folder(folder).Delete(backupName)

	var pathErr *fs.PathError
	if !errors.Is(err, fs.ErrPermission) || !errors.As(err, &pathErr) || pathErr.Op != "unlink" || info != nil {
		t.Errorf("Delete(%q) in a read only folder = %v, %v, want no info and the unlink's permission error",
			backupName, info, err)
	}
	failUnlessPathExists(t, filepath.Join(folder, backupName), "a delete in a read only folder")
}
