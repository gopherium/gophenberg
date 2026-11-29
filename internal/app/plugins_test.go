// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/framework/dbkit"
	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/sdk"
)

var (
	_ sdk.Migrator        = (*keeper)(nil)
	_ pluginkit.Seeder    = (*keeper)(nil)
	_ sdk.CommandProvider = (*keeper)(nil)
)

// keeper is a plugin that notes what the host asks of it and offers one command showing what it was handed.
type keeper struct {
	deps     sdk.Deps
	holdStop bool
	mu       sync.Mutex
	asked    []string
}

// ID returns the plugin's identifier.
func (k *keeper) ID() string {
	return "keeper"
}

// Start notes the start.
func (k *keeper) Start(context.Context) error {
	k.note("start")
	return nil
}

// Stop notes the stop, holding until ctx ends when the plugin holds its stops.
func (k *keeper) Stop(ctx context.Context) error {
	k.note("stop")
	if k.holdStop {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

// Migrate notes the migration.
func (k *keeper) Migrate(context.Context) error {
	k.note("migrate")
	return nil
}

// Seed notes the seeding.
func (k *keeper) Seed(context.Context) error {
	k.note("seed")
	return nil
}

// Commands returns the command printing the database address and whether a content reader was handed.
func (k *keeper) Commands() []sdk.Command {
	return []sdk.Command{{
		Name:    "keeper:show",
		Summary: "show what the plugin was handed",
		Run: func(_ context.Context, call sdk.Call) error {
			_, err := fmt.Fprintf(call.Stdout, "%s %t\n", k.deps.DatabaseURL, k.deps.Content != nil)
			return err
		},
	}}
}

// note records one thing the host asked.
func (k *keeper) note(step string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.asked = append(k.asked, step)
}

// steps returns what the host asked, in order.
func (k *keeper) steps() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.asked)
}

// keeping returns a registration answering k over the Deps it is handed.
func keeping(k *keeper) registrations {
	return listedAs("keeper", func(deps sdk.Deps) (sdk.Plugin, error) {
		k.deps = deps
		return k, nil
	})
}

func TestThePluginLoaderNamesWhatItCannotRead(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		env          map[string]string
		isDescribing bool
		wantInError  string
	}{
		"a stop grace that is not a duration": {
			map[string]string{"GOPHENBERG_SHUTDOWN_STOP_GRACE": "soon"}, true, "GOPHENBERG_SHUTDOWN_STOP_GRACE",
		},
		"a field depth past the most allowed": {
			map[string]string{"GOPHENBERG_FIELD_DEPTH": "1001"}, true, "GOPHENBERG_FIELD_DEPTH",
		},
		"no database address outside describe mode": {map[string]string{}, false, "GOPHENBERG_DATABASE_URL"},
		"a database address it cannot parse": {
			map[string]string{"GOPHENBERG_DATABASE_URL": "not a url \x00"}, false,
			"GOPHENBERG_DATABASE_URL: " + dbkit.ErrAddress.Error(),
		},
	}
	for testName, testCase := range tests {
		t.Run(testName, func(t *testing.T) {
			t.Parallel()

			call := gonsole.Call{Env: settingsEnv(testkit.Getenv(testCase.env)), Describe: testCase.isDescribing}

			_, err := pluginLoaderOf(binary{plugins: noPlugins}, goncierge.New(), &siteStoresHolder{})(t.Context(), call)

			if err == nil || !strings.Contains(err.Error(), testCase.wantInError) {
				t.Errorf("pluginLoaderOf() error = %v, want %s named", err, testCase.wantInError)
			}
		})
	}
}

func TestThePluginLoaderStopsOnAManifestIndexItCannotRead(t *testing.T) {
	t.Parallel()

	call := gonsole.Call{Env: settingsEnv(testkit.Getenv(nil)), Describe: true}
	binaryWithUnreadableIndex := binary{plugins: keeping(&keeper{}), index: []byte(`{"id": "keeper"`)}

	_, err := pluginLoaderOf(binaryWithUnreadableIndex, goncierge.New(), &siteStoresHolder{})(t.Context(), call)

	if err == nil || !strings.Contains(err.Error(), "reading the plugin manifest index") {
		t.Errorf("pluginLoaderOf() error = %v, want the index named", err)
	}
}

func TestListShowsAPluginWhoseSettingsAreRejectedUnderNotLoaded(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":         unreachableDatabaseURL,
		"GOPHENBERG_PLUGIN_KEEPER__ITEMS": "banana",
	})

	got := testkit.Run(t, ProgramWithIndex(env, keeping(&keeper{}), itemsIndex(t, "keeper")), "", "list")

	want := "\nNot loaded:\n  pluginkit: keeper register: GOPHENBERG_PLUGIN_KEEPER__ITEMS: must be a whole number, got " +
		`"banana"` + "\n"
	if got.Code != gonsole.ExitDone || !strings.Contains(got.Stdout, want) {
		t.Errorf("list = %d, stdout %q, want 0 and the keeper plugin under Not loaded", got.Code, got.Stdout)
	}
	if strings.Contains(got.Stdout, "keeper:show") {
		t.Errorf("list = %q, want none of the commands of the keeper plugin", got.Stdout)
	}
}

func TestACommandLogsAPluginMisreadToItsStandardError(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL})
	plugins := listedAs("keeper", func(deps sdk.Deps) (sdk.Plugin, error) {
		deps.Settings.Count("pages")
		return &keeper{deps: deps}, nil
	})

	got := testkit.Run(t, ProgramWithIndex(env, plugins, itemsIndex(t, "keeper")), "", "check")

	line := `level=ERROR msg="plugin read an undeclared setting" plugin=keeper key=pages`
	if got.Code != gonsole.ExitDone || !strings.Contains(got.Stderr, line) {
		t.Errorf("check = %d with stderr %q, want 0 and %q", got.Code, got.Stderr, line)
	}
}

func TestSeedYesAppliesAPluginSchemaAndStopsIt(t *testing.T) {
	t.Parallel()

	k := &keeper{}
	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": emptyDatabaseURL(t)})

	got := testkit.Run(t, Program(env, keeping(k)), "", "seed", "-yes")

	if got.Code != gonsole.ExitDone {
		t.Fatalf("seed -yes = %d with stderr %q, want 0", got.Code, got.Stderr)
	}
	if want := []string{"migrate", "seed", "stop"}; !slices.Equal(k.steps(), want) {
		t.Errorf("the plugin was asked %v, want %v", k.steps(), want)
	}
}

func TestAPluginCommandSeesTheDepsOfTheSite(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL})

	got := testkit.Run(t, Program(env, keeping(&keeper{})), "", "keeper:show")

	if want := unreachableDatabaseURL + " true\n"; got.Code != gonsole.ExitDone || got.Stdout != want {
		t.Errorf("keeper:show = %d, stdout %q, stderr %q, want 0 and %q", got.Code, got.Stdout, got.Stderr, want)
	}
}

func TestReleaseEndsWithinTheStopGrace(t *testing.T) {
	t.Parallel()

	k := &keeper{holdStop: true}
	call := gonsole.Call{Env: settingsEnv(testkit.Getenv(map[string]string{
		"GOPHENBERG_SHUTDOWN_STOP_GRACE": "100ms",
	})), Describe: true}
	loadedPlugins, err := pluginLoaderOf(
		binary{plugins: keeping(k)}, goncierge.New(), &siteStoresHolder{},
	)(t.Context(), call)
	if err != nil {
		t.Fatalf("pluginLoaderOf() error = %v, want nil", err)
	}
	releaseStart := time.Now()

	err = loadedPlugins.Release(t.Context())

	if releaseDuration := time.Since(releaseStart); err == nil || releaseDuration > time.Second {
		t.Errorf("Release() = %v after %v, want it to give up within the grace", err, releaseDuration)
	}
}
