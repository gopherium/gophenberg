// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"

	"github.com/gopherium/gophenberg/internal/sqlite"
)

// scheduledBackupFailureFeature is the feature the failed scheduled backup of the updates overview answers to.
const scheduledBackupFailureFeature = "../../test/features/features/scheduled-backup-failure.feature"

// scheduledBackupFailureBody is the failed scheduled backup the site names: when its run ended and the error it gave.
type scheduledBackupFailureBody struct {
	FailedAt time.Time `json:"failed_at"`
	Error    string    `json:"error"`
}

// initializeScheduledBackupFailure binds to scenario the steps where the site names a failed scheduled backup.
func initializeScheduledBackupFailure(scenarioContext *godog.ScenarioContext, scenario *operatorScenario) {
	scenarioContext.Given(`^the scheduled backup failed an hour ago, saying "([^"]*)"$`,
		scenario.recordScheduledBackupFailure)
	scenarioContext.Given(`^the site stopped$`, scenario.stopServing)
	scenarioContext.Then(`^the site names a scheduled backup that failed in the last minute, saying "([^"]*)"$`,
		scenario.namesScheduledBackupFailure)
	scenarioContext.Then(`^the site names no failed scheduled backup$`, scenario.namesNoScheduledBackupFailure)
}

// recordScheduledBackupFailure records in the site's file that its scheduled backup failed an hour ago with failure.
func (s *operatorScenario) recordScheduledBackupFailure(ctx context.Context, failure string) error {
	db, err := openDefaultSQLite(s.env["GOPHENBERG_DATABASE_URL"])
	if err != nil {
		return err
	}
	err = recordRunAnHourAgo(ctx, sqlite.NewCronStore(db), sqliteBackupJob, 24*time.Hour, failure)
	return errors.Join(err, db.Close())
}

// namesScheduledBackupFailure fails unless the site names a scheduled backup that failed in the last minute with text.
func (s *operatorScenario) namesScheduledBackupFailure(text string) error {
	failure := s.updates.ScheduledBackupFailure
	if failure == nil || !strings.Contains(failure.Error, text) {
		return fmt.Errorf("the site answered %s, want a failed scheduled backup saying %q", s.updates.body, text)
	}
	if age := time.Since(failure.FailedAt); age < 0 || age > siteStartLimit {
		return fmt.Errorf("the site names a scheduled backup that failed at %v, want one within the last minute",
			failure.FailedAt)
	}
	return nil
}

// namesNoScheduledBackupFailure fails unless the site answers null as its failed scheduled backup.
func (s *operatorScenario) namesNoScheduledBackupFailure() error {
	if !strings.Contains(s.updates.body, `"scheduled_backup_failure":null`) {
		return fmt.Errorf("the site answered %s, want scheduled_backup_failure null", s.updates.body)
	}
	return nil
}

func TestScheduledBackupFailure(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runOperatorFeature(t, scheduledBackupFailureFeature, engine)
		})
	}
}
