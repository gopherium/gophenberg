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
	job              updater.Job
	byHandReason     updater.Reason
	env              gonsole.Env
	serveCtx         context.Context
	restart          context.CancelCauseFunc
	logger           *slog.Logger
	mu               sync.Mutex
	isUpdateRunning  bool
	hasServeRunEnded bool
	updatesUnderWay  sync.WaitGroup
}

// sqliteSiteMessage is what the admin shows of a start on a site that keeps its data in a SQLite file.
const sqliteSiteMessage = "this site keeps its data in a SQLite file, so it updates by hand, as " +
	"https://docs.gophenberg.org/self-hosting/updates-and-backups/#updating-a-site-on-sqlite shows"

// start rejects a site that updates by hand, else runs the checks of the update asked for, then the rest on its own.
func (a *adminUpdates) start(ctx context.Context, request server.UpdateStart) error {
	if a.byHandReason != "" {
		return startRejection(a.byHandReason, sqliteSiteMessage)
	}
	if !a.tryMarkUpdateRunning() {
		return updater.ErrUpdateRuns
	}
	updatePlan, err := a.plan(ctx, request)
	if err != nil {
		a.markUpdateDone()
		return err
	}
	go a.finish(updatePlan)
	return nil
}

// tryMarkUpdateRunning reports whether it marked an update under way, false while one runs or once the serve run ended.
func (a *adminUpdates) tryMarkUpdateRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.isUpdateRunning || a.hasServeRunEnded {
		return false
	}
	a.isUpdateRunning = true
	a.updatesUnderWay.Add(1)
	return true
}

// updating reports whether an update runs now, from its start until the server stops for its switch, false on none.
func (a *adminUpdates) updating() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.isUpdateRunning
}

// markUpdateDone marks that no update runs, so the end of the serve run stops waiting for it.
func (a *adminUpdates) markUpdateDone() {
	a.mu.Lock()
	a.isUpdateRunning = false
	a.mu.Unlock()
	a.updatesUnderWay.Done()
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

// startRejectionOf returns err marked as a start the checks rejected, with the reason, or as it is when none rejected.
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

// finish runs the rest of updatePlan on the serve run's context, ending the run once it switched builds.
func (a *adminUpdates) finish(updatePlan *updater.Planned) {
	defer a.markUpdateDone()
	a.settle(updatePlan.Apply(a.serveCtx))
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

// endServeRun waits for the update under way, then returns serveErr with the restart an update that switched asks for.
func (a *adminUpdates) endServeRun(serveErr error) error {
	a.mu.Lock()
	a.hasServeRunEnded = true
	a.mu.Unlock()
	a.updatesUnderWay.Wait()
	var restartErr restartError
	if errors.As(context.Cause(a.serveCtx), &restartErr) {
		return errors.Join(serveErr, restartErr)
	}
	return serveErr
}
