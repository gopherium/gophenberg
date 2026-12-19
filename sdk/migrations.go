// SPDX-License-Identifier: Apache-2.0

package sdk

import "io/fs"

// MigrationProvider is implemented by plugins that ship migration files under a migrations folder, which the site runs.
type MigrationProvider interface {
	Migrations() fs.FS
}
