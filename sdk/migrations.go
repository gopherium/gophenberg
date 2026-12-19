// SPDX-License-Identifier: Apache-2.0

package sdk

import "io/fs"

// MigrationProvider is implemented by plugins that ship migration files under a migrations folder, which the site runs.
type MigrationProvider interface {
	// Migrations returns the plugin's migration files, the same files on every call while the site runs.
	Migrations() fs.FS
}
