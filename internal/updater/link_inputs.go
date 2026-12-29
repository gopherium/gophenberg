// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/version"
)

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

// pruneLinkInputs deletes each store and plugin no build of release was linked from, none while a record is unreadable.
func (l Layout) pruneLinkInputs(release string) {
	neededFolders, err := l.linkInputsOf(release)
	if err != nil {
		return
	}
	for _, folder := range []string{filepath.Join(l.Root, StoreFolder), filepath.Join(l.Root, PluginsFolder)} {
		entries, _ := os.ReadDir(folder)
		for _, entry := range entries {
			if path := filepath.Join(folder, entry.Name()); !neededFolders[path] {
				_ = os.RemoveAll(path)
			}
		}
	}
}

// linkInputsOf returns the folder of each store and plugin that a linked build of release was linked from.
func (l Layout) linkInputsOf(release string) (map[string]bool, error) {
	folders := map[string]bool{}
	for _, name := range l.builds() {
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
