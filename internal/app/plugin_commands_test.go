// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// signalLimit is how long a test waits for a signal this process sends itself.
const signalLimit = 10 * time.Second

func TestAHangupEndsAPluginCommandUnlessTheProcessIgnoresHangups(t *testing.T) {
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	defer signal.Stop(hangups)
	ctx, stop := untilHangup(t.Context())
	defer stop()
	thisProcess, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatalf("finding this process: %v", err)
	}

	if err := thisProcess.Signal(syscall.SIGHUP); err != nil {
		t.Fatalf("sending the hangup: %v", err)
	}

	select {
	case <-ctx.Done():
	case <-time.After(signalLimit):
		t.Errorf("the context still runs %v after a hangup, want it ended", signalLimit)
	}
	signal.Ignore(syscall.SIGHUP)
	defer signal.Reset(syscall.SIGHUP)
	if ctx, stop := untilHangup(t.Context()); ctx != t.Context() {
		t.Error("a process that ignores hangups watches for one, want its context as it was")
	} else {
		stop()
	}
}

func TestAnErrorOfAPluginCommandSaysWhatAPersonCanRunNext(t *testing.T) {
	t.Parallel()

	linkErr := errors.New("the link failed")
	blockedErr := errors.Join(updater.ErrBuildBlocked, updater.ErrRefused)
	const (
		retryHint      = ", run plugin:update forms -retry for that"
		oneByOneHint   = ", and plugin:update <id> updates one plugin at a time"
		stoppedMessage = "this command was stopped before the switch, so the site runs as before and the same command " +
			"can run again: "
	)
	for name, tc := range map[string]struct {
		err         error
		pluginCount int
		isStopped   bool
		want        string
	}{
		"a switch that stands although the command was stopped": {
			err: updater.SwitchedError{BuildName: "0.21.0", Err: linkErr}, pluginCount: 2, isStopped: true,
			want: updater.SwitchedError{BuildName: "0.21.0", Err: linkErr}.Error(),
		},
		"a blocked build": {err: blockedErr, pluginCount: 1, want: blockedErr.Error() + retryHint},
		"a blocked build of several updates": {
			err: blockedErr, pluginCount: 2, want: blockedErr.Error() + retryHint + oneByOneHint,
		},
		"a failed link":                     {err: linkErr, pluginCount: 1, want: linkErr.Error()},
		"a failed link of several updates":  {err: linkErr, pluginCount: 2, want: linkErr.Error() + oneByOneHint},
		"a rejected job of several updates": {err: updater.ErrRefused, pluginCount: 2, want: updater.ErrRefused.Error()},
		"a stopped link": {
			err: linkErr, pluginCount: 1, isStopped: true, want: stoppedMessage + linkErr.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.isStopped {
				cancel()
			}
			command := pluginChangeCommand{Command: gonsole.Command{Name: "plugin:update"}}

			err := command.errorWithHint(ctx, tc.err, []string{"forms"}, tc.pluginCount)

			if err.Error() != tc.want || !errors.Is(err, tc.err) {
				t.Errorf("errorWithHint() = %v, want %s", err, tc.want)
			}
		})
	}
}

func TestPluginCommandsNameASettingTheyCannotUse(t *testing.T) {
	t.Parallel()

	for line, setting := range map[string]string{
		"plugin:install events": "GOPHENBERG_PLUGIN_LIST_CAP_MB",
		"plugin:remove events":  "GOPHENBERG_UPDATE_ATTEMPTS",
		"plugin:list":           "GOPHENBERG_UPDATE_ATTEMPTS",
		"check":                 "GOPHENBERG_PLUGIN_LINK_MEMORY_MB",
	} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			env := map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL, setting: "many"}

			got := testkit.Run(t, Program(testkit.Getenv(env), noPlugins), "", strings.Fields(line)...)

			wantAnswer(t, got, gonsole.ExitFailed, setting+": ")
		})
	}
}

func TestPluginCommandsSayThatTheIndexOfTheProgramIsNoJSON(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL})
	for _, line := range []string{"plugin:install events", "plugin:list"} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()

			got := testkit.Run(t, ProgramWithIndex(env, noPlugins, []byte("feed")), "", strings.Fields(line)...)

			wantAnswer(t, got, gonsole.ExitFailed, "reading the plugin manifest index")
		})
	}
}

// pluginListResult returns what the command line of a program with feed answers to plugin:list with args under env.
func pluginListResult(t *testing.T, env map[string]string, args ...string) testkit.Result {
	t.Helper()
	index := indexOver(t, wire.Manifest{ID: "feed", Name: "Feed", Version: "0.0.1", Description: "Serves the feed."})
	return testkit.Run(t, ProgramWithIndex(testkit.Getenv(env), noPlugins, index), "",
		append([]string{"plugin:list"}, args...)...)
}

// migratedDatabase returns the address of a new database with the schema of this version.
func migratedDatabase(t *testing.T) string {
	t.Helper()
	address := emptyDatabaseURL(t)
	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": address})
	if got := testkit.Run(t, Program(env, noPlugins), "", "migrate"); got.Code != gonsole.ExitDone {
		t.Fatalf("migrate = %d with stderr %q, want 0", got.Code, got.Stderr)
	}
	return address
}

func TestPluginListAnswersOneDocument(t *testing.T) {
	t.Parallel()

	got := pluginListResult(t, map[string]string{"GOPHENBERG_DATABASE_URL": migratedDatabase(t)}, "-json")

	var document map[string][]map[string]any
	err := json.Unmarshal([]byte(got.Stdout), &document)
	want := map[string][]map[string]any{"plugins": {{
		"id": "feed", "name": "Feed", "description": "Serves the feed.", "version": "0.0.1",
		"status": string(pluginkit.PluginActive), "paused_step": "", "paused_reason": "", "has_settings": false,
		"built_in": true,
	}}}
	if got.Code != gonsole.ExitDone || err != nil || !reflect.DeepEqual(document, want) {
		t.Errorf("plugin:list -json = %d, %q, %q (%v), want 0 and %v", got.Code, got.Stdout, got.Stderr, err, want)
	}
}

func TestPluginListReportsWhatItCannotRead(t *testing.T) {
	t.Parallel()

	rootWithBadState := t.TempDir()
	stateFile := updater.Layout{Root: rootWithBadState}.StateFile()
	err := errors.Join(os.MkdirAll(filepath.Dir(stateFile), 0o755), os.WriteFile(stateFile, []byte("switched"), 0o644))
	if err != nil {
		t.Fatalf("writing the state file: %v", err)
	}
	for name, tc := range map[string]struct {
		env  map[string]string
		text string
	}{
		"a database with no schema": {
			env:  map[string]string{"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t)},
			text: "postgres: reading the plugin records",
		},
		"an address that sizes the pool": {
			env:  map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL + "&pool_max_conns=4"},
			text: "remove pool_max_conns from the address",
		},
		"a state file that is no JSON": {
			env: map[string]string{
				"GOPHENBERG_DATABASE_URL": migratedDatabase(t), installRootSetting: rootWithBadState,
			},
			text: "updater: read the update state",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			wantAnswer(t, pluginListResult(t, tc.env), gonsole.ExitFailed, tc.text)
		})
	}
}

func TestPluginListTextNamesASwitchOfPluginsThatIsNotKept(t *testing.T) {
	t.Parallel()

	linkedName := buildNameOf("events")
	waitingLine := fmt.Sprintf("last update: from %s to %s, waits for the new build to start and pass its start check\n",
		version.Version(), linkedName)
	const noPluginsLine = "this site has no plugins\n"
	for name, tc := range map[string]struct {
		lastUpdate updater.State
		want       string
	}{
		"no update yet": {want: noPluginsLine},
		"a switch to a linked build that waits for its start": {
			lastUpdate: updater.State{Step: updater.StepSwitched, From: version.Version(), To: linkedName},
			want:       noPluginsLine + waitingLine,
		},
		"a switch from a linked build that was taken back": {
			lastUpdate: updater.State{Step: updater.StepRolledBack, From: linkedName, To: version.Version()},
			want: noPluginsLine + "last update: from " + linkedName + " to " + version.Version() +
				", taken back, so current names the build before it again\n",
		},
		"a switch to a linked build that is kept": {
			lastUpdate: updater.State{Step: updater.StepCommitted, From: version.Version(), To: linkedName},
			want:       noPluginsLine,
		},
		"an update of the core that waits for its start": {
			lastUpdate: updater.State{Step: updater.StepSwitched, From: "0.18.0", To: version.Version()},
			want:       noPluginsLine,
		},
	} {
		if got := pluginListText(nil, tc.lastUpdate); got != tc.want {
			t.Errorf("pluginListText() after %s = %q, want %q", name, got, tc.want)
		}
	}
}
