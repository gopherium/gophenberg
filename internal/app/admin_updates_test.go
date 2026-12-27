// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/content"
	"github.com/gopherium/gophenberg/internal/server"
	"github.com/gopherium/gophenberg/internal/updater"
)

// startRequest is the start of an update every runner test asks for.
var startRequest = server.UpdateStart{Version: "99.0.0"}

// idleUpdates returns a runner of the updates administrators start that runs none yet, on a serve run of its own.
func idleUpdates(t *testing.T) *adminUpdates {
	t.Helper()
	serveCtx, restart := context.WithCancelCause(t.Context())
	t.Cleanup(func() { restart(nil) })
	return &adminUpdates{
		job: updater.Job{Store: &heldSettings{values: map[string]string{}}}, env: settingsEnv(testkit.Getenv(nil)),
		serveCtx: serveCtx, restart: restart, logger: testLogger(io.Discard),
	}
}

func TestUpdatesFromTheAdminRunAsTheBuildThatServesTheSite(t *testing.T) {
	t.Parallel()

	handle, err := openPostgres(settingsEnv(testkit.Getenv(nil)), unreachableDatabaseURL)
	if err != nil {
		t.Fatalf("opening the pool: %v", err)
	}
	defer func() { _ = handle.Close() }()
	linkedBoot := boot{siteStores: site{pgHandle: handle}, stamp: linkedStamp, buildName: buildNameOf("events")}

	job := linkedBoot.updatesFromAdmin(t.Context(), func(error) {}, settingsEnv(testkit.Getenv(nil))).job

	if job.Stamp != linkedBoot.stamp || job.RunningBuild != linkedBoot.buildName {
		t.Errorf("updatesFromAdmin() runs its job as %s with the stamp %q, want %s with %q", job.RunningBuild, job.Stamp,
			linkedBoot.buildName, linkedBoot.stamp)
	}
}

func TestAdminUpdatesRejectAStartOnceTheServeRunEnded(t *testing.T) {
	t.Parallel()

	updates := idleUpdates(t)
	if err := updates.endServeRun(nil); err != nil {
		t.Fatalf("endServeRun() = %v, want nil with no restart asked", err)
	}

	err := updates.start(t.Context(), startRequest)

	if !errors.Is(err, updater.ErrUpdateRuns) {
		t.Errorf("start() once the serve run ended = %v, want %v", err, updater.ErrUpdateRuns)
	}
}

func TestAdminUpdatesReportASettingStoreTheyCannotReadAsItIs(t *testing.T) {
	t.Parallel()

	updates := idleUpdates(t)
	updates.job.Store = &unreadSettings{}

	for range 2 {
		err := updates.start(t.Context(), startRequest)

		if !errors.Is(err, errSettings) || errors.Is(err, server.ErrUpdateRefused) {
			t.Errorf("start() over a store it cannot read = %v, want %v and no start the checks refused", err,
				errSettings)
		}
	}
}

func TestAdminUpdatesEndTheServeRunOnlyOnceTheUpdateUnderWayEnded(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		updates := idleUpdates(t)
		if !updates.tryMarkUpdateRunning() {
			t.Fatal("tryMarkUpdateRunning() = false on a serve run with no update, want the update under way")
		}
		endResult := make(chan error, 1)
		go func() { endResult <- updates.endServeRun(nil) }()
		synctest.Wait()

		select {
		case err := <-endResult:
			t.Fatalf("endServeRun() = %v while an update was under way, want it to wait for the update", err)
		default:
		}
		updates.markUpdateDone()
		if err := <-endResult; err != nil {
			t.Errorf("endServeRun() = %v once the update ended, want nil with no restart asked", err)
		}
	})
}

func TestAdminUpdatesSayAnUpdateRunsFromItsStartUntilItEnds(t *testing.T) {
	t.Parallel()

	updates := idleUpdates(t)
	if updates.isRunning() {
		t.Error("isRunning() before any start = true, want false")
	}
	if !updates.tryMarkUpdateRunning() {
		t.Fatal("tryMarkUpdateRunning() = false on a serve run with no update, want the update under way")
	}
	if !updates.isRunning() {
		t.Error("isRunning() while an update runs = false, want true")
	}
	updates.markUpdateDone()
	if updates.isRunning() {
		t.Error("isRunning() once the update ended = true, want false")
	}
}

func TestAdminUpdatesRestartOnlyOnceTheSwitchStands(t *testing.T) {
	t.Parallel()

	switchErr := updater.SwitchedError{BuildName: "99.0.0", Err: errSettings}
	for name, testCase := range map[string]struct {
		state updater.State
		err   error
		want  string
	}{
		"a switch that ended":                       {state: updater.State{To: "99.0.0"}, want: "99.0.0"},
		"a switch that stands though a step failed": {err: switchErr, want: "99.0.0"},
		"a failure before the switch":               {err: errSettings},
	} {
		updates := idleUpdates(t)

		updates.settle(testCase.state, testCase.err)

		var restart restartError
		isRestartAsked := errors.As(context.Cause(updates.serveCtx), &restart)
		if isRestartAsked != (testCase.want != "") || restart.buildName != testCase.want {
			t.Errorf("settle() after %s asked the restart %q (%t), want %q", name, restart.buildName, isRestartAsked,
				testCase.want)
		}
	}
}

func TestAdminUpdatesEndTheServeRunWithTheRestartAnUpdateAsked(t *testing.T) {
	t.Parallel()

	updates := idleUpdates(t)
	serveErr := errors.New("the server stopped")
	updates.restart(restartError{buildName: "99.0.0"})

	err := updates.endServeRun(serveErr)

	if !errors.Is(err, serveErr) || !errors.As(err, &restartError{}) || exitCodeOf(err) != exitRestart {
		t.Errorf("endServeRun() after a restart was asked = %v, want %v beside the restart and exit %d", err,
			serveErr, exitRestart)
	}
}

func TestStartRejectionOfMarksWhatTheChecksRejectedAndLeavesTheRest(t *testing.T) {
	t.Parallel()

	checkErr := errors.Join(errors.New("updater: the update to Gophenberg 99.0.0 waits for its first start"),
		updater.ErrRefused)
	updateRunsErr := errors.Join(errors.New("take it"), updater.ErrUpdateRuns)
	connectErr := errors.New("updater: read the database server: failed to connect to host=db.example.com user=site")

	if err := startRejectionOf(checkErr); !errors.Is(err, server.ErrUpdateRefused) || err.Error() != checkErr.Error() {
		t.Errorf("startRejectionOf(%v) = %v, want it marked as refused with the same reason", checkErr, err)
	}
	if details, _ := content.DetailsOf(startRejectionOf(checkErr)); details["reason"] != checkErr.Error() {
		t.Errorf("startRejectionOf(%v) holds %v, want the reason the admin is shown", checkErr, details)
	}
	for _, otherErr := range []error{updateRunsErr, connectErr} {
		if err := startRejectionOf(otherErr); err != otherErr {
			t.Errorf("startRejectionOf(%v) = %v, want it as it is", otherErr, err)
		}
	}
	if err := startRejectionOf(nil); err != nil {
		t.Errorf("startRejectionOf(nil) = %v, want nil", err)
	}
}

func TestAStartOnASQLiteSiteAnswersItUpdatesByHand(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		updates := idleUpdates(t)
		updates.byHandReason = byHandReasonOf(sqlitePrefix + "/srv/site/site.db")

		for range 2 {
			err := updates.start(t.Context(), startRequest)

			code, _ := content.CodeOf(err)
			details, _ := content.DetailsOf(err)
			if !errors.Is(err, server.ErrUpdateRefused) || code != string(updater.SQLiteSite) ||
				details["reason"] != err.Error() || !strings.Contains(err.Error(), "#updating-a-site-on-sqlite") {
				t.Errorf("start() on a SQLite site = %v, code %q, details %v, want it rejected as %s with the steps",
					err, code, details, updater.SQLiteSite)
			}
		}
		if updates.isUpdateRunning {
			t.Error("start() on a SQLite site marked an update running, want none marked")
		}
		assertEndWaitsForNoUpdate(t, updates)
	})
}

// assertEndWaitsForNoUpdate fails t unless the end of the serve run of updates returns with no update to wait for.
func assertEndWaitsForNoUpdate(t *testing.T, updates *adminUpdates) {
	t.Helper()
	endResult := make(chan error, 1)
	go func() { endResult <- updates.endServeRun(nil) }()
	synctest.Wait()
	select {
	case err := <-endResult:
		if err != nil {
			t.Errorf("endServeRun() = %v, want nil with no restart asked", err)
		}
	default:
		t.Error("endServeRun() waits for an update, want it to return at once")
	}
}
