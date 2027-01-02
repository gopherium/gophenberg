// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/gopherium/gophenberg/internal/version"
)

// linkedStamp is the build stamp of a program a site linked with its plugins.
const linkedStamp = "linked"

var (
	// ErrBuildIsCurrent stops a job to the build that runs.
	ErrBuildIsCurrent = errors.New("updater: this site runs that build already")
	// ErrBuildBlocked stops a job to a linked build that failed its start check or was taken back, unless it is a retry.
	ErrBuildBlocked = errors.New("updater: that build failed its start check or was taken back before, so only a " +
		"retry takes it again")
)

// SiteBuild is a build of the running version that a site keeps or links.
type SiteBuild struct {
	Name string
	// WriteProgram writes the gophenberg binary into dir, nil for a build the site must hold already.
	WriteProgram func(ctx context.Context, dir string) error
	// DiskBytes is how many bytes WriteProgram may write to the disk.
	DiskBytes int64
	// Check returns why the program in programFile must not run this site, nil to switch to it with no such check.
	Check func(ctx context.Context, programFile string) error
}

// stampOf returns the stamp the program of the build called name must carry, official for any but a linked build.
func stampOf(name string) string {
	if version.IsLinkedBuildName(name) {
		return linkedStamp
	}
	return officialStamp
}

// isSwitchWithinVersion reports whether the builds called oldBuild and newBuild are two builds of one version.
func isSwitchWithinVersion(oldBuild, newBuild string) bool {
	return oldBuild != newBuild && version.CoreVersionOf(oldBuild) == version.CoreVersionOf(newBuild)
}

// siteBuildChecks returns, in order, the checks of a job to a site build that come before those every job shares.
func (r *run) siteBuildChecks() []func() error {
	return []func() error{
		r.checkNoCustomBuild, r.checkInstallRoot, r.checkSiteBuildVersion, r.checkBuildDiffers, r.checkBuildNotBlocked,
		r.checkNoFailedUpdate, r.checkTheme,
	}
}

// CheckSiteBuildSupport returns why the install of the job cannot switch to any build of its own, as Plan says it too.
func (j Job) CheckSiteBuildSupport() error {
	j.SiteBuild = &SiteBuild{}
	r := &run{job: j, layout: j.Settings.Layout()}
	return cmp.Or(r.checkNoCustomBuild(), r.checkInstallRoot())
}

// CheckSiteBuild returns why the install of the job has no program that answers as its site build, nil if it has one.
func (j Job) CheckSiteBuild(ctx context.Context) error {
	r := &run{job: j}
	return r.checkSiteBuild(ctx, j.Settings.Layout().Binary(r.targetBuild()))
}

// checkNoCustomBuild rejects a site build while a custom build runs, whose own plugins the site build does not hold.
func (r *run) checkNoCustomBuild() error {
	if r.job.Stamp == officialStamp || r.job.Stamp == linkedStamp {
		return nil
	}
	return cannotUpdateError{reason: CustomBuild, message: fmt.Sprintf("updater: this is a %s build of Gophenberg %s, "+
		"which a build of this site would replace without the plugins built into it, so change the plugins where you "+
		"build it", cmp.Or(r.job.Stamp, "custom"), r.runningVersion())}
}

// checkSiteBuildVersion rejects a site build of any version but the one that runs, and a name that is no build name.
func (r *run) checkSiteBuildVersion() error {
	if version.CoreVersionOf(r.targetBuild()) == r.runningVersion() {
		return nil
	}
	return fmt.Errorf("updater: %q names no build of Gophenberg %s, the version that runs", r.targetBuild(),
		r.runningVersion())
}

// checkBuildDiffers rejects a site build that is the build that runs.
func (r *run) checkBuildDiffers() error {
	if r.targetBuild() != r.runningBuild() {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrBuildIsCurrent, r.targetBuild())
}

// checkBuildNotBlocked rejects a linked build that failed its start check or was taken back, unless it is a retry.
func (r *run) checkBuildNotBlocked() error {
	name := r.targetBuild()
	if r.job.Retry || name == r.runningVersion() {
		return nil
	}
	if slices.Contains(r.foundState.Refused, name) {
		return fmt.Errorf("%w: %s", ErrBuildBlocked, name)
	}
	return nil
}

// checkNoFailedUpdate rejects a site build while the last update stands failed, saying how to bring the site back.
func (r *run) checkNoFailedUpdate() error {
	if r.foundState.Step != StepFailed {
		return nil
	}
	return fmt.Errorf("updater: the update to Gophenberg %s failed its start check and is not settled, so first %s",
		r.foundState.To, r.layout.restoreText(r.foundState))
}

// stageSiteBuild has the site check a folder that is the site build, and writes the build into a new one otherwise.
func (r *run) stageSiteBuild(ctx context.Context, _ *State) error {
	name := r.targetBuild()
	err := r.checkSiteBuild(ctx, r.layout.Binary(name))
	if err == nil {
		return r.checkOnSite(ctx, r.layout.Binary(name))
	}
	if r.job.SiteBuild.WriteProgram == nil {
		return fmt.Errorf("updater: %s holds no build to switch to: %w", r.layout.Build(name), err)
	}
	return r.writeSiteBuild(ctx)
}

// writeSiteBuild writes the site build into its partial folder, checks it there, then gives the folder its name.
func (r *run) writeSiteBuild(ctx context.Context) error {
	name := r.targetBuild()
	partialFolder := r.layout.partialBuild(name)
	_ = os.RemoveAll(partialFolder)
	if err := os.MkdirAll(partialFolder, 0o755); err != nil {
		return folderNotMade(err)
	}
	if err := r.job.SiteBuild.WriteProgram(ctx, partialFolder); err != nil {
		return fmt.Errorf("updater: write the build of Gophenberg %s: %w", name, err)
	}
	programFile := filepath.Join(partialFolder, binaryName)
	if err := r.checkSiteBuild(ctx, programFile); err != nil {
		return err
	}
	if err := r.checkOnSite(ctx, programFile); err != nil {
		return err
	}
	return r.layout.finishBuild(name)
}

// checkOnSite returns why the site rejects the program in programFile, nil for a site build with no check of its own.
func (r *run) checkOnSite(ctx context.Context, programFile string) error {
	if r.job.SiteBuild.Check == nil {
		return nil
	}
	return r.job.SiteBuild.Check(ctx, programFile)
}

// checkSiteBuild rejects a program at binary that is not the site build or does not say so within the verify timeout.
func (r *run) checkSiteBuild(ctx context.Context, binary string) error {
	settings := r.job.Settings
	checkCtx, cancel := context.WithTimeout(ctx, settings.VerifyTimeout)
	defer cancel()
	err := checkBuild(checkCtx, binary, r.targetBuild())
	if err != nil && errors.Is(checkCtx.Err(), context.DeadlineExceeded) {
		return withFailureCode(FailureBuildRejected, fmt.Errorf("updater: rejected the build of Gophenberg %s, its about "+
			"-json did not answer within %v, the time %s allows", r.targetBuild(), settings.VerifyTimeout,
			settings.names.Key("UPDATE_VERIFY_TIMEOUT")))
	}
	return err
}
