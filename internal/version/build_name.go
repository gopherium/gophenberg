// SPDX-License-Identifier: Apache-2.0

package version

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// checksumLength is how many hexadecimal digits of the checksum of its link inputs a linked build is named with.
const checksumLength = 12

// linkedBuildPattern matches the name of a linked build: its version, the word plugins and twelve hexadecimal digits.
var linkedBuildPattern = regexp.MustCompile(`^(.+)-plugins-[0-9a-f]{12}$`)

// buildName is the name of a build plugins were linked into, set by -ldflags -X.
var buildName string

// BuildName returns the name of the build that runs: the one its link set, or its version.
func BuildName() string {
	return cmp.Or(buildName, Version())
}

// LinkedBuildName returns the name of the build of release whose link inputs have the checksum linkInputsChecksum.
func LinkedBuildName(release string, linkInputsChecksum [sha256.Size]byte) string {
	return release + "-plugins-" + hex.EncodeToString(linkInputsChecksum[:])[:checksumLength]
}

// IsLinkedBuildName reports whether name is the name of a build plugins were linked into.
func IsLinkedBuildName(name string) bool {
	return CoreVersionOf(name) != name
}

// CoreVersionOf returns the version of Gophenberg the build called name is of, name itself for any but a linked build.
func CoreVersionOf(name string) string {
	match := linkedBuildPattern.FindStringSubmatch(name)
	if match == nil || !Valid(match[1]) {
		return name
	}
	return match[1]
}
