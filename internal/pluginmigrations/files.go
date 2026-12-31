// SPDX-License-Identifier: Apache-2.0

package pluginmigrations

import (
	"cmp"
	"slices"
)

// Files are the migration files of a plugin that one engine runs.
type Files struct {
	filesInOrder []migrationFile
}

// FilesOf returns the migration files whose texts textByName holds, leaving out each name that starts with no number.
func FilesOf(textByName map[string]string) Files {
	var files Files
	for name, text := range textByName {
		if number, err := fileNumberOf(name); err == nil {
			files.filesInOrder = append(files.filesInOrder, migrationFile{number: number, text: text})
		}
	}
	slices.SortFunc(files.filesInOrder, func(a, b migrationFile) int { return cmp.Compare(a.number, b.number) })
	return files
}

// AreOlderThan reports whether versionText records a file numbered above all files of f.
func (f Files) AreOlderThan(versionText string) bool {
	recordedVersion, isReadable := recordedVersionOf(versionText)
	return isReadable && recordedVersion.highestNumber > versionOf(f.filesInOrder).highestNumber
}

// HasNewFilesSince reports whether f holds the files that versionText records unchanged, and one numbered above them.
func (f Files) HasNewFilesSince(versionText string) bool {
	recordedVersion, isReadable := recordedVersionOf(versionText)
	if !isReadable {
		return len(f.filesInOrder) > 0
	}
	return versionOf(f.filesInOrder).highestNumber > recordedVersion.highestNumber &&
		versionUpTo(f.filesInOrder, recordedVersion.highestNumber) == recordedVersion
}
