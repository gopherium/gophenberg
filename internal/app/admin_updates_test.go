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
	serving, restart := context.WithCancelCause(t.Context())
	t.Cleanup(func() { restart(nil) })
	return &adminUpdates{
		job: updater.Job{Store: &heldSettings{values: map[string]string{}}}, env: settingsEnv(testkit.Getenv(nil)),
		serving: serving, restart: restart, logger: testLogger(io.Discard),
	}
}

func TestAdminUpdatesRefuseAStartOnceTheServeRunEnded(t *testing.T) {
	t.Parallel()

	updates := idleUpdates(t)
	if err := updates.ended(nil); err != nil {
		t.Fatalf("ended() = %v, want nil with no restart asked", err)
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
		if !updates.take() {
			t.Fatal("take() = false on a serve run with no update, want the update under way")
		}
		ended := make(chan error, 1)
		go func() { ended <- updates.ended(nil) }()
		synctest.Wait()

		select {
		case err := <-ended:
			t.Fatalf("ended() = %v while an update was under way, want it to wait for the update", err)
		default:
		}
		updates.free()
		if err := <-ended; err != nil {
			t.Errorf("ended() = %v once the update ended, want nil with no restart asked", err)
		}
	})
}

func TestAdminUpdatesRestartOnlyOnceTheSwitchStands(t *testing.T) {
	t.Parallel()

	stands := updater.SwitchedError{Release: "99.0.0", Err: errSettings}
	for name, tc := range map[string]struct {
		state   updater.State
		err     error
		restart string
	}{
		"a switch that ended":                       {state: updater.State{To: "99.0.0"}, restart: "99.0.0"},
		"a switch that stands though a step failed": {err: stands, restart: "99.0.0"},
		"a failure before the switch":               {err: errSettings},
	} {
		updates := idleUpdates(t)

		updates.settle(tc.state, tc.err)

		var restart restartError
		asked := errors.As(context.Cause(updates.serving), &restart)
		if asked != (tc.restart != "") || restart.release != tc.restart {
			t.Errorf("settle() after %s asked the restart %q (%t), want %q", name, restart.release, asked, tc.restart)
		}
	}
}

func TestAdminUpdatesEndTheServeRunWithTheRestartAnUpdateAsked(t *testing.T) {
	t.Parallel()

	updates := idleUpdates(t)
	served := errors.New("the server stopped")
	updates.restart(restartError{release: "99.0.0"})

	err := updates.ended(served)

	if !errors.Is(err, served) || !errors.As(err, &restartError{}) || exitCodeOf(err) != exitRestart {
		t.Errorf("ended() after a restart was asked = %v, want %v beside the restart and exit %d", err, served,
			exitRestart)
	}
}

func TestStartRejectionOfMarksWhatTheChecksRefusedAndLeavesTheRest(t *testing.T) {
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
		updates.byHandReason = byHandReason(sqlitePrefix + "/srv/site/site.db")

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
		if updates.busy {
			t.Error("start() on a SQLite site took the busy flag, want it left free")
		}
		assertEndWaitsForNoUpdate(t, updates)
	})
}

// assertEndWaitsForNoUpdate fails t unless the end of the serve run of updates returns with no update to wait for.
func assertEndWaitsForNoUpdate(t *testing.T, updates *adminUpdates) {
	t.Helper()
	endResult := make(chan error, 1)
	go func() { endResult <- updates.ended(nil) }()
	synctest.Wait()
	select {
	case err := <-endResult:
		if err != nil {
			t.Errorf("ended() = %v, want nil with no restart asked", err)
		}
	default:
		t.Error("ended() waits for an update, want it to return at once")
	}
}
