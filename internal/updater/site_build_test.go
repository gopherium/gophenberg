// SPDX-License-Identifier: Apache-2.0

package updater_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/updater"
)

const (
	// linkedBuild is the build of 0.20.0 linked with plugins that a test switches to or runs.
	linkedBuild = running + "-plugins-3fa9c1d2e4b7"
	// otherLinkedBuild is a build of 0.20.0 linked with other plugins.
	otherLinkedBuild = running + "-plugins-b81d04c65e2f"
	// silentProgram is a stand-in gophenberg that never answers.
	silentProgram = "#!/bin/sh\nexec sleep 30\n"
)

// linkedProgram returns a stand-in gophenberg that says it is the linked build of 0.20.0 called name.
func linkedProgram(name string) string {
	return aboutScriptWithBuildName(running, name, "linked")
}

// programWriter writes program into each folder it is handed, or fails with err when set, counting the folders.
type programWriter struct {
	program    string
	err        error
	writeCount int
}

// write writes the program into dir, or returns the error of the writer.
func (w *programWriter) write(_ context.Context, dir string) error {
	w.writeCount++
	if w.err != nil {
		return w.err
	}
	return writeScript(filepath.Join(dir, "gophenberg"), w.program)
}

// linkedBuildJob returns the job of the fixture that switches to linkedBuild, which writer writes.
func (f *jobFixture) linkedBuildJob(writer *programWriter) updater.Job {
	f.t.Helper()
	job := f.job()
	job.SiteBuild = &updater.SiteBuild{Name: linkedBuild, WriteProgram: writer.write}
	return job
}

// officialBuildJob returns the job of the fixture that switches to the official build of 0.20.0 its root holds.
func (f *jobFixture) officialBuildJob() updater.Job {
	f.t.Helper()
	job := f.job()
	job.SiteBuild = &updater.SiteBuild{Name: running}
	return job
}

// runLinkedBuild makes the fixture run the linked build called name beside the official build of its version.
func (f *jobFixture) runLinkedBuild(name string) {
	f.t.Helper()
	f.placeProgram(running, aboutScript(running, "official", 0))
	f.placeProgram(name, linkedProgram(name))
	f.point(updater.Current, name)
	f.stamp, f.runningBuild = "linked", name
}

// pluginBackupName returns the name of the backup a job of the fixture takes before a switch within 0.20.0.
func (f *jobFixture) pluginBackupName() string {
	return filepath.Join("backups", running+"-plugins-"+f.now.Format("20060102T150405Z")+".dump")
}

// wantStillRunning fails t unless f runs its build with nothing half written and the state given, its failure aside.
func (f *jobFixture) wantStillRunning(state updater.State) {
	f.t.Helper()
	wantLink(f.t, filepath.Join(f.layout.Root, "current"), filepath.Join("versions", f.runningBuild))
	f.wantNothingHalfWritten()
	stateAfter := readState(f.t, f.layout)
	stateAfter.Failure = nil
	if !reflect.DeepEqual(stateAfter, state) {
		f.t.Errorf("the state after a failed job is %+v, want the state before it %+v", stateAfter, state)
	}
}

// wantNothingHalfWritten fails t when the install root of f holds a build folder or a backup a job did not finish.
func (f *jobFixture) wantNothingHalfWritten() {
	f.t.Helper()
	for _, pattern := range []string{"versions/.*", "backups/*.partial"} {
		if unfinishedPaths, _ := filepath.Glob(filepath.Join(f.layout.Root, pattern)); len(unfinishedPaths) > 0 {
			f.t.Errorf("the install root holds %v, want nothing half written", unfinishedPaths)
		}
	}
}

func TestApplySwitchesToASiteBuildAndKeepsTheBuildBeforeIt(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.site.onServe(func(path string) {
		t.Errorf("the job asked the update site for %s, want it never asked", path)
	})
	writeState(t, f.layout, updater.State{
		Step: updater.StepCommitted, From: "0.19.0", To: running, Attempts: 2, DatabaseReached: true, LongJump: true,
	})

	state := applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

	want := updater.State{Step: updater.StepSwitched, From: running, To: linkedBuild, Backup: f.pluginBackupName()}
	if !reflect.DeepEqual(state, want) {
		t.Errorf("Apply() = %+v, want %+v", state, want)
	}
	if storedState := readState(t, f.layout); !reflect.DeepEqual(storedState, want) {
		t.Errorf("the state file holds %+v, want %+v", storedState, want)
	}
	wantLink(t, filepath.Join(f.layout.Root, "current"), filepath.Join("versions", linkedBuild))
	wantLink(t, filepath.Join(f.layout.Root, "previous"), filepath.Join("versions", running))
	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
	wantFile(t, f.layout.Binary(running), "#!/bin/sh\n")
	wantFile(t, filepath.Join(f.layout.Root, f.pluginBackupName()), dumpBody)
	wantMissing(t, filepath.Join(f.layout.Root, "downloads"))
	f.wantNothingHalfWritten()
}

func TestApplyWritesASiteBuildIntoAPartialFolderAfterItWroteTheStep(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	job := f.job()
	var stateWhileWriting updater.State
	var writtenFolder string
	job.SiteBuild = &updater.SiteBuild{Name: linkedBuild, WriteProgram: func(_ context.Context, dir string) error {
		stateWhileWriting, writtenFolder = readState(t, f.layout), dir
		return writeScript(filepath.Join(dir, "gophenberg"), linkedProgram(linkedBuild))
	}}

	applied(t, job)

	if want := (updater.State{Step: updater.StepStage, From: running, To: linkedBuild}); !reflect.DeepEqual(
		stateWhileWriting, want) {
		t.Errorf("the state while the program was written = %+v, want %+v", stateWhileWriting, want)
	}
	if want := filepath.Join(f.layout.Root, "versions", "."+linkedBuild+".partial"); writtenFolder != want {
		t.Errorf("the program was written into %s, want %s", writtenFolder, want)
	}
}

func TestApplyWritesASiteBuildIntoAnEmptyFolderWhateverAnEarlierJobLeftInIt(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	keepFile(t, f.layout, filepath.Join("versions", "."+linkedBuild+".partial", "leftover"), "of an earlier job")

	applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

	if names := folderNames(t, f.layout.Build(linkedBuild)); !slices.Equal(names, []string{"gophenberg"}) {
		t.Errorf("the build folder holds %v, want the program the job wrote alone", names)
	}
}

func TestApplyWritesASiteBuildAgainOnlyWhenItsFolderFailsItsCheck(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		program   string
		isWritten bool
	}{
		"a build that passes its check": {program: linkedProgram(linkedBuild)},
		"a build of other plugins":      {program: linkedProgram(otherLinkedBuild), isWritten: true},
		"a build that cannot run":       {program: "#!/bin/sh\nexit 3\n", isWritten: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.placeProgram(linkedBuild, tc.program)
			keepFile(t, f.layout, filepath.Join("versions", linkedBuild, "record.json"), "of the build before")
			writer := &programWriter{program: linkedProgram(linkedBuild)}

			applied(t, f.linkedBuildJob(writer))

			wantLink(t, filepath.Join(f.layout.Root, "current"), filepath.Join("versions", linkedBuild))
			wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
			f.wantNothingHalfWritten()
			record := filepath.Join(f.layout.Build(linkedBuild), "record.json")
			if !tc.isWritten {
				wantFile(t, record, "of the build before")
			} else {
				wantMissing(t, record)
			}
			if isWritten := writer.writeCount > 0; isWritten != tc.isWritten {
				t.Errorf("the program was written %d times, want it written %t", writer.writeCount, tc.isWritten)
			}
		})
	}
}

func TestApplyStopsTheCheckOfABuildFolderThatDoesNotAnswerInTime(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.runLinkedBuild(linkedBuild)
	f.placeProgram(running, silentProgram)
	f.env["GOPHENBERG_UPDATE_VERIFY_TIMEOUT"] = "100ms"

	_, err := f.officialBuildJob().Apply(t.Context())

	want := "its about -json did not answer within 100ms, the time GOPHENBERG_UPDATE_VERIFY_TIMEOUT allows"
	wantRefused(t, err, want)
	f.wantStillRunning(updater.State{})
	f.wantFailureOn(running, updater.StepStage, want)
}

// siteBuildRejection is a job to a site build the plan rejects: the change that makes it and what its error holds.
type siteBuildRejection struct {
	change     func(*jobFixture, *updater.Job)
	text       string
	absentText string
	sentinel   error
	reason     updater.Reason
}

// siteBuildRejections are the jobs to a site build the plan rejects before the install root changes, by name.
var siteBuildRejections = map[string]siteBuildRejection{
	"a custom build": {
		change: func(_ *jobFixture, job *updater.Job) { job.Stamp = "" },
		text: "updater: this is a custom build of Gophenberg 0.20.0, which " + linkedBuild + " would replace without the " +
			"plugins built into it, so change the plugins where you build it",
		reason: updater.CustomBuild,
	},
	"a build with a stamp of its own": {
		change: func(_ *jobFixture, job *updater.Job) { job.Stamp = "nightly" },
		text:   "updater: this is a nightly build of Gophenberg 0.20.0, which " + linkedBuild + " would replace",
		reason: updater.CustomBuild,
	},
	"no install root": {
		change: func(f *jobFixture, job *updater.Job) {
			f.env["GOPHENBERG_INSTALL_ROOT"] = ""
			job.Settings = settingsOf(f.t, f.env)
		},
		text:       "updater: GOPHENBERG_INSTALL_ROOT is empty, so this install cannot switch builds on its own",
		absentText: "update by hand", reason: updater.NoInstallRoot,
	},
	"an install root with no current link": {
		change: func(f *jobFixture, _ *updater.Job) {
			if err := os.Remove(filepath.Join(f.layout.Root, "current")); err != nil {
				f.t.Fatalf("deleting the current link: %v", err)
			}
		},
		text:       "holds no current link that names a build, so point GOPHENBERG_INSTALL_ROOT at the install root",
		absentText: "update by hand",
	},
	"a program that is not the current build": {
		change: func(f *jobFixture, _ *updater.Job) { f.point(updater.Current, otherLinkedBuild) },
		text:   "does not name the build of Gophenberg 0.20.0 that runs this command, so run it as /",
	},
	"a linked program that is not the current build": {
		change: func(_ *jobFixture, job *updater.Job) { job.Stamp, job.RunningBuild = "linked", otherLinkedBuild },
		text:   "does not name the build of Gophenberg " + otherLinkedBuild + " that runs this command, so run it as /",
	},
	"a linked build of another version": {
		change: func(_ *jobFixture, job *updater.Job) { job.SiteBuild.Name = "0.21.0-plugins-3fa9c1d2e4b7" },
		text:   `"0.21.0-plugins-3fa9c1d2e4b7" names no build of Gophenberg 0.20.0, the version that runs`,
	},
	"the official build of another version": {
		change: func(_ *jobFixture, job *updater.Job) { job.SiteBuild.Name = offered },
		text:   `"0.21.0" names no build of Gophenberg 0.20.0`,
	},
	"a build with no name": {
		change: func(_ *jobFixture, job *updater.Job) { job.SiteBuild.Name = "" },
		text:   `"" names no build of Gophenberg 0.20.0`,
	},
	"a name with upper case digits": {
		change: func(_ *jobFixture, job *updater.Job) { job.SiteBuild.Name = running + "-plugins-3FA9C1D2E4B7" },
		text:   `"0.20.0-plugins-3FA9C1D2E4B7" names no build of Gophenberg 0.20.0`,
	},
	"a name that leaves the versions folder": {
		change: func(_ *jobFixture, job *updater.Job) { job.SiteBuild.Name = "../versions/" + linkedBuild },
		text:   `"../versions/` + linkedBuild + `" names no build of Gophenberg 0.20.0`,
	},
	"a name that leaves the folder of the version": {
		change: func(_ *jobFixture, job *updater.Job) { job.SiteBuild.Name = running + "/../notes" },
		text:   `"0.20.0/../notes" names no build of Gophenberg 0.20.0`,
	},
	"the build that runs": {
		change: func(f *jobFixture, job *updater.Job) {
			f.point(updater.Current, linkedBuild)
			job.Stamp, job.RunningBuild = "linked", linkedBuild
		},
		text: "updater: this site runs that build already", sentinel: updater.ErrBuildIsCurrent,
	},
	"a build that failed its start check or was taken back": {
		change: func(f *jobFixture, _ *updater.Job) {
			writeState(f.t, f.layout, updater.State{Refused: []string{"0.19.5", linkedBuild}})
		},
		text: "updater: that build failed its start check or was taken back before, so only a retry takes it again: " +
			linkedBuild,
		sentinel: updater.ErrBuildBlocked,
	},
	"an update that stays failed": {
		change: func(f *jobFixture, _ *updater.Job) {
			writeState(f.t, f.layout, updater.State{
				Step: updater.StepFailed, From: "0.19.0", To: running, LongJump: true, Backup: "backups/before.dump",
			})
		},
		text: "updater: the update to Gophenberg 0.20.0 failed its start check and is not settled, so first restore the " +
			"backup taken before the update",
	},
	"a theme that does not load": {
		change: func(_ *jobFixture, job *updater.Job) { job.ThemeError = errors.New("themehost: theme not installed") },
		text: "updater: the active theme does not load, so the start check of Gophenberg " + linkedBuild + " could not " +
			"tell it from a theme the new build broke",
	},
	"a build that waits for its first start": {
		change: func(f *jobFixture, _ *updater.Job) {
			writeState(f.t, f.layout, updater.State{Step: updater.StepSwitched, From: otherLinkedBuild, To: running})
		},
		text: "updater: the switch to Gophenberg 0.20.0 waits for its first start",
	},
	"a linked build that waits for its first start": {
		change: func(f *jobFixture, job *updater.Job) {
			f.point(updater.Current, otherLinkedBuild)
			job.Stamp, job.RunningBuild = "linked", otherLinkedBuild
			writeState(f.t, f.layout, updater.State{Step: updater.StepSwitched, From: running, To: otherLinkedBuild})
		},
		text: "updater: the switch to Gophenberg " + otherLinkedBuild + " waits for its first start",
	},
	"no pg_dump": {
		change: func(f *jobFixture, job *updater.Job) {
			job.Settings.PgDump = filepath.Join(f.t.TempDir(), "pg_dump")
		},
		text: "updater: the backup needs pg_dump", absentText: "-skip-backup",
	},
	"too little free disk": {
		change: func(f *jobFixture, job *updater.Job) {
			f.env["GOPHENBERG_UPDATE_DISK_MARGIN_MB"] = "1073741824"
			job.Settings = settingsOf(f.t, f.env)
		},
		text: "MB free and the switch needs",
	},
	"too little free disk for the program it writes": {
		change: func(f *jobFixture, job *updater.Job) {
			f.env["GOPHENBERG_UPDATE_DOWNLOAD_CAP_MB"] = "1073741824"
			job.Settings = settingsOf(f.t, f.env)
		},
		text: "MB free and the switch needs",
	},
}

func TestApplyRejectsASiteBuildBeforeItChangesAnything(t *testing.T) {
	t.Parallel()

	for name, tc := range siteBuildRejections {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			writer := &programWriter{program: linkedProgram(linkedBuild)}
			job := f.linkedBuildJob(writer)
			tc.change(f, &job)
			treeBefore := tree(t, f.layout.Root)

			_, err := job.Apply(t.Context())

			wantRefused(t, err, tc.text)
			if !errors.Is(err, updater.ErrRefused) || !errors.Is(err, cmp.Or(tc.sentinel, updater.ErrRefused)) {
				t.Errorf("Apply() = %v, want it marked as rejected and as %v", err, tc.sentinel)
			}
			if tc.absentText != "" && strings.Contains(fmt.Sprint(err), tc.absentText) {
				t.Errorf("Apply() = %v, want it without %q", err, tc.absentText)
			}
			if got := updater.ReasonOf(err); got != tc.reason {
				t.Errorf("ReasonOf(%v) = %q, want %q", err, got, tc.reason)
			}
			treeAfter := tree(t, f.layout.Root)
			if !reflect.DeepEqual(treeAfter, treeBefore) || writer.writeCount != 0 {
				t.Errorf("the install root changed to %v and the program was written %d times, want it left as %v",
					treeAfter, writer.writeCount, treeBefore)
			}
		})
	}
}

func TestApplyRetriesASiteBuildThatFailedWhenAPersonAsks(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	writeState(t, f.layout, updater.State{Refused: []string{"0.19.5", linkedBuild}})
	job := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)})
	job.Retry = true

	state := applied(t, job)

	if state.To != linkedBuild || !slices.Equal(state.Refused, []string{"0.19.5"}) {
		t.Errorf("Apply() of a retry = %+v, want %s switched to and no longer refused", state, linkedBuild)
	}
}

func TestApplyAsksNoDiskSpaceOfAProgramForABuildTheSiteHolds(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.runLinkedBuild(linkedBuild)
	f.env["GOPHENBERG_UPDATE_DOWNLOAD_CAP_MB"] = "1073741824"

	if state := applied(t, f.officialBuildJob()); state.To != running {
		t.Errorf("Apply() back to the official build = %+v, want %s switched to", state, running)
	}
}

func TestApplyGoesBackToTheOfficialBuildThatFailedItsStartCheckWithNoRetry(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.runLinkedBuild(linkedBuild)
	writeState(t, f.layout, updater.State{
		Step: updater.StepRolledBack, From: linkedBuild, To: running, Refused: []string{"0.19.5", running},
	})

	state := applied(t, f.officialBuildJob())

	want := updater.State{
		Step: updater.StepSwitched, From: linkedBuild, To: running, Backup: f.pluginBackupName(),
		Refused: []string{"0.19.5"},
	}
	if !reflect.DeepEqual(state, want) {
		t.Errorf("Apply() back to the official build = %+v, want %+v", state, want)
	}
	wantLink(t, filepath.Join(f.layout.Root, "current"), filepath.Join("versions", running))
	wantLink(t, filepath.Join(f.layout.Root, "previous"), filepath.Join("versions", linkedBuild))
}

// siteBuildStepFailure is a step of a job to linkedBuild that fails: the change that makes it fail, its name and error.
type siteBuildStepFailure struct {
	change      func(*jobFixture, *updater.Job, *programWriter)
	step        updater.Step
	text        string
	isBuildKept bool
}

// changeToProgram returns the change that makes the writer of a job write program.
func changeToProgram(program string) func(*jobFixture, *updater.Job, *programWriter) {
	return func(_ *jobFixture, _ *updater.Job, writer *programWriter) { writer.program = program }
}

// siteBuildStepFailures are the steps of a job to linkedBuild that fail after the job wrote them, by name.
var siteBuildStepFailures = map[string]siteBuildStepFailure{
	"a program that cannot be written": {
		change: func(_ *jobFixture, _ *updater.Job, writer *programWriter) {
			writer.err = errors.New("undefined: events.New")
		},
		step: updater.StepStage, text: "updater: write the build of Gophenberg " + linkedBuild + ": undefined: events.New",
	},
	"a program that names another version": {
		change: changeToProgram(aboutScriptWithBuildName(offered, linkedBuild, "linked")), step: updater.StepStage,
		text: "updater: rejected the build of Gophenberg " + linkedBuild + `, its about -json names version "0.21.0", ` +
			`build "` + linkedBuild + `" and stamp "linked"`,
	},
	"a program that names other plugins": {
		change: changeToProgram(linkedProgram(otherLinkedBuild)), step: updater.StepStage,
		text: `names version "0.20.0", build "` + otherLinkedBuild + `" and stamp "linked"`,
	},
	"a program that names no build": {
		change: changeToProgram(aboutScript(running, "linked", 0)), step: updater.StepStage,
		text: `names version "0.20.0", build "0.20.0" and stamp "linked"`,
	},
	"a program with the stamp of official builds": {
		change: changeToProgram(aboutScriptWithBuildName(running, linkedBuild, "official")), step: updater.StepStage,
		text: `names version "0.20.0", build "` + linkedBuild + `" and stamp "official"`,
	},
	"a program that does not answer in time": {
		change: func(f *jobFixture, job *updater.Job, writer *programWriter) {
			f.env["GOPHENBERG_UPDATE_VERIFY_TIMEOUT"] = "100ms"
			job.Settings, writer.program = settingsOf(f.t, f.env), silentProgram
		},
		step: updater.StepStage,
		text: "updater: rejected the build of Gophenberg " + linkedBuild + ", its about -json did not answer within 100ms, " +
			"the time GOPHENBERG_UPDATE_VERIFY_TIMEOUT allows",
	},
	"a program whose child keeps its output open": {
		change: changeToProgram(strings.Replace(linkedProgram(linkedBuild), "\n", "\nsleep 30 &\n", 1)),
		step:   updater.StepStage, text: "its about -json failed: exec: WaitDelay expired before I/O complete",
	},
	"a file that cannot be saved to disk": {
		change: func(f *jobFixture, job *updater.Job, writer *programWriter) {
			modeRestored(f.t, f.layout.Root)
			job.SiteBuild.WriteProgram = func(ctx context.Context, dir string) error {
				return errors.Join(writer.write(ctx, dir), os.WriteFile(filepath.Join(dir, "record.json"), nil, 0o200))
			}
		},
		step: updater.StepStage, text: "updater: save the build of Gophenberg " + linkedBuild + " to disk",
	},
	"a versions folder that cannot be saved to disk": {
		change: func(f *jobFixture, job *updater.Job, writer *programWriter) {
			versionsFolder := filepath.Join(f.layout.Root, "versions")
			modeRestored(f.t, versionsFolder)
			job.SiteBuild.WriteProgram = func(ctx context.Context, dir string) error {
				return errors.Join(writer.write(ctx, dir), os.Chmod(versionsFolder, 0o300))
			}
		},
		step: updater.StepStage, text: "updater: save the build of Gophenberg " + linkedBuild + " to disk",
		isBuildKept: true,
	},
	"a backup that fails": {
		change: func(f *jobFixture, job *updater.Job, _ *programWriter) {
			job.Settings.PgDump = newFakeDump(f.t, "pg_dump (PostgreSQL) 99.0", 2).bin
		},
		step: updater.StepBackup, text: "updater: back up the database with", isBuildKept: true,
	},
}

func TestApplyPutsTheInstallRootBackWhenAStepToASiteBuildFails(t *testing.T) {
	t.Parallel()

	for name, tc := range siteBuildStepFailures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			writeState(t, f.layout, committed)
			writer := &programWriter{program: linkedProgram(linkedBuild)}
			job := f.linkedBuildJob(writer)
			tc.change(f, &job, writer)

			_, err := job.Apply(t.Context())

			wantRefused(t, err, tc.text)
			f.wantStillRunning(committed)
			f.wantFailureOn(linkedBuild, tc.step, tc.text)
			if failure := readState(t, f.layout).Failure; failure != nil && failure.Error != fmt.Sprint(err) {
				t.Errorf("Apply() = %v, want only the error the state records %q", err, failure.Error)
			}
			if !tc.isBuildKept {
				wantMissing(t, f.layout.Build(linkedBuild))
				return
			}
			wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
		})
	}
}

func TestApplyKeepsTheOldFolderOfASiteBuildUntilTheNewOneIsSaved(t *testing.T) {
	t.Parallel()

	for name, tc := range siteBuildStepFailures {
		if tc.isBuildKept {
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
			writer := &programWriter{program: linkedProgram(linkedBuild)}
			job := f.linkedBuildJob(writer)
			tc.change(f, &job, writer)

			_, err := job.Apply(t.Context())

			wantRefused(t, err, tc.text)
			wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(otherLinkedBuild))
		})
	}
}

func TestApplyPointsPreviousBackWhenALinkedBuildCannotPointCurrentAway(t *testing.T) {
	t.Parallel()

	for name, previousBuild := range map[string]string{"no previous link": "", "a previous link": otherLinkedBuild} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.runLinkedBuild(linkedBuild)
			if previousBuild != "" {
				f.point(updater.Previous, previousBuild)
			}
			keepFile(t, f.layout, filepath.Join(".current.partial", "file"), "in the way of the new link")

			_, err := f.officialBuildJob().Apply(t.Context())

			wantRefused(t, err, "updater: point current at 0.20.0")
			f.wantStillRunning(updater.State{})
			previousLink := filepath.Join(f.layout.Root, "previous")
			if previousBuild == "" {
				wantMissing(t, previousLink)
				return
			}
			wantLink(t, previousLink, filepath.Join("versions", previousBuild))
		})
	}
}

func TestApplyKeepsTheOfficialBuildWhenASwitchBackToItStops(t *testing.T) {
	t.Parallel()

	for name, stop := range map[string]func(*jobFixture){
		"a switch back that fails": func(f *jobFixture) {
			job := f.officialBuildJob()
			job.Settings.PgDump = newFakeDump(f.t, "pg_dump (PostgreSQL) 99.0", 2).bin
			_, err := job.Apply(f.t.Context())
			wantRefused(f.t, err, "updater: back up the database with")
			f.wantFailureOn(running, updater.StepBackup, "updater: back up the database with")
		},
		"a job after a switch back that stopped": func(f *jobFixture) {
			writeState(f.t, f.layout, updater.State{Step: updater.StepBackup, From: otherLinkedBuild, To: running})
			keepFile(f.t, f.layout, "backups/0.20.0-plugins-20261019T120000Z.dump.partial", "half a dump")
			applied(f.t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))
			f.wantNothingHalfWritten()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.runLinkedBuild(otherLinkedBuild)

			stop(f)

			wantFile(t, f.layout.Binary(running), aboutScript(running, "official", 0))
		})
	}
}

func TestApplyClearsOnlyTheHiddenFoldersOfASiteBuildThatStopped(t *testing.T) {
	t.Parallel()

	for _, step := range []updater.Step{updater.StepStage, updater.StepBackup, updater.StepSwitched} {
		t.Run(string(step), func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			writeState(t, f.layout, updater.State{
				Step: step, From: running, To: otherLinkedBuild, Refused: []string{"0.19.5"},
			})
			f.placeProgram(otherLinkedBuild, linkedProgram(otherLinkedBuild))
			keepFile(t, f.layout, filepath.Join("versions", "."+otherLinkedBuild+".partial", "gophenberg"), "half of it")
			keepFile(t, f.layout, filepath.Join("versions", "."+otherLinkedBuild+".old", "gophenberg"), "the one before")

			state := applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

			if !slices.Equal(state.Refused, []string{"0.19.5"}) {
				t.Errorf("Apply() after a stop lists %v as refused, want 0.19.5 alone", state.Refused)
			}
			f.wantNothingHalfWritten()
			wantFile(t, f.layout.Binary(otherLinkedBuild), linkedProgram(otherLinkedBuild))
		})
	}
}

func TestApplyClearsASwitchOfALinkedBuildThatStoppedBeforeItsLinksMoved(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.runLinkedBuild(linkedBuild)
	writeState(t, f.layout, updater.State{Step: updater.StepSwitched, From: linkedBuild, To: otherLinkedBuild})
	job := f.officialBuildJob()
	job.Settings.PgDump = newFakeDump(t, "pg_dump (PostgreSQL) 99.0", 2).bin

	_, err := job.Apply(t.Context())

	wantRefused(t, err, "updater: back up the database with")
	f.wantStillRunning(updater.State{})
}

func TestApplyClearsAStoppedJobToTheBuildThatRunsNow(t *testing.T) {
	t.Parallel()

	for name, jobOf := range map[string]func(*jobFixture) updater.Job{
		"the official build": func(f *jobFixture) updater.Job {
			return f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)})
		},
		"a linked build": func(f *jobFixture) updater.Job {
			f.runLinkedBuild(otherLinkedBuild)
			return f.officialBuildJob()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			job := jobOf(f)
			job.Settings.PgDump = newFakeDump(t, "pg_dump (PostgreSQL) 99.0", 2).bin
			writeState(t, f.layout, updater.State{
				Step: updater.StepBackup, From: "0.19.0", To: f.runningBuild, Refused: []string{"0.19.5"},
			})
			keepFile(t, f.layout, "backups/0.19.0-20261019T120000Z.dump.partial", "half a dump")

			_, err := job.Apply(t.Context())

			wantRefused(t, err, "updater: back up the database with")
			f.wantStillRunning(updater.State{Refused: []string{"0.19.5"}})
			if names := folderNames(t, f.layout.Build(f.runningBuild)); !slices.Contains(names, "gophenberg") {
				t.Errorf("the folder of the build that runs holds %v, want its program kept", names)
			}
		})
	}
}

func TestApplyNamesTheFolderOfAnOfficialBuildThatIsGone(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.runLinkedBuild(linkedBuild)
	if err := os.RemoveAll(f.layout.Build(running)); err != nil {
		t.Fatalf("deleting the official build: %v", err)
	}

	_, err := f.officialBuildJob().Apply(t.Context())

	want := "updater: " + f.layout.Build(running) + " holds no build to switch to: updater: rejected the build of " +
		"Gophenberg 0.20.0, its about -json failed: "
	wantRefused(t, err, want)
	f.wantStillRunning(updater.State{})
	f.wantFailureOn(running, updater.StepStage, want)
}

// oldBuildFolder is the folder of an install root that a job moves the old folder of linkedBuild to.
var oldBuildFolder = filepath.Join("versions", "."+linkedBuild+".old")

func TestApplyReplacesABuildWhoseOldFolderItCannotDelete(t *testing.T) {
	t.Parallel()

	for name, mode := range map[string]os.FileMode{
		"a folder it cannot list": 0o300, "a folder it cannot delete from": 0o500,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
			keepFile(t, f.layout, filepath.Join("versions", linkedBuild, "record.json"), "of the build before")
			modeRestored(t, filepath.Join(f.layout.Root, oldBuildFolder))
			denied(t, f.layout.Build(linkedBuild), mode)

			applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

			wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
			wantFile(t, filepath.Join(f.layout.Root, oldBuildFolder, "record.json"), "of the build before")
		})
	}
}

func TestApplyReplacesABuildWhateverAnEarlierJobMovedAway(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
	keepFile(t, f.layout, filepath.Join(oldBuildFolder, "record.json"), "of an earlier job")

	applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
	f.wantNothingHalfWritten()
}

func TestApplyKeepsTheOldFolderOfASiteBuildItCannotMoveAway(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
	keepFile(t, f.layout, filepath.Join(oldBuildFolder, "record.json"), "of an earlier job")
	denied(t, filepath.Join(f.layout.Root, oldBuildFolder), 0o300)

	_, err := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}).Apply(t.Context())

	wantRefused(t, err, "updater: save the build of Gophenberg "+linkedBuild+" to disk")
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), oldBuildFolder) {
		t.Errorf("Apply() = %v, want it to name %s and the permission it lacks", err, oldBuildFolder)
	}
	wantLink(t, filepath.Join(f.layout.Root, "current"), filepath.Join("versions", running))
	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(otherLinkedBuild))
}

func TestApplyPutsASiteBuildInThePlaceOfALinkAndKeepsTheBuildTheLinkNames(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	if err := os.Symlink(running, f.layout.Build(linkedBuild)); err != nil {
		t.Fatalf("linking the folder of the linked build: %v", err)
	}

	applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

	wantFile(t, f.layout.Binary(running), "#!/bin/sh\n")
	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
}

func TestApplyReportsAVersionsFolderItCannotWriteOnceItPlanned(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	versionsFolder := filepath.Join(f.layout.Root, "versions")
	modeRestored(t, versionsFolder)
	writer := &programWriter{program: linkedProgram(linkedBuild)}
	plannedJob, err := f.linkedBuildJob(writer).Plan(t.Context())
	if err != nil {
		t.Fatalf("Plan() = %v, want every check passed", err)
	}
	if err := os.Chmod(versionsFolder, 0o500); err != nil {
		t.Fatalf("locking the versions folder: %v", err)
	}

	_, err = plannedJob.Apply(t.Context())

	wantRefused(t, err, "updater: make the build folder")
	f.wantStillRunning(updater.State{})
	if writer.writeCount != 0 {
		t.Errorf("the program was written %d times, want it never written", writer.writeCount)
	}
}

func TestApplyRejectsAnArchiveWhileALinkedBuildRuns(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.runLinkedBuild(linkedBuild)
	treeBefore := tree(t, f.layout.Root)

	_, err := f.job().Apply(t.Context())

	wantRefused(t, err, "updater: this is a linked build of Gophenberg 0.20.0, which an official archive would replace "+
		"without the plugins built into it")
	if got := updater.ReasonOf(err); got != updater.CustomBuild {
		t.Errorf("ReasonOf(%v) = %q, want %q", err, got, updater.CustomBuild)
	}
	if treeAfter := tree(t, f.layout.Root); !reflect.DeepEqual(treeAfter, treeBefore) {
		t.Errorf("the install root changed to %v, want it left as %v", treeAfter, treeBefore)
	}
}

func TestApplyChecksAnOfficialBuildWithNoTimeLimit(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.env["GOPHENBERG_UPDATE_VERIFY_TIMEOUT"] = "1ms"
	slowProgram := strings.Replace(aboutScript(offered, "official", 0), "\n", "\nsleep 0.2\n", 1)
	f.artifact = f.site.archive(releaseArchive(t, slowProgram), f.site.release)
	f.offer(running, keepOffer)

	if state := applied(t, f.job()); state.To != offered {
		t.Errorf("Apply() = %+v, want 0.21.0 switched to however long its check takes", state)
	}
}
