// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gopherium/gophenberg/internal/sqlite/backupfiles"
)

// Reason names why an install cannot update itself from the admin.
type Reason string

const (
	// NoInstallRoot is an install with no install root, like the Docker image, which only a person updates.
	NoInstallRoot Reason = "no_install_root"
	// CustomBuild is a binary the release workflow did not build, which an official archive would replace.
	CustomBuild Reason = "custom_build"
	// LinkedBuild is a binary the site linked with its plugins, which an official archive would replace.
	LinkedBuild Reason = "linked_build"
	// SQLiteSite is a site that keeps its data in a SQLite file, which only a person updates.
	SQLiteSite Reason = "sqlite_site"
)

// Overview is what the admin shows of an install root: the builds it rejects, its last update and its dumps of updates.
type Overview struct {
	Refused []string    `json:"refused"`
	Job     *LastUpdate `json:"job"`
	Backups BackupCount `json:"backups"`
}

// LastUpdate is the update the state file names: its step, the builds it went from and to, and the last failure.
type LastUpdate struct {
	Step    Step        `json:"step"`
	From    string      `json:"from"`
	To      string      `json:"to"`
	Failure *JobFailure `json:"failure"`
}

// BackupCount is how many dumps of updates the install root keeps, how many it may keep, and the time of the newest.
type BackupCount struct {
	Kept   int        `json:"kept"`
	Limit  int        `json:"limit"`
	Newest *time.Time `json:"newest"`
}

// ReadOverview returns what the admin of runningVersion shows of the install root the settings name.
func ReadOverview(settings Settings, runningVersion string) (Overview, error) {
	status, err := ReadStatus(settings)
	if err != nil {
		return Overview{}, err
	}
	return Overview{
		Refused: status.refusedBuilds(runningVersion), Job: status.lastUpdate(),
		Backups: settings.Layout().backupCount(settings.BackupsKept),
	}, nil
}

// CannotUpdate returns why the install the settings name cannot update itself under stamp, empty when it can.
func CannotUpdate(settings Settings, stamp string) Reason {
	r := &run{job: Job{Settings: settings, Stamp: stamp}, layout: settings.Layout()}
	for _, check := range []func() error{r.checkOfficialBuild, r.checkInstallRoot} {
		if err := check(); err != nil {
			return ReasonOf(err)
		}
	}
	return ""
}

// refusedBuilds returns the builds listed as refused, without runningVersion unless the update to it stays failed.
func (s Status) refusedBuilds(runningVersion string) []string {
	if s.Update.Step == StepFailed && s.Update.To == runningVersion {
		return s.Update.Refused
	}
	return refusedBuildsWithout(s.Update.Refused, runningVersion)
}

// lastUpdate returns the update to another version the status names and the last failure of one, nil with neither.
func (s Status) lastUpdate() *LastUpdate {
	var lastUpdate LastUpdate
	if !isSwitchWithinVersion(s.Update.From, s.Update.To) {
		lastUpdate = LastUpdate{Step: s.Update.Step, From: s.Update.From, To: s.Update.To}
	}
	if failure := s.Update.Failure; failure != nil && !isSwitchWithinVersion(failure.From, failure.To) {
		lastUpdate.Failure = failure
	}
	if lastUpdate == (LastUpdate{}) {
		return nil
	}
	return &lastUpdate
}

// backupCount returns how many dumps of updates the backups folder keeps, limit and when the newest was taken.
func (l Layout) backupCount(limit int) BackupCount {
	count := BackupCount{Limit: limit}
	if l.Root == "" {
		return count
	}
	dumps := slices.DeleteFunc(datedBackups(l.Backups()), datedBackup.isForPluginSwitch)
	count.Kept = len(dumps)
	if len(dumps) > 0 {
		count.Newest = &dumps[0].at
	}
	return count
}

// Status is what update:status shows of an install root: the builds its links name, the last update and the backups.
type Status struct {
	Root     string   `json:"root"`
	Data     string   `json:"data"`
	Current  string   `json:"current"`
	Previous string   `json:"previous"`
	Update   State    `json:"update"`
	Restore  string   `json:"restore"`
	Backups  []string `json:"backups"`
}

// ReadStatus returns the status of the install root the settings name, an empty one for an install with no root.
func ReadStatus(settings Settings) (Status, error) {
	if settings.Root == "" {
		return Status{Update: State{}.WithEmptyLists(), Backups: []string{}}, nil
	}
	layout := settings.Layout()
	state, err := layout.ReadState()
	if err != nil {
		return Status{}, err
	}
	status := Status{Root: layout.Root, Data: layout.Kept(), Update: state.WithEmptyLists(), Backups: layout.backups()}
	status.Current, _ = layout.Named(Current)
	status.Previous, _ = layout.Named(Previous)
	if state.Step == StepFailed {
		status.Restore = layout.restoreText(state)
	}
	return status, nil
}

// backups returns each backup the backups folder keeps, relative to the folder that keeps it, the newest first.
func (l Layout) backups() []string {
	listed := listedBackups(l.Backups())
	names := make([]string, 0, len(listed))
	for _, backup := range listed {
		names = append(names, filepath.Join(backupsFolder, backup.name))
	}
	return names
}

// listedBackups returns each dump and each SQLite backup folder holds with the time it was taken at, the newest first.
func listedBackups(folder string) []datedBackup {
	backups := datedBackups(folder)
	sqliteBackups, _ := backupfiles.Folder(folder).List()
	for _, backup := range sqliteBackups {
		backups = append(backups, datedBackup{name: backup.Name(), at: backup.At})
	}
	slices.SortFunc(backups, func(a, b datedBackup) int {
		return cmp.Or(b.at.Compare(a.at), strings.Compare(b.name, a.name))
	})
	return backups
}
