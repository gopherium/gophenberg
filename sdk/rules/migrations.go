// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gopherium/gophenberg/sdk"
)

// MigrationsFolder is the folder at the root of a plugin's migration files that holds its engine and shared folders.
const MigrationsFolder = "migrations"

// SharedMigrationsFolder is the folder of migration files that every engine the plugin lists runs.
const SharedMigrationsFolder = "shared"

// maxIDBytesWithTables is the most bytes the id of a plugin with tables takes, so its version table fits 63 bytes.
const maxIDBytesWithTables = 38

// fileNamePattern matches the name of a migration file the site runs and captures the number it starts with.
var fileNamePattern = regexp.MustCompile(`^([0-9]+)_[a-z0-9_-]+\.sql$`)

// siteEngines lists the engines a site runs on, by the names a manifest lists them under.
var siteEngines = []string{string(sdk.Postgres), string(sdk.SQLite)}

// migrationFolders lists the folders the migrations folder may hold.
var migrationFolders = []string{SharedMigrationsFolder, string(sdk.Postgres), string(sdk.SQLite)}

// errNoMigrationFiles rejects a plugin whose Migrations method returns nil.
var errNoMigrationFiles = errors.New("returns nil from Migrations instead of its migration files")

// migrator is the method set of a plugin's own Migrate method, which CheckMigrations rejects.
type migrator interface {
	Migrate(ctx context.Context) error
}

// migrationFile is one numbered migration file: its path in the plugin's files and the number its name starts with.
type migrationFile struct {
	path   string
	number int64
}

// TablePrefix returns the start of every table and index name of the plugin id, such as plugin_events__.
func TablePrefix(id string) string {
	return "plugin_" + strings.ReplaceAll(id, "-", "_") + "__"
}

// MigrationVersionTable returns the table that records which migration files of the plugin id ran.
func MigrationVersionTable(id string) string {
	return TablePrefix(id) + "goose_db_version"
}

// CheckMigrations rejects a Migrate method, an id, an engines list or migration files the site cannot run.
func CheckMigrations(plugin sdk.Plugin, engines []string) error {
	migrateMethodRejection := checkNoMigrateMethod(plugin)
	provider, isProvider := plugin.(sdk.MigrationProvider)
	if !isProvider {
		return migrateMethodRejection
	}
	return errors.Join(migrateMethodRejection, checkMigrationID(plugin.ID()), checkEngines(engines),
		checkMigrationFiles(provider.Migrations(), engines))
}

// checkNoMigrateMethod rejects a plugin with a Migrate method of its own.
func checkNoMigrateMethod(plugin sdk.Plugin) error {
	if _, hasMigrateMethod := plugin.(migrator); hasMigrateMethod {
		return errors.New("has a Migrate method, ship migration files instead")
	}
	return nil
}

// checkMigrationID rejects the id of a plugin with migration files when its table names would not stay apart or fit.
func checkMigrationID(id string) error {
	var rejections []error
	if strings.Contains(id, "--") || strings.HasSuffix(id, "-") {
		rejections = append(rejections, fmt.Errorf("the id %s must not hold two hyphens in a row or end with one "+
			"when the plugin has migration files", id))
	}
	if len(id) > maxIDBytesWithTables {
		rejections = append(rejections, fmt.Errorf("the id %s takes %d bytes, but the id of a plugin with migration "+
			"files may take at most %d", id, len(id), maxIDBytesWithTables))
	}
	return errors.Join(rejections...)
}

// checkEngines rejects an engines list that is empty or names an engine no site runs on.
func checkEngines(engines []string) error {
	if len(engines) == 0 {
		return errors.New("lists no engines, but a plugin with migration files must list each engine it runs on")
	}
	var rejections []error
	for _, engine := range engines {
		if !slices.Contains(siteEngines, engine) {
			rejections = append(rejections, fmt.Errorf("lists the engine %s, but a site runs only on postgres or sqlite",
				engine))
		}
	}
	return errors.Join(rejections...)
}

// checkMigrationFiles rejects the folders and files under the migrations folder that the site cannot run.
func checkMigrationFiles(files fs.FS, engines []string) error {
	if files == nil {
		return errNoMigrationFiles
	}
	entries, err := fs.ReadDir(files, MigrationsFolder)
	if err != nil {
		return fmt.Errorf("reading the folder %s: %w", MigrationsFolder, err)
	}
	entriesByFolder, err := migrationFolderEntries(files, entries)
	if err != nil {
		return err
	}
	rejections := folderErrors(entries, engines)
	filesByFolder := make(map[string][]migrationFile, len(migrationFolders))
	for _, folder := range migrationFolders {
		folderFiles, fileRejections := filesInFolder(files, folder, entriesByFolder[folder])
		filesByFolder[folder] = folderFiles
		rejections = append(rejections, fileRejections...)
	}
	rejections = append(rejections, duplicateNumberErrors(filesByFolder)...)
	return errors.Join(append(rejections, engineWithNoFileErrors(filesByFolder, engines)...)...)
}

// isMigrationFolder reports whether entry is one of the folders the migrations folder may hold.
func isMigrationFolder(entry fs.DirEntry) bool {
	return entry.IsDir() && slices.Contains(migrationFolders, entry.Name())
}

// migrationFolderEntries returns the entries of each folder among entries that the migrations folder may hold.
func migrationFolderEntries(files fs.FS, entries []fs.DirEntry) (map[string][]fs.DirEntry, error) {
	entriesByFolder := make(map[string][]fs.DirEntry, len(migrationFolders))
	for _, entry := range entries {
		if !isMigrationFolder(entry) {
			continue
		}
		folderPath := path.Join(MigrationsFolder, entry.Name())
		folderListing, err := fs.ReadDir(files, folderPath)
		if err != nil {
			return nil, fmt.Errorf("reading the folder %s: %w", folderPath, err)
		}
		entriesByFolder[entry.Name()] = folderListing
	}
	return entriesByFolder, nil
}

// folderErrors returns an error for each unknown entry of the migrations folder and each unlisted engine's folder.
func folderErrors(entries []fs.DirEntry, engines []string) []error {
	var rejections []error
	for _, entry := range entries {
		entryPath := path.Join(MigrationsFolder, entry.Name())
		switch {
		case !isMigrationFolder(entry):
			rejections = append(rejections, fmt.Errorf("%s is not one of the folders shared, postgres and sqlite",
				entryPath))
		case entry.Name() != SharedMigrationsFolder && !slices.Contains(engines, entry.Name()):
			rejections = append(rejections, fmt.Errorf("%s holds files for an engine the plugin does not list",
				entryPath))
		}
	}
	return rejections
}

// filesInFolder returns the numbered files among the entries of folder and an error for each entry the site cannot run.
func filesInFolder(files fs.FS, folder string, entries []fs.DirEntry) ([]migrationFile, []error) {
	var folderFiles []migrationFile
	var rejections []error
	for _, entry := range entries {
		entryPath := path.Join(MigrationsFolder, folder, entry.Name())
		if entry.IsDir() {
			rejections = append(rejections, fmt.Errorf("%s is a folder, but shared, postgres and sqlite hold only files",
				entryPath))
			continue
		}
		number, isMigrationFileName := fileNumber(entry.Name())
		if !isMigrationFileName {
			rejections = append(rejections, fmt.Errorf("%s must be named as a number above zero, an underscore, "+
				"lowercase letters, digits, underscores or hyphens, then .sql", entryPath))
			continue
		}
		folderFiles = append(folderFiles, migrationFile{path: entryPath, number: number})
		if err := checkFileAnnotations(files, entryPath); err != nil {
			rejections = append(rejections, err)
		}
	}
	return folderFiles, rejections
}

// fileNumber returns the number a migration file name starts with, and whether the name is one the site runs.
func fileNumber(name string) (int64, bool) {
	match := fileNamePattern.FindStringSubmatch(name)
	if match == nil {
		return 0, false
	}
	number, err := strconv.ParseInt(match[1], 10, 64)
	return number, err == nil && number > 0
}

// checkFileAnnotations rejects the file at filePath when it cannot be read or holds NO TRANSACTION or ENVSUB ON.
func checkFileAnnotations(files fs.FS, filePath string) error {
	text, err := fs.ReadFile(files, filePath)
	if err != nil {
		return fmt.Errorf("reading %s: %w", filePath, err)
	}
	var rejections []error
	if hasAnnotation(string(text), "NO TRANSACTION") {
		rejections = append(rejections, fmt.Errorf("%s is marked NO TRANSACTION, but each migration file runs in "+
			"one transaction", filePath))
	}
	if hasAnnotation(string(text), "ENVSUB ON") {
		rejections = append(rejections, fmt.Errorf("%s is marked ENVSUB ON, but a migration file runs as it is "+
			"written, with nothing taken from the site's environment", filePath))
	}
	return errors.Join(rejections...)
}

// hasAnnotation reports whether text holds a line goose reads as annotation, such as NO TRANSACTION.
func hasAnnotation(text, annotation string) bool {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "--") || !strings.Contains(line, "+goose") {
			continue
		}
		lineAnnotation := strings.Replace(strings.ReplaceAll(line, "--", ""), "+goose", "", 1)
		if strings.EqualFold(strings.TrimSpace(lineAnnotation), annotation) {
			return true
		}
	}
	return false
}

// duplicateNumberErrors returns an error for each file whose number an earlier file in one engine's list holds.
func duplicateNumberErrors(filesByFolder map[string][]migrationFile) []error {
	sharedPathByNumber := map[int64]string{}
	rejections := addNumbers(sharedPathByNumber, filesByFolder[SharedMigrationsFolder])
	for _, engine := range siteEngines {
		rejections = append(rejections, addNumbers(maps.Clone(sharedPathByNumber), filesByFolder[engine])...)
	}
	return rejections
}

// addNumbers adds the path of each file to pathByNumber under its number and returns an error for each number taken.
func addNumbers(pathByNumber map[int64]string, files []migrationFile) []error {
	var rejections []error
	for _, file := range files {
		if earlierPath, isTaken := pathByNumber[file.number]; isTaken {
			rejections = append(rejections, fmt.Errorf("%s and %s share the number %d, but each file one engine runs "+
				"needs a number of its own", earlierPath, file.path, file.number))
			continue
		}
		pathByNumber[file.number] = file.path
	}
	return rejections
}

// engineWithNoFileErrors returns an error for each listed engine that gets no file from its folder or the shared one.
func engineWithNoFileErrors(filesByFolder map[string][]migrationFile, engines []string) []error {
	var rejections []error
	sharedFileCount := len(filesByFolder[SharedMigrationsFolder])
	for _, engine := range siteEngines {
		if slices.Contains(engines, engine) && sharedFileCount+len(filesByFolder[engine]) == 0 {
			rejections = append(rejections, fmt.Errorf("lists the engine %s, but neither %s nor %s holds a migration "+
				"file for it", engine, path.Join(MigrationsFolder, engine),
				path.Join(MigrationsFolder, SharedMigrationsFolder)))
		}
	}
	return rejections
}
