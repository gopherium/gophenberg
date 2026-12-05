// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// errAlreadyStarted is the error of a fixture whose second Start fails.
var errAlreadyStarted = errors.New("already started")

// errNoMailKey is the error of a fixture whose Register rejects an empty mail key.
var errNoMailKey = errors.New("no mail key")

// errNothingToClose is the error of a fixture whose Stop fails when it never started.
var errNothingToClose = errors.New("nothing to close")

func TestARegisterThatBreaksItsPromiseIsAFindingUnderRegister(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		register RegisterFunc
		problem  string
	}{
		{"an error", func(sdk.Deps) (sdk.Plugin, error) { return nil, errNoDatabase },
			"Register answered the error: no database"},
		{"another id", (&fixtures{id: "news"}).register,
			`Register answered a plugin that calls itself "news", not "events"`},
		{"no plugin", func(sdk.Deps) (sdk.Plugin, error) { return nil, nil }, "Register answered no plugin"},
		{"a panic", func(sdk.Deps) (sdk.Plugin, error) { panic("no settings") }, "Register panicked: no settings"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			assertProblems(t, Findings(eventsDir, testCase.register), "register", testCase.problem)
		})
	}
}

func TestARegisterFindingCarriesTheFixPluginkitGivesIt(t *testing.T) {
	t.Parallel()

	findings := Findings(eventsDir, (&fixtures{id: "news"}).register)

	want := []Finding{{
		Rule:    "register",
		Problem: `Register answered a plugin that calls itself "news", not "events"`,
		Fix:     `Make ID return "events", the id in plugin.json.`,
	}}
	if !slices.Equal(findings, want) {
		t.Errorf("Findings(a plugin with another id) = %v, want %v", findings, want)
	}
}

func TestARegisterSlowerThanTheStepBudgetIsAFindingUnderRegisterTime(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "50ms")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	slowRegisterFixtures := events(pluginFaults{})

	findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		<-release
		return slowRegisterFixtures.register(deps)
	})

	assertProblems(t, findings, "register-time", "Register did not return within 50ms")
}

func TestTheKitLendsEachSettingAtTheValueItsVariableHoldsAsTheSiteDoes(t *testing.T) {
	t.Setenv("GOPHENBERG_PLUGIN_EVENTS__MAIL_KEY", "mail-key-of-maria-perez")
	t.Setenv("GOPHENBERG_PLUGIN_EVENTS__SEATS", "12")

	findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		if deps.Settings.Secret("mail_key") == "" {
			return nil, errNoMailKey
		}
		return events(pluginFaults{start: func(plugin *fixturePlugin, _ context.Context) error {
			if seats := plugin.deps.Settings.Count("seats"); seats != 12 {
				return fmt.Errorf("seats = %d, want 12", seats)
			}
			return nil
		}}).register(deps)
	})

	if len(findings) != 0 {
		t.Errorf("Findings(a plugin that needs the variables set) = %v, want none", findings)
	}
}

func TestAVariableItsSettingRejectsIsTheErrorRegisterAnswersAsOnTheSite(t *testing.T) {
	t.Setenv("GOPHENBERG_PLUGIN_EVENTS__SEATS", "banana")
	reader, _ := newSettings(eventsManifest(t))
	rejection := reader.resolve(map[string]string{"GOPHENBERG_PLUGIN_EVENTS__SEATS": "banana"})
	var isRegistered atomic.Bool

	findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		isRegistered.Store(true)
		return events(pluginFaults{}).register(deps)
	})

	if rejection == nil {
		t.Fatal("the seats setting took the value banana, want it rejected")
	}
	assertProblems(t, findings, "register", "Register answered the error: "+rejection.Error())
	if isRegistered.Load() {
		t.Error("the kit called Register, want the site's rejection in its place")
	}
}

func TestAStartOrStopThatBreaksItsPromiseIsAFindingUnderItsRule(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		faults  pluginFaults
		rule    string
		problem string
	}{
		{"Routes answers no handler", pluginFaults{routes: func() http.Handler { return nil }},
			"routes-before-start", "Routes before Start answered no handler"},
		{"Stop fails before any Start", pluginFaults{stop: func(plugin *fixturePlugin) error {
			if plugin.startCount == 0 {
				return errNothingToClose
			}
			return nil
		}}, "stop-without-start", "Stop before any Start answered the error: nothing to close"},
		{"the second Start fails", pluginFaults{start: func(plugin *fixturePlugin, _ context.Context) error {
			if plugin.startCount > 1 {
				return errAlreadyStarted
			}
			return nil
		}}, "start-stop-again", "the second Start answered the error: already started"},
		{"the second Stop after one Start panics", pluginFaults{stop: func(plugin *fixturePlugin) error {
			if plugin.startCount == 1 && plugin.stopCount == 2 {
				panic("already closed")
			}
			return nil
		}}, "stop-twice", "the second of two Stops panicked: already closed"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := Findings(eventsDir, events(testCase.faults).register)

			assertProblems(t, findings, testCase.rule, testCase.problem)
		})
	}
}

func TestARegisterThatUsesTheShareOrTheAccountsIsAFindingUnderRegisterOpensNothing(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		use     func(ctx context.Context, deps sdk.Deps)
		problem string
	}{
		{"a statement", func(ctx context.Context, deps sdk.Deps) { _, _ = deps.DB.Exec(ctx, "DELETE FROM events") },
			"Register ran a statement on the database share before Start"},
		{"a transaction", func(ctx context.Context, deps sdk.Deps) { _, _ = deps.DB.Begin(ctx) },
			"Register ran a statement on the database share before Start"},
		{"a read of the accounts", func(ctx context.Context, deps sdk.Deps) { _, _ = deps.Accounts.People(ctx, nil, 64) },
			"Register read the accounts before Start"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			plugins := events(pluginFaults{})

			findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
				testCase.use(t.Context(), deps)
				return plugins.register(deps)
			})

			assertProblems(t, findings, "register-opens-nothing", testCase.problem)
			want := "Keep Register to building the plugin, and run statements and read accounts from Start on."
			if len(findings) == 1 && findings[0].Fix != want {
				t.Errorf("the fix is %q, want %q", findings[0].Fix, want)
			}
		})
	}
}

func TestARegisterThatUsesTheShareAndTheAccountsGivesBothFindingsOnce(t *testing.T) {
	t.Parallel()

	plugins := events(pluginFaults{})

	findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		_, _ = deps.Accounts.People(t.Context(), nil, 64)
		_, _ = deps.DB.Exec(t.Context(), "DELETE FROM events")
		return plugins.register(deps)
	})

	assertProblems(t, findings, "register-opens-nothing",
		"Register ran a statement on the database share before Start", "Register read the accounts before Start")
}

func TestAStartThatUsesTheShareAndTheAccountsGivesNoFinding(t *testing.T) {
	t.Parallel()

	findings := Findings(eventsDir, events(pluginFaults{start: func(plugin *fixturePlugin, ctx context.Context) error {
		if _, err := plugin.deps.DB.Exec(ctx, "DELETE FROM events"); err != nil {
			return err
		}
		_, err := plugin.deps.Accounts.People(ctx, nil, 64)
		return err
	}}).register)

	if len(findings) != 0 {
		t.Errorf("Findings(a plugin that uses the share and the accounts in Start) = %v, want none", findings)
	}
}

func TestAMisreadWhileTheKitRunsThePluginIsAFindingUnderSettingsReadsOnce(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		read    func(settings sdk.Settings)
		problem string
	}{
		{"an undeclared key", func(settings sdk.Settings) { settings.Count("max_seats") },
			"events read max_seats, a key its plugin.json does not declare"},
		{"a count read with Text", func(settings sdk.Settings) { settings.Text("seats") },
			"events read seats, a count setting, with Text"},
		{"a core setting the site does not lend", func(settings sdk.Settings) { settings.Core("SITE_NAME") },
			"events read the core setting SITE_NAME, which the site does not lend to plugins"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := Findings(eventsDir, events(pluginFaults{start: func(plugin *fixturePlugin, _ context.Context) error {
				testCase.read(plugin.deps.Settings)
				return nil
			}}).register)

			want := []Finding{{Rule: "settings-reads", Problem: testCase.problem, Fix: fixSettingsReads}}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a plugin that misreads in each Start) = %v, want %v", findings, want)
			}
		})
	}
}

func TestEachMisreadWhileTheKitRunsThePluginIsAFindingInTheOrderTheyCameUp(t *testing.T) {
	t.Parallel()

	findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		deps.Settings.Flag("seats")
		return events(pluginFaults{start: func(plugin *fixturePlugin, _ context.Context) error {
			plugin.deps.Settings.Text("waitlist")
			plugin.deps.Settings.Flag("seats")
			return nil
		}}).register(deps)
	})

	assertProblems(t, findings, "settings-reads",
		"events read seats, a count setting, with Flag", "events read waitlist, a flag setting, with Text")
}

func TestTheRightReadOfEachSettingWhileTheKitRunsThePluginGivesNoFinding(t *testing.T) {
	t.Parallel()

	findings := Findings(eventsDir, events(pluginFaults{start: func(plugin *fixturePlugin, _ context.Context) error {
		valuesText(plugin.deps.Settings.(*Settings))
		plugin.deps.Settings.Core("TRUSTED_PROXIES")
		return nil
	}}).register)

	if len(findings) != 0 {
		t.Errorf("Findings(a plugin that reads each setting with its method) = %v, want none", findings)
	}
}
