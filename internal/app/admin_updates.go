// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/updater"
)

// adminUpdates runs the updates administrators start from the admin, one at a time, on the context of the serve run.
type adminUpdates struct {
	job          updater.Job
	byHandReason updater.Reason
	env          gonsole.Env
	serving      context.Context
	restart      context.CancelCauseFunc
	logger       *slog.Logger
	mu           sync.Mutex
	busy         bool
	stopped      bool
	running      sync.WaitGroup
}

// sqliteSiteMessage is what the admin shows of a start on a site that keeps its data in a SQLite file.
const sqliteSiteMessage = "this site keeps its data in a SQLite file, so it updates by hand, as " +
	"https://docs.gophenberg.org/self-hosting/updates-and-backups/#updating-a-site-on-sqlite shows"

// start rejects a site that updates by hand, else runs the checks of the update asked for, then the rest on its own.
func (a *adminUpdates) start(ctx context.Context, request server.UpdateStart) error {
	if a.byHandReason != "" {
		return startRejection(a.byHandReason, sqliteSiteMessage)
	}
	if !a.take() {
		return updater.ErrUpdateRuns
	}
	updatePlan, err := a.plan(ctx, request)
	if err != nil {
		a.free()
		return err
	}
	go a.finish(updatePlan)
	return nil
}

// take marks an update under way, reporting false while one runs or once the serve run ended.
func (a *adminUpdates) take() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy || a.stopped {
		return false
	}
	a.busy = true
	a.running.Add(1)
	return true
}

// free marks that no update runs, so the end of the serve run stops waiting for it.
func (a *adminUpdates) free() {
	a.mu.Lock()
	a.busy = false
	a.mu.Unlock()
	a.running.Done()
}

// plan returns the update asked for once every check that needs no download passed, marking what a check refused.
func (a *adminUpdates) plan(ctx context.Context, request server.UpdateStart) (*updater.Planned, error) {
	job := a.job
	job.To, job.Retry = request.Version, request.Retry
	job, err := withTheme(ctx, a.env, job)
	if err != nil {
		return nil, err
	}
	updatePlan, err := job.Plan(ctx)
	return updatePlan, startRejectionOf(err)
}

// startRejectionOf returns err marked as a start the checks refused, with their reason, or as it is when none refused.
func startRejectionOf(err error) error {
	if !errors.Is(err, updater.ErrRefused) {
		return err
	}
	return startRejection(updater.ReasonOf(err), err.Error())
}

// startRejection returns the error that rejects a start for reason, with message saying why.
func startRejection(reason updater.Reason, message string) error {
	return content.Refuse(server.ErrUpdateRefused, string(reason), message, content.Details{"reason": message})
}

// finish runs the rest of the update planned on the serve run's context, ending the run once it switched builds.
func (a *adminUpdates) finish(planned *updater.Planned) {
	defer a.free()
	a.settle(planned.Apply(a.serving))
}

// settle ends the serve run to start the new build once the switch stands, logging a failure before it otherwise.
func (a *adminUpdates) settle(state updater.State, err error) {
	var stands updater.SwitchedError
	switch {
	case errors.As(err, &stands):
		a.logger.Warn("switched builds but a step after failed, so the server stops to start the new one", "to",
			stands.Release, "error", err)
		a.restart(restartError{release: stands.Release})
	case err != nil:
		a.logger.Warn("the update an administrator started failed", "error", err)
	default:
		a.logger.Info("switched builds, so the server stops to start the new one", "from", state.From, "to", state.To)
		a.restart(restartError{release: state.To})
	}
}

// ended waits for the update under way, then returns served with the restart an update that switched asks for.
func (a *adminUpdates) ended(served error) error {
	a.mu.Lock()
	a.stopped = true
	a.mu.Unlock()
	a.running.Wait()
	var restart restartError
	if errors.As(context.Cause(a.serving), &restart) {
		return errors.Join(served, restart)
	}
	return served
}
