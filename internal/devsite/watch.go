// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/internal/pluginmigrations"
	"github.com/gopherium/gophenberg/internal/seed"
	"github.com/gopherium/gophenberg/sdk"
)

// siteStart is one start of the site: its environment and the migration files of the plugin.
type siteStart struct {
	environ []string
	files   migrationFiles
}

// watch runs the site until ctx ends, building it each time the plugin's files change.
func (r *runner) watch(ctx context.Context) {
	for ctx.Err() == nil {
		r.files = sourceFilesIn(r.plugin.folder)
		if err := r.rebuild(ctx); err != nil && ctx.Err() == nil {
			r.reportFailure(err)
		}
		r.awaitChange(ctx)
	}
	r.stopSite()
}

// rebuild builds the site of the files as they are now and starts it in place of the old, unless a file changed since.
func (r *runner) rebuild(ctx context.Context) error {
	currentPlugin, err := readPlugin(r.plugin.folder)
	if err != nil {
		return err
	}
	if currentPlugin.manifest.ID != r.plugin.manifest.ID {
		return fmt.Errorf("%s: the id changed from %s to %s, so stop the command and start it again", manifestName,
			r.plugin.manifest.ID, currentPlugin.manifest.ID)
	}
	authorEnvironment, err := environmentOf(r.cfg.Environ, r.plugin.folder)
	if err != nil {
		return err
	}
	r.reportIgnoredParts(currentPlugin)
	if err := writeModule(r.site.path(moduleFolderName), r.source, currentPlugin); err != nil {
		return err
	}
	environ, files := r.siteEnviron(authorEnvironment), migrationFilesOf(r.plugin.folder, r.files)
	if err := r.buildSite(ctx, currentPlugin, environ); err != nil {
		return err
	}
	if r.changedFile() != "" {
		return nil
	}
	r.lastStart = siteStart{environ: environ, files: files}
	return r.restart(ctx)
}

// buildSite builds the program of the site of currentPlugin with environ and checks that it runs.
func (r *runner) buildSite(ctx context.Context, currentPlugin plugin, environ []string) error {
	output := r.site.outputOfBuild(currentPlugin, r.cfg.Stderr)
	defer output.flush()
	if err := r.site.build(ctx, r.site.toolchain(environ), output); err != nil {
		return err
	}
	return r.site.checkProgram(ctx, environ, r.options, output)
}

// changedFile returns a file of the plugin that differs from the last build, empty when none does.
func (r *runner) changedFile() string {
	return r.files.changedFile(sourceFilesIn(r.plugin.folder))
}

// reportIgnoredParts names the parts of currentPlugin the site leaves out, but those the last build left out too.
func (r *runner) reportIgnoredParts(currentPlugin plugin) {
	ignoredParts := currentPlugin.ignoredParts()
	for _, line := range ignoredParts {
		if !slices.Contains(r.ignoredParts, line) {
			r.say("%s", line)
		}
	}
	r.ignoredParts = ignoredParts
}

// restart starts the site of the last build in place of the one that runs, on the database its migration files need.
func (r *runner) restart(ctx context.Context) error {
	r.stopSite()
	if err := r.database.copyBeforeNewFiles(ctx, r.lastStart.files); err != nil {
		return err
	}
	if r.isMigrationFileGone() && r.database.hasCopyFor(r.lastStart.files) {
		return r.restartOnCopy(ctx)
	}
	return r.startSite(ctx)
}

// isMigrationFileGone reports whether the last migration file that ran is no longer among those of the last build.
func (r *runner) isMigrationFileGone() bool {
	return r.lastStart.files.areOlderThan(r.database.version)
}

// restartOnCopy starts the site again on the copy of its database.
func (r *runner) restartOnCopy(ctx context.Context) error {
	r.stopSite()
	replacedName, err := r.database.restoreCopy()
	if err != nil {
		return err
	}
	r.say("The migration files changed after they ran, so the site goes back to the database from before that. The "+
		"replaced one is kept as %s.", replacedName)
	return r.startSite(ctx)
}

// startSite starts the program of the site.
func (r *runner) startSite(ctx context.Context) error {
	command := r.site.command(context.WithoutCancel(ctx), r.lastStart.environ, r.site.path(programName), "serve")
	command.WaitDelay = r.options.stopLimit()
	process, err := startSite(command, r.plugin.manifest.ID, r.options, r.cfg.Stderr)
	r.process, r.startNoticeTimer = process, time.After(r.options.startNotice)
	return err
}

// stopSite stops the site that runs, if any does.
func (r *runner) stopSite() {
	if r.process.isRunning() && r.process.stop(r.options.stopLimit()) {
		r.warn("The site did not stop within %s, so it was killed. Do Start and Stop of the plugin return? "+
			"GOPHENBERG_DEV_STOP_GRACE gives them more time.", r.options.stopLimit())
	}
	r.clearProcess()
}

// clearProcess notes that no site runs, taking the report of a start nobody read yet.
func (r *runner) clearProcess() {
	select {
	case report := <-r.process.startReports:
		r.noteStart(report)
	default:
	}
	r.process, r.startNoticeTimer = &siteProcess{}, nil
}

// reportFailure tells the author why the site was not built or started again, and what runs now.
func (r *runner) reportFailure(err error) {
	state := "No site runs."
	if r.process.isRunning() {
		state = "The site still runs as it was."
	}
	r.warn("%v\n%s Save a file of the plugin to try again.", err, state)
}

// awaitChange returns once a file of the plugin differs from the last build or ctx ends, telling how the site does.
func (r *runner) awaitChange(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case report := <-r.process.startReports:
			r.handleStart(ctx, report)
		case <-r.process.done:
			r.warn("The site ended by itself: %v. Save a file of the plugin to start it again.",
				r.process.command.ProcessState)
			r.clearProcess()
		case <-r.startNoticeTimer:
			r.warn("The site does not answer yet. Does the plugin's Start return? Run a loop in a goroutine.")
		case <-time.After(r.options.watchInterval):
			if name := r.changedFile(); name != "" {
				r.say("%s changed, so the site is built again.", name)
				return
			}
		}
	}
}

// handleStart tells the author how the start of report went, or starts again on the copy when a file needs that.
func (r *runner) handleStart(ctx context.Context, report startReport) {
	r.startNoticeTimer = nil
	if hasChangedFile(report) && r.database.hasCopyFor(r.lastStart.files) {
		if err := r.restartOnCopy(ctx); err != nil {
			r.reportFailure(err)
		}
		return
	}
	r.noteStart(report)
	r.reportStart(report)
}

// noteStart notes that the copy of the database is outdated if the start of report ran all migration files.
func (r *runner) noteStart(report startReport) {
	if slices.Contains([]string{"", string(pluginkit.StepStart)}, report.pausedStep) {
		r.database.isCopyOutdated = true
	}
}

// hasChangedFile reports whether report is a pause for a migration file that changed after it ran.
func hasChangedFile(report startReport) bool {
	return report.pausedStep == string(pluginkit.StepMigrate) &&
		strings.Contains(report.reason, pluginmigrations.AppliedFilesChanged)
}

// reportStart tells the author where the site is and how its start went for the plugin.
func (r *runner) reportStart(report startReport) {
	if r.hasStarted {
		r.say("The site runs again at http://%s\n%s", r.options.address, r.pluginState(report))
		return
	}
	r.hasStarted = true
	r.say("The site runs at http://%s", r.options.address)
	r.say("The admin runs at http://%s/admin/, open it in Chrome, Edge or Firefox", r.options.address)
	r.say("Sign in as %s with %s. %s, %s and %s have the same password", seed.AdminEmail, seed.AdminPassword,
		seed.EditorEmail, seed.AuthorEmail, seed.MemberEmail)
	r.say("The files of the site are in %s", r.site.folder)
	r.say("%s", r.pluginState(report))
	r.say("Save a file of the plugin and the site starts again with it. Press Ctrl+C to stop.")
}

// pluginState returns how the start of report went for the plugin, in words.
func (r *runner) pluginState(report startReport) string {
	id := r.plugin.manifest.ID
	state := fmt.Sprintf("The plugin %s is paused at the step %s: %s", id, report.pausedStep, report.reason)
	if report.pausedStep == "" {
		state = fmt.Sprintf("The plugin %s is active. Its routes start with http://%s%s%s/", id, r.options.address,
			sdk.PluginRoutesPrefix, id)
	}
	switch {
	case hasChangedFile(report):
		state += "\nUndo the change, or start with a new site: gophenberg dev -reset"
	case r.isMigrationFileGone():
		state += "\nA migration file that ran is gone, so the site runs no other one. Put it back, or start with a " +
			"new site: gophenberg dev -reset"
	}
	return state
}
