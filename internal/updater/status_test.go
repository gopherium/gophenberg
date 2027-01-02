// SPDX-License-Identifier: Apache-2.0

package updater_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/updater"
)

// keepFile writes body at the path inside the install root of layout, failing t when it cannot.
func keepFile(t *testing.T, layout updater.Layout, path, body string) {
	t.Helper()
	full := filepath.Join(layout.Root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("making the folder of %s: %v", path, err)
	}
	if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// listsNothing is the status of an install with no install root, its lists empty rather than none, so JSON shows [].
var listsNothing = updater.Status{Update: updater.State{Refused: []string{}}, Backups: []string{}}

func TestReadStatusOfAnInstallWithNoRootListsNothing(t *testing.T) {
	t.Parallel()

	status, err := updater.ReadStatus(settingsOf(t, map[string]string{}))

	if err != nil || !reflect.DeepEqual(status, listsNothing) {
		t.Errorf("ReadStatus() with no install root = %#v, %v, want %#v", status, err, listsNothing)
	}
}

func TestStateWithEmptyListsKeepsTheVersionsItRefuses(t *testing.T) {
	t.Parallel()

	for _, refused := range [][]string{nil, {}, {"0.19.5"}} {
		state := updater.State{Step: updater.StepSwitched, Refused: refused}

		got := state.WithEmptyLists()

		want := updater.State{Step: updater.StepSwitched, Refused: append([]string{}, refused...)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("WithEmptyLists() of %#v = %#v, want %#v", state, got, want)
		}
	}
}

func TestReadStatusNamesTheBuildsTheLastUpdateAndTheBackupsTheNewestFirst(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	keepFile(t, f.layout, "backups/0.19.0-20261001T120000Z.dump", "an older dump")
	keepFile(t, f.layout, longJumpBackup, "a dump")
	keepFile(t, f.layout, "backups/0.20.0-20261021T120000Z.dump.partial", "half a dump")
	keepFile(t, f.layout, "backups/notes.txt", "a person's notes")

	status, err := updater.ReadStatus(settingsOf(t, f.env))

	want := updater.Status{
		Root: f.layout.Root, Data: f.layout.Root, Current: offered, Previous: running, Update: switchedTo,
		Backups: []string{longJumpBackup, "backups/0.19.0-20261001T120000Z.dump"},
	}
	if err != nil || !reflect.DeepEqual(status, want) {
		t.Errorf("ReadStatus() = %+v, %v, want %+v", status, err, want)
	}
}

func TestReadStatusListsTheSQLiteBackupsBesideTheDumpsTheNewestFirst(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	keepFile(t, f.layout, "backups/0.19.0-20261001T120000Z.dump", "an older dump")
	keepFile(t, f.layout, "backups/0.19.0-20261005T120000Z-update.sqlite", "an update backup")
	keepFile(t, f.layout, longJumpBackup, "a dump")
	keepFile(t, f.layout, "backups/0.20.0-20261021T120000Z-scheduled-0123456789abcdef.sqlite", "a scheduled backup")
	keepFile(t, f.layout, "backups/0.20.0-20261022T120000Z-manual.sqlite", "a manual backup")
	keepFile(t, f.layout, "backups/0.20.0-20261023T120000Z-scheduled.sqlite.dbkit-snapshot.partial", "half a backup")
	keepFile(t, f.layout, "backups/.dbkit-snapshot.lock", "")

	status, err := updater.ReadStatus(settingsOf(t, f.env))

	want := []string{
		"backups/0.20.0-20261022T120000Z-manual.sqlite",
		"backups/0.20.0-20261021T120000Z-scheduled-0123456789abcdef.sqlite",
		longJumpBackup,
		"backups/0.19.0-20261005T120000Z-update.sqlite",
		"backups/0.19.0-20261001T120000Z.dump",
	}
	if err != nil || !reflect.DeepEqual(status.Backups, want) {
		t.Errorf("ReadStatus() lists the backups %q, %v, want %q", status.Backups, err, want)
	}
}

func TestReadStatusListsTwoBackupsOfOneSecondTheLaterNameFirst(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	keepFile(t, f.layout, "backups/0.19.0-20261022T120000Z.dump", "a dump")
	keepFile(t, f.layout, "backups/0.20.0-20261022T120000Z-update.sqlite", "an update backup")

	status, err := updater.ReadStatus(settingsOf(t, f.env))

	want := []string{"backups/0.20.0-20261022T120000Z-update.sqlite", "backups/0.19.0-20261022T120000Z.dump"}
	if err != nil || !reflect.DeepEqual(status.Backups, want) {
		t.Errorf("ReadStatus() lists the backups %q, %v, want the later name first %q", status.Backups, err, want)
	}
}

func TestReadStatusOfAnInstallRootWithNoLinksNamesNoBuild(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	status, err := updater.ReadStatus(settingsOf(t, map[string]string{"GOPHENBERG_INSTALL_ROOT": root}))

	want := listsNothing
	want.Root, want.Data = root, root
	if err != nil || !reflect.DeepEqual(status, want) {
		t.Errorf("ReadStatus() of an empty install root = %#v, %v, want only its root named", status, err)
	}
}

func TestReadStatusShowsTheRestoreStepsOfAnUpdateThatStaysDown(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, longJumped(updater.StepFailed))

	status, err := updater.ReadStatus(settingsOf(t, f.env))

	want := "restore the backup taken before the update, " + filepath.Join(f.layout.Root, longJumpBackup) +
		", into an empty database, point current at versions/0.20.0 and start Gophenberg again, as " +
		"https://docs.gophenberg.org/self-hosting/updates-and-backups/#restoring-on-a-server-install shows, or fix " +
		"what failed and " +
		"start Gophenberg 0.21.0 again"
	if err != nil || status.Restore != want {
		t.Errorf("ReadStatus() = %+v, %v, want the restore steps %q", status, err, want)
	}
}

func TestReadStatusShowsNoRestoreStepsWhileAnUpdateThatRaisedTheMinimumVersionWaits(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, longJumped(updater.StepSwitched))

	status, err := updater.ReadStatus(settingsOf(t, f.env))

	if err != nil || status.Restore != "" {
		t.Errorf("ReadStatus() = %+v, %v, want no restore steps before the new build fails", status, err)
	}
}

func TestReadStatusRefusesAStateFileItCannotRead(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	if err := os.WriteFile(f.layout.StateFile(), []byte("step: switched"), 0o644); err != nil {
		t.Fatalf("writing the state file: %v", err)
	}

	_, err := updater.ReadStatus(settingsOf(t, f.env))

	wantRefused(t, err, "updater: read the update state "+f.layout.StateFile())
}

func TestReadOverviewOfAnInstallWithNoRootNamesNoUpdateAndNoBackup(t *testing.T) {
	t.Parallel()

	overview, err := updater.ReadOverview(settingsOf(t, map[string]string{}), running)

	want := updater.Overview{Refused: []string{}, Backups: updater.BackupCount{Limit: 3}}
	if err != nil || !reflect.DeepEqual(overview, want) {
		t.Errorf("ReadOverview() with no install root = %#v, %v, want %#v", overview, err, want)
	}
}

func TestReadOverviewNamesTheRefusedVersionsTheLastUpdateItsFailureAndTheBackups(t *testing.T) {
	t.Parallel()

	failure := &updater.JobFailure{
		At: time.Date(2026, 10, 22, 9, 12, 0, 0, time.UTC), Step: updater.StepDownload, Error: "updater: refused",
	}
	rolledBackState := switchedTo
	rolledBackState.Step, rolledBackState.Failure = updater.StepRolledBack, failure
	f := newGuardFixture(t, rolledBackState)
	f.env["GOPHENBERG_UPDATE_BACKUPS_KEEP"] = "5"
	keepFile(t, f.layout, "backups/0.19.0-20261001T120000Z.dump", "an older dump")
	keepFile(t, f.layout, longJumpBackup, "a dump")

	overview, err := updater.ReadOverview(settingsOf(t, f.env), running)

	newestTakenAt := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
	want := updater.Overview{
		Refused: []string{"0.19.5"},
		Job:     &updater.LastUpdate{Step: updater.StepRolledBack, From: running, To: offered, Failure: failure},
		Backups: updater.BackupCount{Kept: 2, Limit: 5, Newest: &newestTakenAt},
	}
	if err != nil || !reflect.DeepEqual(overview, want) {
		t.Errorf("ReadOverview() = %+v, %v, want %+v", overview, err, want)
	}
}

func TestReadOverviewCountsTheDumpsAlone(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	keepFile(t, f.layout, "backups/0.19.0-20261001T120000Z.dump", "an older dump")
	keepFile(t, f.layout, "backups/0.19.0-20261005T120000Z-update.sqlite", "an update backup")
	keepFile(t, f.layout, "backups/0.20.0-20261022T120000Z-manual.sqlite", "a manual backup")

	overview, err := updater.ReadOverview(settingsOf(t, f.env), offered)

	dumpTakenAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	want := updater.BackupCount{Kept: 1, Limit: 3, Newest: &dumpTakenAt}
	if err != nil || !reflect.DeepEqual(overview.Backups, want) {
		t.Errorf("ReadOverview() counts the backups %+v, %v, want the dump alone %+v", overview.Backups, err, want)
	}
}

func TestReadOverviewLeavesOutTheBackupsOfPluginChanges(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	keepFile(t, f.layout, "backups/0.20.0-20261001T120000Z.dump", "a dump before an update")
	keepFile(t, f.layout, "backups/0.21.0-plugins-20261005T120000Z.dump", "a dump before a plugin change")

	overview, err := updater.ReadOverview(settingsOf(t, f.env), offered)

	updateDumpTakenAt := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	want := updater.BackupCount{Kept: 1, Limit: 3, Newest: &updateDumpTakenAt}
	if err != nil || !reflect.DeepEqual(overview.Backups, want) {
		t.Errorf("ReadOverview() counts the backups %+v, %v, want the dump of the update alone %+v", overview.Backups, err,
			want)
	}
}

func TestReadOverviewListsTheVersionThatRunsAsRefusedOnlyWhileTheUpdateToItStaysFailed(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		state updater.State
		want  []string
	}{
		"a state that lists it as refused beside another version": {
			state: updater.State{Refused: []string{"0.19.5", running}}, want: []string{"0.19.5"},
		},
		"an update to another version that stays failed": {
			state: updater.State{
				Step: updater.StepFailed, From: linkedBuild, To: offered, LongJump: true, Refused: []string{running, offered},
			},
			want: []string{offered},
		},
		"a switch back to its official build that was taken back": {
			state: updater.State{
				Step: updater.StepRolledBack, From: linkedBuild, To: running, Refused: []string{running},
			},
			want: []string{},
		},
		"an update to it that stays failed": {
			state: updater.State{
				Step: updater.StepFailed, From: "0.19.0", To: running, LongJump: true, Refused: []string{"0.19.5", running},
			},
			want: []string{"0.19.5", running},
		},
	} {
		f := newGuardFixture(t, tc.state)

		overview, err := updater.ReadOverview(settingsOf(t, f.env), running)

		if err != nil || !reflect.DeepEqual(overview.Refused, tc.want) {
			t.Errorf("ReadOverview() on %s after %s lists %#v as refused, %v, want %#v", running, name, overview.Refused,
				err, tc.want)
		}
	}
}

func TestReadOverviewLeavesOutASwitchBetweenTwoBuildsOfOneVersion(t *testing.T) {
	t.Parallel()

	switchFailure := &updater.JobFailure{From: running, To: linkedBuild, Step: updater.StepStage, Error: "the link failed"}
	updateFailure := &updater.JobFailure{From: running, To: offered, Step: updater.StepStage, Error: "the disk is full"}
	for name, tc := range map[string]struct {
		state updater.State
		want  *updater.LastUpdate
	}{
		"a switch to a linked build": {
			state: updater.State{Step: updater.StepSwitched, From: running, To: linkedBuild},
		},
		"a switch back to the official build": {
			state: updater.State{Step: updater.StepCommitted, From: linkedBuild, To: running},
		},
		"a switch between linked builds": {
			state: updater.State{Step: updater.StepRolledBack, From: linkedBuild, To: otherLinkedBuild},
		},
		"a switch that failed before any update": {state: updater.State{Failure: switchFailure}},
		"a switch that failed after an update": {
			state: updater.State{Step: updater.StepCommitted, From: "0.19.0", To: running, Failure: switchFailure},
			want:  &updater.LastUpdate{Step: updater.StepCommitted, From: "0.19.0", To: running},
		},
		"an update that failed after a switch": {
			state: updater.State{Step: updater.StepCommitted, From: running, To: linkedBuild, Failure: updateFailure},
			want:  &updater.LastUpdate{Failure: updateFailure},
		},
		"an update of a linked build": {
			state: updater.State{Step: updater.StepSwitched, From: linkedBuild, To: offered},
			want:  &updater.LastUpdate{Step: updater.StepSwitched, From: linkedBuild, To: offered},
		},
	} {
		f := newGuardFixture(t, tc.state)

		overview, err := updater.ReadOverview(settingsOf(t, f.env), running)

		if err != nil || !reflect.DeepEqual(overview.Job, tc.want) {
			t.Errorf("ReadOverview() after %s names the last update %+v, %v, want %+v", name, overview.Job, err, tc.want)
		}
	}
}

func TestReadOverviewNamesAFailureBeforeTheFirstUpdate(t *testing.T) {
	t.Parallel()

	failure := &updater.JobFailure{At: time.Now().UTC(), Step: updater.StepStage, Error: "updater: refused the build"}
	f := newGuardFixture(t, updater.State{Failure: failure})

	overview, err := updater.ReadOverview(settingsOf(t, f.env), running)

	if err != nil || !reflect.DeepEqual(overview.Job, &updater.LastUpdate{Failure: failure}) {
		t.Errorf("ReadOverview() = %+v, %v, want the failure alone as the last update", overview, err)
	}
}

func TestReadOverviewRefusesAStateFileItCannotRead(t *testing.T) {
	t.Parallel()

	f := newGuardFixture(t, switchedTo)
	if err := os.WriteFile(f.layout.StateFile(), []byte("step: switched"), 0o644); err != nil {
		t.Fatalf("writing the state file: %v", err)
	}

	_, err := updater.ReadOverview(settingsOf(t, f.env), running)

	wantRefused(t, err, "updater: read the update state "+f.layout.StateFile())
}

func TestCannotUpdateNamesWhatThePlanRefusesFirst(t *testing.T) {
	t.Parallel()

	root := map[string]string{"GOPHENBERG_INSTALL_ROOT": t.TempDir()}
	for _, tc := range []struct {
		env   map[string]string
		stamp string
		want  updater.Reason
	}{
		{root, "official", ""},
		{root, "", updater.CustomBuild},
		{map[string]string{}, "official", updater.NoInstallRoot},
		{map[string]string{}, "", updater.CustomBuild},
	} {
		if got := updater.CannotUpdate(settingsOf(t, tc.env), tc.stamp); got != tc.want {
			t.Errorf("CannotUpdate() of %v under the stamp %q = %q, want %q", tc.env, tc.stamp, got, tc.want)
		}
	}
}
