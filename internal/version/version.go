// SPDX-License-Identifier: Apache-2.0

// Package version exposes application-wide metadata.
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string

//go:embed MINIMUM_VERSION
var rawMinimumVersion string

// stamp names who built the binary, official for the release workflow and linked for a site, set by -ldflags -X.
var stamp string

// commit is the commit the binary was built from, set by -ldflags -X.
var commit string

// Version returns the application version.
func Version() string {
	return strings.TrimSpace(raw)
}

// Minimum returns the minimum version, the oldest version allowed to run on a database this version migrated.
func Minimum() string {
	return strings.TrimSpace(rawMinimumVersion)
}

// Stamp returns official for a build of the release workflow, linked for one a site linked, and empty for a custom one.
func Stamp() string {
	return stamp
}

// Commit returns the commit the binary was built from, or an empty string when the build named none.
func Commit() string {
	return commit
}

// product names the application wherever it identifies itself.
const product = "Gophenberg"

// Generator returns how the application names itself and its feature version to a reader.
func Generator(v string) string {
	return product + " " + MajorMinor(v)
}

// MajorMinor returns the major and minor parts of a version.
func MajorMinor(v string) string {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return v
	}
	return parts[0] + "." + parts[1]
}
