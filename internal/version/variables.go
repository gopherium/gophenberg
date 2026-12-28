// SPDX-License-Identifier: Apache-2.0

package version

// variablePrefix is the import path of this package as the linker writes it before the name of a variable.
const variablePrefix = "github.com/gopherium/gophenberg/internal/version."

// The names -ldflags -X sets the variables of a build under, in the order a release sets them.
const (
	// StampVariable is the variable Stamp returns.
	StampVariable = variablePrefix + "stamp"
	// CommitVariable is the variable Commit returns.
	CommitVariable = variablePrefix + "commit"
	// BuildNameVariable is the variable that holds the name plugins were linked under.
	BuildNameVariable = variablePrefix + "buildName"
)
