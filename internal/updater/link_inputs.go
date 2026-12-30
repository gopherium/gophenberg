// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/version"
)

// archiveSuffix ends the name of the archive of a store or plugin while it downloads.
const archiveSuffix = ".tar.gz"

// linkInputPattern matches the names of a store or plugin folder and of the files of its download.
var linkInputPattern = regexp.MustCompile(`^([^.].*-[0-9a-f]{12}|\..+-[0-9a-f]{12}(\.partial|\.tar\.gz))$`)

// Store returns the folder of the unpacked store of release whose list of files has checksum.
func (l Layout) Store(release, checksum string) string {
	return filepath.Join(l.Root, StoreFolder, linkInputName(release, checksum))
}

// Plugin returns the folder of the unpacked plugin.
func (l Layout) Plugin(plugin link.LinkedPlugin) string {
	return filepath.Join(l.Root, PluginsFolder, linkInputName(plugin.ID+"-"+plugin.Version, plugin.Checksum))
}

// linkInputName returns the folder name of a store or plugin: its name, then the first twelve digits of checksum.
func linkInputName(name, checksum string) string {
	return fmt.Sprintf("%s-%.12s", name, checksum)
}

// LinkInputDownload returns the archive and the unfinished folder a download of the store or plugin in folder writes.
func LinkInputDownload(folder string) (archiveFile, partialFolder string) {
	parentFolder, name := filepath.Split(folder)
	return filepath.Join(parentFolder, "."+name+archiveSuffix), filepath.Join(parentFolder, "."+name+partialSuffix)
}

// IsLinkInput reports whether name is one a store, a plugin or its download has in the store or plugins folder.
func IsLinkInput(name string) bool {
	return linkInputPattern.MatchString(name)
}

// pruneLinkInputs deletes each store and plugin no build of release was linked from, none when it cannot tell.
func (l Layout) pruneLinkInputs(release string) {
	neededFolders, err := l.linkInputsOf(release)
	if err != nil {
		return
	}
	for _, folder := range []string{filepath.Join(l.Root, StoreFolder), filepath.Join(l.Root, PluginsFolder)} {
		entries, _ := os.ReadDir(folder)
		for _, entry := range entries {
			if path := filepath.Join(folder, entry.Name()); IsLinkInput(entry.Name()) && !neededFolders[path] {
				_ = os.RemoveAll(path)
			}
		}
	}
}

// linkInputsOf returns the folder of each store and plugin that a linked build of release was linked from.
func (l Layout) linkInputsOf(release string) (map[string]bool, error) {
	names, err := l.builds()
	if err != nil {
		return nil, err
	}
	folders := map[string]bool{}
	for _, name := range names {
		if !version.IsLinkedBuildName(name) || version.CoreVersionOf(name) != release {
			continue
		}
		record, err := link.ReadRecord(l.Binary(name))
		if err != nil {
			return nil, err
		}
		folders[l.Store(record.Version, record.StoreChecksum)] = true
		for _, plugin := range record.Plugins {
			folders[l.Plugin(plugin)] = true
		}
	}
	return folders, nil
}
