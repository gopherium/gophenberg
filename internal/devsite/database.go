// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	// databaseName is the site's database file.
	databaseName = "site.db"
	// databaseCopyName is the copy of the database from before a new migration file ran.
	databaseCopyName = "site-copy.db"
	// nextDatabaseName is the file that becomes the site's database once it is written whole.
	nextDatabaseName = "site-next.db"
	// replacedDatabaseLayout is the time layout of the name a replaced database is kept under.
	replacedDatabaseLayout = "site-replaced-20060102-150405.000.db"
	// databaseFilesPattern matches every database file of a site.
	databaseFilesPattern = "site*"
	// walSuffix ends the name of the log that holds what is not in a database file yet.
	walSuffix = "-wal"
	// shmSuffix ends the name of the index of that log.
	shmSuffix = "-shm"
)

// database is the database of a site in folder, with the versions of the migration files that it and its copy record.
type database struct {
	folder string
	// recordedVersion returns the version of the plugin's migration files that the database records.
	recordedVersion func(ctx context.Context) (string, error)
	// version is the recorded version before the last start.
	version string
	// copyVersion is the version the copy records.
	copyVersion string
	// hasCopy says that a start of this run made the copy.
	hasCopy bool
	// isCopyOutdated says that the plugin's files all ran since the copy was made.
	isCopyOutdated bool
}

// renaming is a file that gets another name in its folder.
type renaming struct{ from, to string }

// copyBeforeNewFiles copies the database before a start that runs new ones of files, unless the last copy is needed.
func (d *database) copyBeforeNewFiles(ctx context.Context, files migrationFiles) error {
	version, err := d.recordedVersion(ctx)
	if err != nil {
		return fmt.Errorf("reading the database of the site: %w", err)
	}
	d.version = version
	isCopyStillNeeded := d.hasCopy && d.copyVersion != version && !d.isCopyOutdated
	if isCopyStillNeeded || !files.hasNewFilesSince(version) {
		return nil
	}
	d.hasCopy = false
	if err := copyDatabase(d.folder, databaseName, databaseCopyName); err != nil {
		return err
	}
	d.hasCopy, d.copyVersion, d.isCopyOutdated = true, version, false
	return nil
}

// hasCopyFor reports whether the copy is from before the last files ran and all files newer than it can run on it.
func (d *database) hasCopyFor(files migrationFiles) bool {
	return d.hasCopy && d.copyVersion != d.version && files.hasNewFilesSince(d.copyVersion)
}

// restoreCopy puts the copy in place of the database and returns the name the replaced one is kept under.
func (d *database) restoreCopy() (string, error) {
	if err := copyDatabase(d.folder, databaseCopyName, nextDatabaseName); err != nil {
		return "", err
	}
	replacedName := time.Now().Format(replacedDatabaseLayout)
	if err := replaceDatabase(d.folder, replacedName); err != nil {
		return "", err
	}
	d.version, d.isCopyOutdated = d.copyVersion, false
	return replacedName, nil
}

// replaceDatabase renames the site's database in folder to replacedName and puts the next one there, or does neither.
func replaceDatabase(folder, replacedName string) error {
	var renamings []renaming
	for _, names := range []renaming{{databaseName, replacedName}, {nextDatabaseName, databaseName}} {
		for _, suffix := range []string{"", walSuffix, shmSuffix} {
			renamings = append(renamings, renaming{from: names.from + suffix, to: names.to + suffix})
		}
	}
	if err := renameAll(folder, renamings); err != nil {
		return fmt.Errorf("replacing the database of the site: %w", err)
	}
	return nil
}

// renameAll does renamings in folder one after the other, or none of them when one fails.
func renameAll(folder string, renamings []renaming) error {
	for index, file := range renamings {
		err := renameIfThere(folder, file.from, file.to)
		if err == nil {
			continue
		}
		for _, renamedFile := range slices.Backward(renamings[:index]) {
			err = errors.Join(err, renameIfThere(folder, renamedFile.to, renamedFile.from))
		}
		return err
	}
	return nil
}

// renameIfThere renames the file called from in folder to the name to, if it is there.
func renameIfThere(folder, from, to string) error {
	err := os.Rename(filepath.Join(folder, from), filepath.Join(folder, to))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// copyDatabase copies the database called from in folder to the name to, together with its log.
func copyDatabase(folder, from, to string) error {
	target := filepath.Join(folder, to)
	err := copyFile(filepath.Join(folder, from), target)
	logErr := copyFile(filepath.Join(folder, from+walSuffix), target+walSuffix)
	if errors.Is(logErr, fs.ErrNotExist) {
		logErr = os.RemoveAll(target + walSuffix)
	}
	if err := errors.Join(err, logErr); err != nil {
		return fmt.Errorf("copying the database of the site: %w", err)
	}
	return nil
}

// copyFile writes what the file from holds into the file to, which only the author can read.
func copyFile(from, to string) error {
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, content, 0o600)
}
