// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"time"

	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// SQLiteBackupCount is the update and scheduled backups a SQLite folder keeps against a limit, and its manual ones.
type SQLiteBackupCount struct {
	UpdateAndScheduledCount   int        `json:"update_and_scheduled_count"`
	Limit                     int        `json:"limit"`
	NewestUpdateOrScheduledAt *time.Time `json:"newest_update_or_scheduled_at"`
	ManualCount               int        `json:"manual_count"`
	NewestManualAt            *time.Time `json:"newest_manual_at"`
}

// SQLiteBackupCountOf returns the count of the SQLite backups in folder against limit, the manual ones apart.
func SQLiteBackupCountOf(folder string, limit int) SQLiteBackupCount {
	count := SQLiteBackupCount{Limit: limit}
	backups, _ := backupfiles.Folder(folder).List()
	for _, backup := range backups {
		if backup.Kind.IsPrunable() {
			count.UpdateAndScheduledCount++
			if count.NewestUpdateOrScheduledAt == nil {
				count.NewestUpdateOrScheduledAt = &backup.At
			}
			continue
		}
		count.ManualCount++
		if count.NewestManualAt == nil {
			count.NewestManualAt = &backup.At
		}
	}
	return count
}
