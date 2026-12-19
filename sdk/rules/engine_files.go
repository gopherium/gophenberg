// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// engineFiles is one engine's migration files at one root, each read from its path in the plugin's files.
type engineFiles struct {
	files       fs.FS
	pathByName  map[string]string
	rootEntries []fs.DirEntry
}

// rootFolder is the root of one engine's migration files, open for listing its entries a page at a time.
type rootFolder struct {
	entries []fs.DirEntry
	offset  int
}

// rootFolderInfo describes the root folder of one engine's migration files.
type rootFolderInfo struct{}

// EngineMigrations returns the migration files engine runs, its own folder's and the shared ones, at one root.
func EngineMigrations(files fs.FS, engine sdk.Engine) (fs.FS, error) {
	if files == nil {
		return nil, errNoMigrationFiles
	}
	engineView := engineFiles{files: files, pathByName: map[string]string{}}
	for _, folder := range []string{SharedMigrationsFolder, string(engine)} {
		folderPath := path.Join(MigrationsFolder, folder)
		entries, err := fs.ReadDir(files, folderPath)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("reading the folder %s: %w", folderPath, err)
		}
		for _, entry := range slices.DeleteFunc(entries, fs.DirEntry.IsDir) {
			entryPath := path.Join(folderPath, entry.Name())
			if earlierPath, isTaken := engineView.pathByName[entry.Name()]; isTaken {
				return nil, fmt.Errorf("%s and %s have the same name", earlierPath, entryPath)
			}
			engineView.pathByName[entry.Name()] = entryPath
			engineView.rootEntries = append(engineView.rootEntries, entry)
		}
	}
	slices.SortFunc(engineView.rootEntries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return engineView, nil
}

// Open opens the root folder or the file name at the root.
func (e engineFiles) Open(name string) (fs.File, error) {
	if name == "." {
		return &rootFolder{entries: e.rootEntries}, nil
	}
	filePath, isAtRoot := e.pathByName[name]
	if !isAtRoot {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return e.files.Open(filePath)
}

// ReadDir returns the files at the root, its only folder, sorted by name.
func (e engineFiles) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	return slices.Clone(e.rootEntries), nil
}

// Stat returns the information of the root folder.
func (*rootFolder) Stat() (fs.FileInfo, error) {
	return rootFolderInfo{}, nil
}

// Read rejects reading the root folder as a file.
func (*rootFolder) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: ".", Err: fs.ErrInvalid}
}

// Close closes nothing, since the root folder holds no open file.
func (*rootFolder) Close() error {
	return nil
}

// ReadDir returns the next count entries of the root folder, or every entry not yet listed when count is not positive.
func (r *rootFolder) ReadDir(count int) ([]fs.DirEntry, error) {
	rest := r.entries[r.offset:]
	if count > 0 && len(rest) == 0 {
		return nil, io.EOF
	}
	page := rest
	if count > 0 {
		page = rest[:min(count, len(rest))]
	}
	r.offset += len(page)
	return slices.Clone(page), nil
}

// Name returns the name of the root folder.
func (rootFolderInfo) Name() string {
	return "."
}

// Size returns zero, the size of a folder.
func (rootFolderInfo) Size() int64 {
	return 0
}

// Mode returns a folder that anyone may read and list.
func (rootFolderInfo) Mode() fs.FileMode {
	return fs.ModeDir | 0o555
}

// ModTime returns the zero time, as the files embedded in a program have.
func (rootFolderInfo) ModTime() time.Time {
	return time.Time{}
}

// IsDir reports that the root is a folder.
func (rootFolderInfo) IsDir() bool {
	return true
}

// Sys returns nil, since the root folder has no system data.
func (rootFolderInfo) Sys() any {
	return nil
}
