// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// oldSuffix ends the name of the folder of a build that a new folder replaced.
const oldSuffix = ".old"

// partialBuild returns the folder a job writes the site build called name into before it takes that name.
func (l Layout) partialBuild(name string) string {
	return l.Build("." + name + partialSuffix)
}

// oldBuild returns where a job moves the old folder of the build called name while a new one takes its place.
func (l Layout) oldBuild(name string) string {
	return l.Build("." + name + oldSuffix)
}

// deleteBuild deletes the program of the build called name, then the rest of its folder, or only the link at that name.
func (l Layout) deleteBuild(name string) error {
	info, err := os.Lstat(l.Build(name))
	if err == nil && info.IsDir() {
		err = os.Remove(l.Binary(name))
	}
	if errors.Is(err, fs.ErrPermission) {
		return err
	}
	return os.RemoveAll(l.Build(name))
}

// finishBuild saves the partial folder of the build called name to disk, then puts it in the place of its old folder.
func (l Layout) finishBuild(name string) error {
	err := syncTree(l.partialBuild(name))
	if err == nil {
		err = l.replaceBuild(name)
	}
	if err == nil {
		err = syncFolder(filepath.Dir(l.Build(name)))
	}
	if err != nil {
		return fmt.Errorf("updater: save the build of Gophenberg %s to disk: %w", name, err)
	}
	_ = os.RemoveAll(l.oldBuild(name))
	return nil
}

// replaceBuild moves away an old folder of the build called name, then gives that name to its partial folder.
func (l Layout) replaceBuild(name string) error {
	err := os.RemoveAll(l.oldBuild(name))
	if err == nil {
		err = os.Rename(l.Build(name), l.oldBuild(name))
	}
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		err = os.Rename(l.partialBuild(name), l.Build(name))
	}
	return err
}

// restoreOldBuild gives the old folder of the build called name that name back, or deletes it when the name is taken.
func (l Layout) restoreOldBuild(name string) {
	if err := os.Rename(l.oldBuild(name), l.Build(name)); errors.Is(err, fs.ErrExist) {
		_ = os.RemoveAll(l.oldBuild(name))
	}
}

// syncTree flushes every file and folder of the folder at root to disk.
func syncTree(root string) error {
	return filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		return errors.Join(err, syncAndClose(os.Open(path)))
	})
}
