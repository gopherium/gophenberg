// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// fileStamp is what tells one writing of a file from the next.
type fileStamp struct {
	modifiedAt int64
	size       int64
}

// sourceFiles are the files a site is built from, by their slash path in the plugin's folder.
type sourceFiles map[string]fileStamp

// migrationFiles are the migration files of a plugin, one entry for each folder that holds a migrations folder.
type migrationFiles []pluginmigrations.Files

// sourceFilesIn returns the files in folder a site is built from.
func sourceFilesIn(folder string) sourceFiles {
	files := sourceFiles{}
	root := os.DirFS(folder)
	_ = fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if isIgnoredFolder(name) {
				return fs.SkipDir
			}
			return nil
		}
		if stamp, isFile := fileStampOf(root, name); isFile && !isIgnoredFile(name) {
			files[name] = stamp
		}
		return nil
	})
	return files
}

// fileStampOf returns the stamp of the file at the slash path name in root, or of the file a link there leads to.
func fileStampOf(root fs.FS, name string) (fileStamp, bool) {
	info, err := fs.Stat(root, name)
	if err != nil || info.IsDir() {
		return fileStamp{}, false
	}
	return fileStamp{modifiedAt: info.ModTime().UnixNano(), size: info.Size()}, true
}

// changedFile returns the first file by name that differs between f and laterFiles, empty when none does.
func (f sourceFiles) changedFile(laterFiles sourceFiles) string {
	allFiles := maps.Clone(f)
	maps.Copy(allFiles, laterFiles)
	for _, name := range slices.Sorted(maps.Keys(allFiles)) {
		if f[name] != laterFiles[name] {
			return name
		}
	}
	return ""
}

// isIgnoredFolder reports whether the folder at the slash path name holds nothing a site is built from.
func isIgnoredFolder(name string) bool {
	base := path.Base(name)
	return name != "." && strings.HasPrefix(base, ".") || slices.Contains([]string{"node_modules", "vendor", "testdata"},
		base)
}

// isIgnoredFile reports whether the file at the slash path name is no part of a site.
func isIgnoredFile(name string) bool {
	isHidden := strings.HasPrefix(path.Base(name), ".") && name != envFileName
	return isHidden || slices.ContainsFunc([]string{"~", "_test.go", ".log"}, func(suffix string) bool {
		return strings.HasSuffix(name, suffix)
	})
}

// migrationFilesOf returns the migration files among files, which are in folder, that a site on SQLite runs.
func migrationFilesOf(folder string, files sourceFiles) migrationFiles {
	textsByRoot := map[string]map[string]string{}
	for name := range files {
		if isMigrationFile(name) {
			root := path.Dir(path.Dir(path.Dir(name)))
			if textsByRoot[root] == nil {
				textsByRoot[root] = map[string]string{}
			}
			text, _ := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
			textsByRoot[root][path.Base(name)] = string(text)
		}
	}
	var filesOfRoots migrationFiles
	for _, textByName := range textsByRoot {
		filesOfRoots = append(filesOfRoots, pluginmigrations.FilesOf(textByName))
	}
	return filesOfRoots
}

// hasNewFilesSince reports whether a folder of f holds the files versionText records unchanged, and newer ones.
func (f migrationFiles) hasNewFilesSince(versionText string) bool {
	return slices.ContainsFunc(f, func(files pluginmigrations.Files) bool { return files.HasNewFilesSince(versionText) })
}

// areOlderThan reports whether versionText records a file numbered above all files in every folder of f.
func (f migrationFiles) areOlderThan(versionText string) bool {
	return len(f) > 0 && !slices.ContainsFunc(f, func(files pluginmigrations.Files) bool {
		return !files.AreOlderThan(versionText)
	})
}

// isMigrationFile reports whether a site on SQLite runs the file at the slash path name as a migration.
func isMigrationFile(name string) bool {
	engineFolder := path.Dir(name)
	return path.Ext(name) == ".sql" && path.Base(path.Dir(engineFolder)) == rules.MigrationsFolder &&
		slices.Contains([]string{rules.SharedMigrationsFolder, string(sdk.SQLite)}, path.Base(engineFolder))
}
