// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/gonsole"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/cron"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// cronSecret is the cron secret of the site a scenario serves, so that no visit runs a cron job.
const cronSecret = "a cron secret that holds more than thirty-two characters"

// adminEmail is the address of the administrator who asks the site for its updates.
const adminEmail = "admin@example.com"

// updatesBody is what the site answers about its updates, read by the names the admin reads it by.
type updatesBody struct {
	Running                string                      `json:"running"`
	CanUpdate              bool                        `json:"can_update"`
	CannotUpdate           string                      `json:"cannot_update"`
	Refused                []string                    `json:"refused"`
	Job                    *updateBody                 `json:"job"`
	Backups                backupsBody                 `json:"backups"`
	SQLiteBackupCount      *sqliteBackupCountBody      `json:"sqlite_backups"`
	ScheduledBackupFailure *scheduledBackupFailureBody `json:"scheduled_backup_failure"`
	NextCheck              *time.Time                  `json:"next_check"`
	body                   string
}

// updateBody is the last update the site names: its step, the versions it went from and to, and its failure.
type updateBody struct {
	Step    string       `json:"step"`
	From    string       `json:"from"`
	To      string       `json:"to"`
	Failure *failureBody `json:"failure"`
}

// failureBody is how an update failed: when, from and to which versions, at which step, with which code and why.
type failureBody struct {
	At    time.Time `json:"at"`
	From  string    `json:"from"`
	To    string    `json:"to"`
	Step  string    `json:"step"`
	Code  string    `json:"code"`
	Error string    `json:"error"`
}

// wantedFailure is the failure a scenario expects: the version updated to, the step, the code and a part of the error.
type wantedFailure struct {
	to   string
	step string
	code string
	text string
}

// backupsBody is how many backups the site keeps, how many it may keep and when the newest was taken.
type backupsBody struct {
	Kept   int        `json:"kept"`
	Limit  int        `json:"limit"`
	Newest *time.Time `json:"newest"`
}

// initializeSiteUpdates binds to scenario the steps where an administrator asks the site for its updates.
func initializeSiteUpdates(scenarioContext *godog.ScenarioContext, scenario *operatorScenario) {
	scenarioContext.Given(`^an earlier update failed at the step "([^"]*)"$`, scenario.failEarlierUpdate)
	scenarioContext.Given(`^an earlier update from "([^"]*)" to this version failed at the step "([^"]*)"$`,
		scenario.failUpdateToThis)
	scenarioContext.Given(`^the last check ran on the build "([^"]*)" and found this version$`, scenario.checkedOnBuild)
	scenarioContext.Given(`^the operator ran "([^"]*)" and it failed$`, scenario.ranLineFailing)
	scenarioContext.Given(`^the install root keeps (\d+) database backups(?: of (plugin changes))?, `+
		`the newest taken at "([^"]*)"$`, scenario.writeBackups)
	scenarioContext.Then(`^the install root keeps (\d+) database backups of (updates|plugin changes)$`,
		scenario.keepsBackupCount)
	scenarioContext.Given(`^the settings keep (\d+) backups$`, scenario.keepBackupLimit)
	scenarioContext.Given(`^the check for a newer version ran an hour ago$`, scenario.recordCheckAnHourAgo)
	scenarioContext.Given(`^the settings turn the checks for a newer version off$`, scenario.turnChecksOff)
	scenarioContext.When(`^an administrator asks the site for its updates$`, scenario.askForUpdates)
	scenarioContext.Then(`^the update status names when the update from this version to "([^"]*)" failed, `+
		`at the step "([^"]*)", with the code "([^"]*)", and why: "([^"]*)"$`, scenario.statusNamesFailure)
	scenarioContext.Then(`^the update status names no failure$`, scenario.statusNamesNoFailure)
	scenarioContext.Then(`^the site names this version as the one that runs$`, scenario.namesRunning)
	scenarioContext.Then(`^the site says this install can update itself$`, scenario.saysItCanUpdate)
	scenarioContext.Then(`^the site says this install cannot update itself, since "([^"]*)"$`, scenario.saysItCannotUpdate)
	scenarioContext.Then(`^the site names no refused version and no update$`, scenario.namesNothingRefused)
	scenarioContext.Then(`^the site names no update on offer$`, scenario.namesNoOffer)
	scenarioContext.Then(`^the site names no failure$`, scenario.namesNoFailure)
	scenarioContext.Then(`^the site names "([^"]*)" as refused$`, scenario.namesRefused)
	scenarioContext.Then(`^the site names the update from this version to "([^"]*)" at the step "([^"]*)"$`,
		scenario.namesUpdate)
	scenarioContext.Then(`^the site names when the update from this version to "([^"]*)" failed, `+
		`at the step "([^"]*)", with the code "([^"]*)", and why: "([^"]*)"$`, scenario.namesFailure)
	scenarioContext.Then(`^the site counts (\d+) backups kept out of (\d+)(?:, the newest taken at "([^"]*)")?$`,
		scenario.countsBackups)
	scenarioContext.Then(`^the site says the next check is due now$`, scenario.nextCheckDueNow)
	scenarioContext.Then(`^the site says the next check runs in (\d+) hours$`, scenario.nextCheckIn)
	scenarioContext.Then(`^the site names no next check$`, scenario.namesNoNextCheck)
	initializeSQLiteBackupCount(scenarioContext, scenario)
	initializeScheduledBackupFailure(scenarioContext, scenario)
	initializeAdminUpdates(scenarioContext, scenario)
	initializeSQLiteBackupFiles(scenarioContext, scenario)
}

// failEarlierUpdate records that an earlier update failed an hour ago at the step given.
func (s *operatorScenario) failEarlierUpdate(step string) error {
	return editState(s.env[installRootSetting], func(state *updater.State) {
		state.Failure = &updater.JobFailure{
			At: time.Now().Add(-time.Hour).UTC(), Step: updater.Step(step), Error: "an earlier update failed",
		}
	})
}

// failUpdateToThis records that an earlier update from the build from to this version failed an hour ago at step.
func (s *operatorScenario) failUpdateToThis(from, step string) error {
	return editState(s.env[installRootSetting], func(state *updater.State) {
		state.Failure = &updater.JobFailure{
			At: time.Now().Add(-time.Hour).UTC(), From: from, To: version.Version(), Step: updater.Step(step),
			Error: "an earlier update failed",
		}
	})
}

// checkedOnBuild stores what a check by the build running found on an update site offering this version.
func (s *operatorScenario) checkedOnBuild(ctx context.Context, running string) error {
	s.offerUpdate(version.Version())
	address, addressErr := update.ParseAddress(s.site.address)
	roots, rootsErr := update.ParseRoots(s.site.trustedRoots())
	pool, poolErr := pgxpool.New(ctx, s.env["GOPHENBERG_DATABASE_URL"])
	if err := errors.Join(addressErr, rootsErr, poolErr); err != nil {
		return err
	}
	defer pool.Close()
	check := update.Config{
		Address: address, Channel: "stable", Roots: roots, Client: update.NewClient(siteStartLimit),
		Site: update.Site{Running: running}, Now: time.Now,
	}
	result, err := update.Run(ctx, check, postgres.NewSettingStore(pool))
	if err != nil {
		return err
	}
	if result.Offer == nil || result.Offer.Version != version.Version() {
		return fmt.Errorf("the check by %s found %+v, want %s on offer", running, result.Offer, version.Version())
	}
	return nil
}

// ranLineFailing runs the command line and fails unless the command failed.
func (s *operatorScenario) ranLineFailing(line string) error {
	s.runLine(line)
	return s.exitsWith(gonsole.ExitFailed)
}

// backupLabelOf returns what the name of a database backup of kind starts with, updates unless it is plugin changes.
func backupLabelOf(kind string) string {
	if kind == "plugin changes" {
		return version.Version() + "-plugins"
	}
	return version.Version()
}

// keepsBackupCount fails unless the install root keeps count database backups of kind, updates or plugin changes.
func (s *operatorScenario) keepsBackupCount(count int, kind string) error {
	pattern := filepath.Join(s.env[installRootSetting], "backups", backupLabelOf(kind)+"-[0-9]*.dump")
	backups, err := filepath.Glob(pattern)
	if err != nil || len(backups) != count {
		return fmt.Errorf("the install root keeps the backups %q of %s (%v), want %d", backups, kind, err, count)
	}
	return nil
}

// writeBackups writes count database backups of kind into the install root, the newest from newestTime, a day apart.
func (s *operatorScenario) writeBackups(count int, kind, newestTime string) error {
	newestTakenAt, err := time.Parse(time.RFC3339, newestTime)
	if err != nil {
		return err
	}
	folder := filepath.Join(s.env[installRootSetting], "backups")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	for day := range count {
		name := backupLabelOf(kind) + "-" + newestTakenAt.AddDate(0, 0, -day).Format("20060102T150405Z") + ".dump"
		if err := os.WriteFile(filepath.Join(folder, name), []byte("a dump of the site database"), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// keepBackupLimit sets how many backups the install root keeps.
func (s *operatorScenario) keepBackupLimit(limit int) {
	s.env["GOPHENBERG_UPDATE_BACKUPS_KEEP"] = strconv.Itoa(limit)
}

// turnChecksOff stops the checks for a newer version the site makes on its own.
func (s *operatorScenario) turnChecksOff() {
	s.env["GOPHENBERG_UPDATE_CHECKS"] = "false"
}

// recordCheckAnHourAgo records in the cron store of the site that the check for a newer version ran an hour ago.
func (s *operatorScenario) recordCheckAnHourAgo(ctx context.Context) error {
	pool, err := pgxpool.New(ctx, s.env["GOPHENBERG_DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	return recordRunAnHourAgo(ctx, postgres.NewCronStore(pool), updateCheckJob, 12*time.Hour, "")
}

// recordRunAnHourAgo records in store a run of the job called name an hour ago, its failure empty for a good run.
func recordRunAnHourAgo(
	ctx context.Context, store cron.Store, name string, interval time.Duration, failure string,
) error {
	ranAt := time.Now().Add(-time.Hour)
	lease, isTaken, err := store.Take(ctx, cron.Lease{
		Name: name, Token: "the run an hour ago", Taken: ranAt, Until: ranAt.Add(time.Minute),
	})
	if err != nil || !isTaken {
		return fmt.Errorf("taking the cron job %s = %v, %v, want it taken", name, isTaken, err)
	}
	return store.Settle(ctx, lease, cron.Outcome{NextRun: ranAt.Add(interval), Finished: ranAt, Failure: failure})
}

// askForUpdates serves the site, signs an administrator in and keeps what the site answers about its updates.
func (s *operatorScenario) askForUpdates() error {
	if err := s.serveAndSignIn(); err != nil {
		return err
	}
	return errors.Join(s.readUpdates(), s.stopServing())
}

// statusFailure returns the failure the document update:status -json answers names, nil for none.
func (s *operatorScenario) statusFailure() (*failureBody, error) {
	statusResult := s.answer("", "update:status", "-json")
	var status struct {
		Update struct {
			Failure *failureBody `json:"failure"`
		} `json:"update"`
	}
	if err := json.Unmarshal([]byte(statusResult.Stdout), &status); err != nil {
		return nil, fmt.Errorf("update:status -json answered %q and %q, no JSON document: %w", statusResult.Stdout,
			statusResult.Stderr, err)
	}
	return status.Update.Failure, nil
}

// matchesRecentFailure fails unless failure names the update from this version that want names, within the last minute.
func matchesRecentFailure(failure *failureBody, want wantedFailure) error {
	if failure == nil {
		return fmt.Errorf("names no failure, want one at the step %s", want.step)
	}
	wantFailureBody := failureBody{From: version.Version(), To: want.to, Step: want.step, Code: want.code}
	if !isSameUpdateStepAndCode(*failure, wantFailureBody) || !strings.Contains(failure.Error, want.text) {
		return fmt.Errorf("names the failure %+v, want the update from %s to %s at the step %s with the code %q saying %q",
			failure, wantFailureBody.From, want.to, want.step, want.code, want.text)
	}
	if age := time.Since(failure.At); age < 0 || age > siteStartLimit {
		return fmt.Errorf("names a failure at %v, want one within the last minute", failure.At)
	}
	return nil
}

// isSameUpdateStepAndCode reports whether a and b name the same versions, step and code, whatever their time and error.
func isSameUpdateStepAndCode(a, b failureBody) bool {
	a.At, a.Error, b.At, b.Error = time.Time{}, "", time.Time{}, ""
	return a == b
}

// statusNamesFailure fails unless update:status names, as one document and for people, which update failed and how.
func (s *operatorScenario) statusNamesFailure(release, step, code, text string) error {
	failure, err := s.statusFailure()
	if err != nil {
		return err
	}
	want := wantedFailure{to: release, step: step, code: code, text: text}
	if err := matchesRecentFailure(failure, want); err != nil {
		return fmt.Errorf("update:status -json %w", err)
	}
	statusOutput := s.answer("", "update:status").Stdout
	wantLine := "last failure: from " + version.Version() + " to " + release + ", at the step " + step + " on " +
		failure.At.UTC().Format(time.RFC3339) + ": "
	if !strings.Contains(statusOutput, wantLine) || !strings.Contains(statusOutput, text) {
		return fmt.Errorf("update:status printed %q, want it to carry %q and %q", statusOutput, wantLine, text)
	}
	return nil
}

// statusNamesNoFailure fails when update:status names a failure, as one document or for people.
func (s *operatorScenario) statusNamesNoFailure() error {
	failure, err := s.statusFailure()
	if err != nil {
		return err
	}
	if printed := s.answer("", "update:status").Stdout; failure != nil || strings.Contains(printed, "last failure") {
		return fmt.Errorf("update:status names the failure %+v and prints %q, want none", failure, printed)
	}
	return nil
}

// namesRunning fails unless the site names this version as the one that runs.
func (s *operatorScenario) namesRunning() error {
	if s.updates.Running != version.Version() {
		return fmt.Errorf("the site answered %s, want %s running", s.updates.body, version.Version())
	}
	return nil
}

// saysItCanUpdate fails unless the site says this install updates itself and names no reason it cannot.
func (s *operatorScenario) saysItCanUpdate() error {
	if !s.updates.CanUpdate || strings.Contains(s.updates.body, `"cannot_update"`) {
		return fmt.Errorf("the site answered %s, want it to update itself with no cannot_update", s.updates.body)
	}
	return nil
}

// saysItCannotUpdate fails unless the site says this install cannot update itself, naming reason.
func (s *operatorScenario) saysItCannotUpdate(reason string) error {
	if s.updates.CanUpdate || s.updates.CannotUpdate != reason {
		return fmt.Errorf("the site answered %s, want it unable to update itself, since %s", s.updates.body, reason)
	}
	return nil
}

// namesNothingRefused fails unless the site names an empty list of refused versions and no update.
func (s *operatorScenario) namesNothingRefused() error {
	listed := s.updates.Refused != nil && len(s.updates.Refused) == 0
	if !listed || !strings.Contains(s.updates.body, `"job":null`) {
		return fmt.Errorf("the site answered %s, want refused [] and job null", s.updates.body)
	}
	return nil
}

// namesNoOffer fails unless the site names no update on offer.
func (s *operatorScenario) namesNoOffer() error {
	if !strings.Contains(s.updates.body, `"offer":null`) {
		return fmt.Errorf("the site answered %s, want offer null", s.updates.body)
	}
	return nil
}

// namesNoFailure fails unless the site names no failure of an update.
func (s *operatorScenario) namesNoFailure() error {
	if s.updates.Job != nil && s.updates.Job.Failure != nil {
		return fmt.Errorf("the site answered %s, want no failure", s.updates.body)
	}
	return nil
}

// namesRefused fails unless the site names release among the refused versions.
func (s *operatorScenario) namesRefused(release string) error {
	if !slices.Contains(s.updates.Refused, release) {
		return fmt.Errorf("the site answered %s, want %s refused", s.updates.body, release)
	}
	return nil
}

// namesUpdate fails unless the site names the update from this version to release at step.
func (s *operatorScenario) namesUpdate(release, step string) error {
	want := updateBody{Step: step, From: version.Version(), To: release}
	return s.pollUpdatesUntil(func() error {
		if s.updates.Job == nil || *s.updates.Job != want {
			return fmt.Errorf("the site answered %s, want the job %+v", s.updates.body, want)
		}
		return nil
	})
}

// namesFailure fails unless the site names the update to release that failed last, at step with code and saying text.
func (s *operatorScenario) namesFailure(release, step, code, text string) error {
	return s.pollUpdatesUntil(func() error {
		if s.updates.Job == nil {
			return fmt.Errorf("the site answered %s, want a job that failed", s.updates.body)
		}
		want := wantedFailure{to: release, step: step, code: code, text: text}
		if err := matchesRecentFailure(s.updates.Job.Failure, want); err != nil {
			return fmt.Errorf("the site %w", err)
		}
		return nil
	})
}

// countsBackups fails unless the site counts kept backups out of limit, the newest taken at newest, none for "".
func (s *operatorScenario) countsBackups(kept, limit int, newest string) error {
	backups := s.updates.Backups
	if backups.Kept != kept || backups.Limit != limit || newestText(backups.Newest) != newest {
		return fmt.Errorf("the site answered %s, want %d backups kept out of %d, the newest at %q", s.updates.body,
			kept, limit, newest)
	}
	return nil
}

// newestText returns at written as RFC 3339 in UTC, empty for none.
func newestText(at *time.Time) string {
	if at == nil {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// nextCheckIn fails unless the site says the next check runs the hours given from now, within a minute.
func (s *operatorScenario) nextCheckIn(hours int) error {
	return s.nextCheckAt(time.Now().Add(time.Duration(hours) * time.Hour))
}

// nextCheckDueNow fails unless the site says the next check runs now, within a minute.
func (s *operatorScenario) nextCheckDueNow() error {
	return s.nextCheckAt(time.Now())
}

// nextCheckAt fails unless the site names a next check within a minute of want.
func (s *operatorScenario) nextCheckAt(want time.Time) error {
	next := s.updates.NextCheck
	if next == nil || next.Sub(want).Abs() > siteStartLimit {
		return fmt.Errorf("the site answered %s, want the next check near %v", s.updates.body, want)
	}
	return nil
}

// namesNoNextCheck fails unless the site names no next check.
func (s *operatorScenario) namesNoNextCheck() error {
	if !strings.Contains(s.updates.body, `"next_check":null`) {
		return fmt.Errorf("the site answered %s, want next_check null", s.updates.body)
	}
	return nil
}
