// SPDX-License-Identifier: Apache-2.0

package sqlite

import (
	"context"
	"database/sql"

	dbsqlite "github.com/gopherium/framework/dbkit/sqlite"
)

// fingerprintExclusions names the records that are not the site's data: cron runs, sessions, links and update checks.
var fingerprintExclusions = dbsqlite.Leave{
	Tables: []string{"core_cron_jobs", "auth_sessions", "auth_tokens"},
	Rows: []dbsqlite.LeaveRows{{
		Table: "core_settings", Column: "key", Values: []any{"update_result", "update_serials"},
	}},
}

// DataFingerprint returns the fingerprint of the site's data in db, without the records fingerprintExclusions names.
func DataFingerprint(ctx context.Context, db *sql.DB) (string, error) {
	return dbsqlite.Fingerprint(ctx, db, fingerprintExclusions)
}
