// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/version"
)

const (
	// serverLookup reads the PostgreSQL major of the server and the size in bytes of the site database.
	serverLookup = "SELECT current_setting('server_version_num')::int / 10000, pg_database_size(current_database())"
	// busyTries is how many times a staged binary runs while the system answers that it is still open for writing.
	busyTries = 20
	// busyPause is the wait between two runs of a staged binary still open for writing.
	busyPause = 50 * time.Millisecond
	// outputWait is the wait for the output of a staged binary that ended while a process it started keeps it open.
	outputWait = 5 * time.Second
)

// StepsBeforeSwitch are the steps a job writes before its switch, in order.
var StepsBeforeSwitch = []Step{StepDownload, StepStage, StepBackup}

// Job is one switch of a server install to another build, a release the update site offers or its own site build.
type Job struct {
	Settings     Settings
	Check        update.Config
	Store        update.Settings
	DB           *sql.DB
	DatabaseURL  string
	Stamp        string
	RunningBuild string
	Kit          string
	ThemeError   error
	To           string
	Retry        bool
	SkipBackup   bool
	SiteBuild    *SiteBuild
}

// server is what a job reads of the database server: its PostgreSQL major and the size of the site database.
type server struct {
	major int
	size  int64
}

// run is one job under way: the job, its install root, the state found there and on disk, the update and what it read.
type run struct {
	job           Job
	layout        Layout
	foundState    State
	stateOnDisk   State
	previousBuild string
	chosenUpdate  update.Chosen
	artifact      update.Artifact
	server        server
	archive       *os.File
}

// step is one step of a job that changes the install root, written to the state file before it runs.
type step struct {
	name Step
	run  func(context.Context, *State) error
}

// retryError rejects a version that failed its start check or was taken back after an earlier update.
type retryError struct {
	update.RefusedError
}

// Error says that the version failed or was taken back before, and the command that takes it again.
func (e retryError) Error() string {
	return "updater: Gophenberg " + e.Version + " failed its start check or was taken back after an earlier update, so " +
		"update:apply never takes it again on its own, run update:apply -to " + e.Version + " -retry to try it again"
}

// Unwrap returns the error the check refused the version with.
func (e retryError) Unwrap() error {
	return e.RefusedError
}

// SwitchedError reports a job whose switch stands although a step after it failed, so its build waits for a restart.
type SwitchedError struct {
	BuildName string
	Err       error
}

// Error says that current names the build and that Gophenberg must restart to start it, with the failure.
func (e SwitchedError) Error() string {
	return fmt.Sprintf("updater: current names Gophenberg %s, so restart Gophenberg to start it: %v", e.BuildName, e.Err)
}

// Unwrap returns the failure after the switch.
func (e SwitchedError) Unwrap() error {
	return e.Err
}

// PlannedJob is a job whose checks before its first step passed, holding the update lock until the rest of it ends.
type PlannedJob struct {
	run     *run
	release func()
}

// Apply locks, checks, plans, writes the new build, backs up and switches, returning the state the job ends at.
func (j Job) Apply(ctx context.Context) (State, error) {
	plannedJob, err := j.Plan(ctx)
	if err != nil {
		return State{}, err
	}
	return plannedJob.Apply(ctx)
}

// Plan reads the database server, takes the update lock and runs every check that comes before the first step.
func (j Job) Plan(ctx context.Context) (*PlannedJob, error) {
	databaseServer, err := serverOf(ctx, j.DB)
	if err != nil {
		return nil, err
	}
	release, err := Lock(ctx, j.DB)
	if err != nil {
		return nil, err
	}
	r, err := j.plannedRun(ctx, databaseServer)
	if err != nil {
		release()
		return nil, err
	}
	return &PlannedJob{run: r, release: release}, nil
}

// Apply writes the new build, backs up and switches, then lets go of the update lock, returning the state it ends at.
func (p *PlannedJob) Apply(ctx context.Context) (State, error) {
	defer p.release()
	return p.run.apply(ctx)
}

// serverOf reads the PostgreSQL major of the server db connects to and the size of its database.
func serverOf(ctx context.Context, db *sql.DB) (server, error) {
	var databaseServer server
	if err := db.QueryRowContext(ctx, serverLookup).Scan(&databaseServer.major, &databaseServer.size); err != nil {
		return server{}, fmt.Errorf("updater: read the database server: %w", err)
	}
	return databaseServer, nil
}

// plannedRun reads the state, chooses the update and returns the run once no check of the plan rejects it.
func (j Job) plannedRun(ctx context.Context, databaseServer server) (*run, error) {
	r := &run{job: j, layout: j.Settings.Layout(), server: databaseServer}
	if err := r.readState(); err != nil {
		return nil, err
	}
	if err := r.chooseUpdate(ctx); err != nil {
		return nil, err
	}
	return r, r.checkJob(ctx)
}

// readState reads the state the install root holds, none for an install with no install root.
func (r *run) readState() error {
	if r.layout.Root == "" {
		return nil
	}
	state, err := r.layout.ReadState()
	r.foundState, r.stateOnDisk = state, state
	return err
}

// chooseUpdate picks the release the update site offers this server, none for a job to a site build.
func (r *run) chooseUpdate(ctx context.Context) error {
	if r.job.SiteBuild != nil {
		return nil
	}
	chosenUpdate, err := update.Choose(ctx, r.updateCheckConfig(), r.job.Store, r.job.To)
	if err != nil {
		return retryHint(err)
	}
	r.chosenUpdate = chosenUpdate
	return nil
}

// updateCheckConfig returns the config of the update check for this server, with the versions listed as refused.
func (r *run) updateCheckConfig() update.Config {
	cfg := r.job.Check
	cfg.Site.ServerMajor = r.server.major
	cfg.Site.Refused = r.foundState.Refused
	if r.job.Retry {
		cfg.Site = cfg.Site.Lift(r.job.To)
	}
	return cfg
}

// retryHint returns err refused when the update site stopped the choice, naming how to retry a version that failed.
func retryHint(err error) error {
	var refused update.RefusedError
	switch {
	case !errors.Is(err, update.ErrNotTaken):
		return err
	case errors.As(err, &refused):
		return refusedError{err: retryError{RefusedError: refused}}
	}
	return refusedError{err: err}
}

// runningVersion returns the version of the binary that runs the job.
func (r *run) runningVersion() string {
	return r.job.Check.Site.Running
}

// runningBuild returns the name of the build that runs the job.
func (r *run) runningBuild() string {
	return r.job.RunningBuild
}

// targetBuild returns the name of the build the job switches to.
func (r *run) targetBuild() string {
	if r.job.SiteBuild != nil {
		return r.job.SiteBuild.Name
	}
	return r.chosenUpdate.Found.Version
}

// backsUp reports whether the job takes a backup: always for a long jump, otherwise unless a person skipped it.
func (r *run) backsUp() bool {
	return r.chosenUpdate.Found.LongJump || !r.job.SkipBackup
}

// programBytes returns how many bytes the job may write for the new program: what its site build says, or a download.
func (r *run) programBytes() int64 {
	if r.job.SiteBuild != nil {
		return r.job.SiteBuild.DiskBytes
	}
	return r.job.Settings.DownloadCap
}

// apply clears what a stopped job left, then runs each step and the switch, putting the install root back on failure.
func (r *run) apply(ctx context.Context) (State, error) {
	r.clearInterruptedJob()
	r.previousBuild, _ = r.layout.Named(Previous)
	state := State{
		From: r.runningBuild(), To: r.targetBuild(), LongJump: r.chosenUpdate.Found.LongJump, Refused: r.foundState.Refused,
	}
	for _, s := range r.steps() {
		state.Step = s.name
		err := r.write(state)
		if err == nil {
			err = s.run(ctx, &state)
		}
		if err != nil {
			return State{}, r.putBack(s.name, withStoppedJobCode(ctx, err))
		}
	}
	state.Step, state.Refused = StepSwitched, refusedBuildsWithout(r.foundState.Refused, r.targetBuild())
	if err := r.switchBuilds(state); err != nil {
		return State{}, r.putBack(StepSwitched, err)
	}
	return state, nil
}

// write writes state over the state file, refusing when another command wrote it after the job last read or wrote it.
func (r *run) write(state State) error {
	return r.runIfStateUnchanged(func() error { return r.save(state) })
}

// save writes state over the state file as the job holds the state lock, keeping it as what the file now holds.
func (r *run) save(state State) error {
	err := r.layout.WriteState(state)
	if err == nil {
		r.stateOnDisk = state
	}
	return err
}

// runIfStateUnchanged runs change under the state lock if the state file still holds what the job last read or wrote.
func (r *run) runIfStateUnchanged(change func() error) error {
	state, unlock, err := r.layout.lockedState()
	if err != nil {
		return err
	}
	defer unlock()
	if !sameState(state, r.stateOnDisk) {
		return errStateChanged
	}
	return change()
}

// steps returns the steps of the job before its switch in order, the backup only when the job takes one.
func (r *run) steps() []step {
	steps := []step{{name: StepDownload, run: r.download}, {name: StepStage, run: r.stage}}
	if r.job.SiteBuild != nil {
		steps = []step{{name: StepStage, run: r.stageSiteBuild}}
	}
	if r.backsUp() {
		steps = append(steps, step{name: StepBackup, run: r.backUp})
	}
	return steps
}

// download fetches the archive into the downloads folder and checks it, keeping it open for the stage.
func (r *run) download(ctx context.Context, _ *State) error {
	partialArchive := r.layout.Download(r.targetBuild())
	_ = os.MkdirAll(filepath.Dir(partialArchive), 0o755)
	archive, err := Download{
		Artifact: r.artifact, Signers: r.chosenUpdate.Signers, Partial: partialArchive,
		Cap: r.job.Settings.DownloadCap, Client: NewClient(r.job.Settings.DownloadTimeout),
	}.Fetch(ctx)
	r.archive = archive
	return err
}

// stage unpacks the archive into a new build folder and checks the build, deleting the download either way.
func (r *run) stage(ctx context.Context, _ *State) error {
	defer r.dropArchive()
	buildFolder := r.layout.Build(r.targetBuild())
	_ = os.MkdirAll(filepath.Dir(buildFolder), 0o755)
	_ = r.layout.deleteBuild(r.targetBuild())
	if err := Unpack(r.archive, buildFolder); err != nil {
		return err
	}
	return checkBuild(ctx, r.layout.Binary(r.targetBuild()), r.targetBuild())
}

// dropArchive closes the downloaded archive and deletes it.
func (r *run) dropArchive() {
	_ = r.archive.Close()
	_ = os.Remove(r.archive.Name())
}

// aboutJSON returns what binary answers to about -json.
func aboutJSON(ctx context.Context, binary string) ([]byte, error) {
	for try := 1; ; try++ {
		cmd := exec.CommandContext(ctx, binary, "about", "-json")
		cmd.WaitDelay = outputWait
		out, err := cmd.Output()
		if !errors.Is(err, syscall.ETXTBSY) || try == busyTries {
			return out, err
		}
		time.Sleep(busyPause)
	}
}

// aboutFacts is what about -json of a binary says it is, its build name empty before builds had one.
type aboutFacts struct {
	Version   string `json:"version"`
	BuildName string `json:"build_name"`
	Stamp     string `json:"stamp"`
}

// checkBuild runs about -json of the staged binary, rejecting one that is not the build called name.
func checkBuild(ctx context.Context, binary, name string) error {
	out, err := aboutJSON(ctx, binary)
	if err != nil {
		return withFailureCode(FailureBuildRejected,
			fmt.Errorf("updater: rejected the build of Gophenberg %s, its about -json failed: %w", name, err))
	}
	var facts aboutFacts
	_ = json.Unmarshal(out, &facts)
	facts.BuildName = cmp.Or(facts.BuildName, facts.Version)
	if facts != (aboutFacts{Version: version.CoreVersionOf(name), BuildName: name, Stamp: stampOf(name)}) {
		return withFailureCode(FailureBuildRejected, fmt.Errorf("updater: rejected the build of Gophenberg %s, its about "+
			"-json names version %q, build %q and stamp %q", name, facts.Version, facts.BuildName, facts.Stamp))
	}
	return nil
}

// backUp takes the backup the switch needs, naming it in state and sparing the backup the state found names.
func (r *run) backUp(ctx context.Context, state *State) error {
	label := r.runningVersion()
	if isSwitchWithinVersion(r.runningBuild(), r.targetBuild()) {
		label += pluginSwitchSuffix
	}
	name := backupName(label, r.job.Check.Now())
	state.Backup = filepath.Join(backupsFolder, name)
	return withFailureCode(FailureBackup, Backup{
		PgDump: r.job.Settings.PgDump, DatabaseURL: r.job.DatabaseURL, Folder: r.layout.Backups(), Name: name,
		SparedName: filepath.Base(r.foundState.Backup), Keep: r.job.Settings.BackupsKept,
	}.Take(ctx))
}

// switchBuilds writes state, then points previous at the running build and current at the new one, in one lock hold.
func (r *run) switchBuilds(state State) error {
	return r.runIfStateUnchanged(func() error {
		if err := r.save(state); err != nil {
			return err
		}
		if err := r.layout.Point(Previous, state.From); err != nil {
			return err
		}
		return r.layout.Point(Current, state.To)
	})
}

// putBack undoes what the job left half done and records its failure in the state it found, unless current moved.
func (r *run) putBack(failedStep Step, err error) error {
	if r.hasSwitched() {
		return SwitchedError{BuildName: r.targetBuild(), Err: err}
	}
	r.removeJobFiles(r.targetBuild())
	if errors.Is(err, errStateChanged) {
		return errors.Join(err, r.putPreviousBack())
	}
	return errors.Join(err, r.putPreviousBack(), r.write(r.stateAfterFailure(failedStep, err)))
}

// stateAfterFailure returns the state the job found with the job's builds, failedStep and err as its failure now.
func (r *run) stateAfterFailure(failedStep Step, err error) State {
	state := r.foundState
	state.Failure = &JobFailure{
		At: r.job.Check.Now().UTC(), From: r.runningBuild(), To: r.targetBuild(), Step: failedStep,
		Code: failureCodeOf(err), Error: err.Error(),
	}
	return state
}

// hasSwitched reports whether the current link already names the build the job switches to, so the switch stands.
func (r *run) hasSwitched() bool {
	name, err := r.layout.Named(Current)
	return err == nil && name == r.targetBuild()
}

// putPreviousBack points previous back at the build it named before the job, or deletes the link the job made.
func (r *run) putPreviousBack() error {
	previousName, _ := r.layout.Named(Previous)
	switch {
	case previousName != r.runningBuild():
		return nil
	case r.previousBuild == "":
		return os.Remove(filepath.Join(r.layout.Root, Previous))
	}
	return r.layout.Point(Previous, r.previousBuild)
}

// clearInterruptedJob deletes what an earlier job left half done before its switch ended, keeping the refused builds.
func (r *run) clearInterruptedJob() {
	if !r.hasInterruptedJob() {
		return
	}
	r.removeJobFiles(r.foundState.To)
	r.foundState = State{Refused: r.foundState.Refused}
}

// hasInterruptedJob reports whether the state names an earlier job that stopped before its switch ended.
func (r *run) hasInterruptedJob() bool {
	switch {
	case !version.Valid(r.foundState.To):
		return false
	case r.foundState.Step == StepSwitched:
		return r.foundState.From == r.runningBuild()
	}
	return slices.Contains(StepsBeforeSwitch, r.foundState.Step)
}

// removeJobFiles deletes what a job to name left, but no linked build or running version, and restores its old folder.
func (r *run) removeJobFiles(name string) {
	_ = os.Remove(r.layout.Download(name))
	_ = os.RemoveAll(r.layout.partialBuild(name))
	r.layout.restoreOldBuild(name)
	if !version.IsLinkedBuildName(name) && name != r.runningVersion() {
		_ = r.layout.deleteBuild(name)
	}
	partialDumps, _ := filepath.Glob(filepath.Join(r.layout.Backups(), "*"+backupSuffix+partialSuffix))
	for _, partialDump := range partialDumps {
		_ = os.Remove(partialDump)
	}
}
