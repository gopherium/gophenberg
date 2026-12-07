// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
)

// sqliteBackupCountFeature is the feature the SQLite backup count of the updates overview answers to.
const sqliteBackupCountFeature = "../../test/features/features/sqlite-backup-count.feature"

// sqliteBackupCountBody is the SQLite backups the site counts: update and scheduled ones against a limit, manual apart.
type sqliteBackupCountBody struct {
	UpdateAndScheduledCount   int        `json:"update_and_scheduled_count"`
	Limit                     int        `json:"limit"`
	NewestUpdateOrScheduledAt *time.Time `json:"newest_update_or_scheduled_at"`
	ManualCount               int        `json:"manual_count"`
	NewestManualAt            *time.Time `json:"newest_manual_at"`
}

// initializeSQLiteBackupCount binds to scenario the steps where the site counts its SQLite backups.
func initializeSQLiteBackupCount(scenarioContext *godog.ScenarioContext, scenario *operatorScenario) {
	scenarioContext.Then(`^the site counts (\d+) update and scheduled SQLite backups kept out of (\d+), `+
		`the newest taken at "([^"]*)"$`, scenario.countsSQLiteBackups)
	scenarioContext.Then(`^the site counts (\d+) SQLite backups database:backup took, the newest taken at "([^"]*)"$`,
		scenario.countsManualSQLiteBackups)
	scenarioContext.Then(`^the site names no SQLite backup count$`, scenario.namesNoSQLiteBackupCount)
}

// countsSQLiteBackups fails unless the site counts the update and scheduled SQLite backups as the scenario wants them.
func (s *operatorScenario) countsSQLiteBackups(wantCount, wantLimit int, wantNewestAt string) error {
	count := s.updates.SQLiteBackupCount
	if count == nil || count.UpdateAndScheduledCount != wantCount || count.Limit != wantLimit ||
		newestText(count.NewestUpdateOrScheduledAt) != wantNewestAt {
		return fmt.Errorf("the site answered %s, want %d update and scheduled SQLite backups kept out of %d, the "+
			"newest at %q", s.updates.body, wantCount, wantLimit, wantNewestAt)
	}
	return nil
}

// countsManualSQLiteBackups fails unless the site counts the manual SQLite backups as the scenario wants them.
func (s *operatorScenario) countsManualSQLiteBackups(wantCount int, wantNewestAt string) error {
	count := s.updates.SQLiteBackupCount
	if count == nil || count.ManualCount != wantCount || newestText(count.NewestManualAt) != wantNewestAt {
		return fmt.Errorf("the site answered %s, want %d SQLite backups database:backup took, the newest at %q",
			s.updates.body, wantCount, wantNewestAt)
	}
	return nil
}

// namesNoSQLiteBackupCount fails unless the site answers null as its SQLite backup count.
func (s *operatorScenario) namesNoSQLiteBackupCount() error {
	if !strings.Contains(s.updates.body, `"sqlite_backups":null`) {
		return fmt.Errorf("the site answered %s, want sqlite_backups null", s.updates.body)
	}
	return nil
}

func TestSQLiteBackupCount(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runOperatorFeature(t, sqliteBackupCountFeature, engine)
		})
	}
}
