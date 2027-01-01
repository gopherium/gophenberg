// SPDX-License-Identifier: Apache-2.0

package updater_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/updater"
)

// errMissingSetting is the reason a site rejects a program in a test.
var errMissingSetting = errors.New("events needs EVENTS_SECRET")

// checkedPrograms records each program the check of a site build was given, and answers err.
type checkedPrograms struct {
	files []string
	err   error
}

// check records programFile and returns the error of the recorder.
func (c *checkedPrograms) check(_ context.Context, programFile string) error {
	c.files = append(c.files, programFile)
	return c.err
}

func TestApplyHasTheSiteCheckAProgramInItsPartialFolderBeforeItSwitches(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	checked := &checkedPrograms{}
	job := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)})
	job.SiteBuild.Check = checked.check

	applied(t, job)

	want := filepath.Join(f.layout.Root, "versions", "."+linkedBuild+".partial", "gophenberg")
	if len(checked.files) != 1 || checked.files[0] != want {
		t.Errorf("the site checked %q, want %q", checked.files, want)
	}
}

func TestApplyStopsWhenTheSiteRejectsTheProgramItWrote(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	job := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)})
	job.SiteBuild.Check = (&checkedPrograms{err: errMissingSetting}).check

	_, err := job.Apply(t.Context())

	if !errors.Is(err, errMissingSetting) {
		t.Errorf("Apply() = %v, want %v", err, errMissingSetting)
	}
	f.wantStillRunning(updater.State{})
	f.wantFailureOn(linkedBuild, updater.StepStage, "", errMissingSetting.Error())
	wantMissing(t, f.layout.Build(linkedBuild))
}

func TestApplyHasTheSiteCheckABuildItHoldsAndWritesItNotAgain(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.placeProgram(linkedBuild, linkedProgram(linkedBuild))
	checked, writer := &checkedPrograms{err: errMissingSetting}, &programWriter{program: linkedProgram(linkedBuild)}
	job := f.linkedBuildJob(writer)
	job.SiteBuild.Check = checked.check

	_, err := job.Apply(t.Context())

	if !errors.Is(err, errMissingSetting) || writer.writeCount != 0 {
		t.Errorf("Apply() = %v after %d writes, want %v and no write", err, writer.writeCount, errMissingSetting)
	}
	if want := f.layout.Binary(linkedBuild); len(checked.files) != 1 || checked.files[0] != want {
		t.Errorf("the site checked %q, want %q", checked.files, want)
	}
	f.wantStillRunning(updater.State{})
	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
}

func TestApplyAsksForTheDiskSpaceASiteBuildNames(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.env["GOPHENBERG_UPDATE_DOWNLOAD_CAP_MB"] = "1073741824"
	job := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)})
	job.SiteBuild.DiskBytes = 1 << 50

	_, err := job.Apply(t.Context())

	wantRefused(t, err, "MB free and the switch needs")
	job.SiteBuild.DiskBytes = 1 << 20
	applied(t, job)
}

func TestCheckSiteBuildSupportNamesWhyAnInstallCannotSwitchToItsOwnBuilds(t *testing.T) {
	t.Parallel()

	installRoot := t.TempDir()
	for name, tc := range map[string]struct {
		installRoot, stamp string
		reason             updater.Reason
		text               string
	}{
		"an official build": {installRoot: installRoot, stamp: "official"},
		"a linked build":    {installRoot: installRoot, stamp: "linked"},
		"a custom build": {
			installRoot: installRoot, reason: updater.CustomBuild,
			text: "updater: this is a custom build of Gophenberg 0.20.0, which a build of this site would replace",
		},
		"no install root": {
			stamp: "official", reason: updater.NoInstallRoot, text: "updater: GOPHENBERG_INSTALL_ROOT is empty",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			job := updater.Job{
				Settings: settingsOf(t, map[string]string{"GOPHENBERG_INSTALL_ROOT": tc.installRoot}), Stamp: tc.stamp,
			}
			job.Check.Site.Running = running

			err := job.CheckSiteBuildSupport()

			if tc.text != "" {
				wantRefused(t, err, tc.text)
			} else if err != nil {
				t.Errorf("CheckSiteBuildSupport() = %v, want nil", err)
			}
			if got := updater.ReasonOf(err); got != tc.reason {
				t.Errorf("ReasonOf(%v) = %q, want %q", err, got, tc.reason)
			}
		})
	}
}

func TestCheckSiteBuildNamesWhyAnInstallHasNoProgramOfTheBuild(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ program, text string }{
		"a program of the build":     {program: linkedProgram(linkedBuild)},
		"no program":                 {text: "its about -json failed"},
		"a program of other plugins": {program: linkedProgram(otherLinkedBuild), text: "its about -json names version"},
		"a program with no answer":   {program: silentProgram, text: "its about -json did not answer within 3s"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.env["GOPHENBERG_UPDATE_VERIFY_TIMEOUT"] = "3s"
			if tc.program != "" {
				f.placeProgram(linkedBuild, tc.program)
			}

			err := f.linkedBuildJob(&programWriter{}).CheckSiteBuild(t.Context())

			if tc.text != "" {
				wantRefused(t, err, "updater: rejected the build of Gophenberg "+linkedBuild+", "+tc.text)
			} else if err != nil {
				t.Errorf("CheckSiteBuild() = %v, want nil", err)
			}
		})
	}
}

func TestFileDownloadFetchesAFileItsCheckTakes(t *testing.T) {
	t.Parallel()

	server := startSite(t, true, serving(archiveBody, &requests{}))
	var checkedText string
	download := updater.FileDownload{
		Address: server.URL + archivePath, Partial: filepath.Join(t.TempDir(), "file"), Cap: int64(len(archiveBody)),
		Client: updater.NewClient(10 * time.Second),
		Check: func(file io.ReadSeeker) error {
			text, err := io.ReadAll(file)
			checkedText = string(text)
			return err
		},
	}

	file, err := download.Fetch(t.Context())
	if err != nil {
		t.Fatalf("Fetch() = %v, want nil", err)
	}

	t.Cleanup(func() { _ = file.Close() })
	wantChecked(t, file)
	if checkedText != string(archiveBody) {
		t.Errorf("the check read %q, want the whole file from its start", checkedText)
	}
}

func TestFileDownloadKeepsNoFileItsCheckRejects(t *testing.T) {
	t.Parallel()

	server := startSite(t, true, serving(archiveBody, &requests{}))
	errCheck := errors.New("another checksum")
	download := updater.FileDownload{
		Address: server.URL + archivePath, Partial: filepath.Join(t.TempDir(), "file"), Cap: int64(len(archiveBody)),
		Client: updater.NewClient(10 * time.Second), Check: func(io.ReadSeeker) error { return errCheck },
	}

	file, err := download.Fetch(t.Context())

	if file != nil || !errors.Is(err, errCheck) {
		t.Errorf("Fetch() = %v, %v, want no file and %v", file, err, errCheck)
	}
	wantMissing(t, download.Partial)
}

func TestCannotUpdateNamesALinkedBuildAsOne(t *testing.T) {
	t.Parallel()

	settings := settingsOf(t, map[string]string{"GOPHENBERG_INSTALL_ROOT": t.TempDir()})
	if got := updater.CannotUpdate(settings, "linked"); got != updater.LinkedBuild {
		t.Errorf("CannotUpdate() under the stamp linked = %q, want %q", got, updater.LinkedBuild)
	}
	if updater.LinkedBuild != "linked_build" {
		t.Errorf("the reason is %q, want linked_build, which the admin has a text for", updater.LinkedBuild)
	}
}
