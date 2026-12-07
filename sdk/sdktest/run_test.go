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

// fixStartWithSiteContextText is the fix of a Start that broke its promise with a context that has no deadline.
const fixStartWithSiteContextText = "Let Start return nil with the context the site gives, " +
	"which has no deadline and stays open until the site stops."

// fixStopAfterFailedStartText is the fix of a Stop that broke its promise after a failed Start.
const fixStopAfterFailedStartText = "Let Stop release what a failed Start opened, " +
	"and return nil by the time its context ends."

// startWithoutDeadlineFaults make a Start with no deadline answer startFault, and each Stop after it stopFault.
type startWithoutDeadlineFaults struct {
	startFault                         func() error
	stopFault                          func() error
	isStartWithoutDeadlineCalled       atomic.Bool
	stopCountAfterStartWithoutDeadline atomic.Int32
}

// pluginFaults returns the faults of a fixture that keeps every rule while its Start gets a deadline.
func (f *startWithoutDeadlineFaults) pluginFaults() pluginFaults {
	return pluginFaults{
		start: func(_ *fixturePlugin, ctx context.Context) error {
			if _, hasDeadline := ctx.Deadline(); hasDeadline {
				return nil
			}
			f.isStartWithoutDeadlineCalled.Store(true)
			return f.startFault()
		},
		stop: func(*fixturePlugin) error {
			if !f.isStartWithoutDeadlineCalled.Load() {
				return nil
			}
			f.stopCountAfterStartWithoutDeadline.Add(1)
			return f.stopFault()
		},
	}
}

// noFault is the fault of a call that keeps its promise, answering nil.
func noFault() error {
	return nil
}

func TestAStartThatBreaksItsPromiseOnlyWithNoDeadlineIsAFindingUnderStartStopAgain(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	blockedStartRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedStartRelease) })

	cases := []struct {
		name          string
		startFault    func() error
		problem       string
		wantStopCount int32
	}{
		{"an error", func() error { return errNoDatabase },
			"Start with a context that has no deadline answered the error: no database", 1},
		{"a panic", func() error { panic("no mail server") },
			"Start with a context that has no deadline panicked: no mail server", 1},
		{"no return", func() error {
			<-blockedStartRelease
			return nil
		}, "Start with a context that has no deadline did not return within 200ms", 0},
		{"a nil error pointer", nilPointerError,
			"Start with a context that has no deadline answered the error: <nil>", 1},
		{"an error that matches every target", func() error { return everyTargetError{} },
			"Start with a context that has no deadline answered the error: no database", 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			faults := &startWithoutDeadlineFaults{startFault: testCase.startFault, stopFault: noFault}

			findings := Findings(eventsDir, events(faults.pluginFaults()).register)

			want := []Finding{{Rule: "start-stop-again", Problem: testCase.problem, Fix: fixStartWithSiteContextText}}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a Start that fails with no deadline) = %v, want %v", findings, want)
			}
			if stopCount := faults.stopCountAfterStartWithoutDeadline.Load(); stopCount != testCase.wantStopCount {
				t.Errorf("the kit stopped the plugin %d times after that Start, want %d", stopCount, testCase.wantStopCount)
			}
		})
	}
}

func TestAStopThatBreaksItsPromiseAfterAFailedStartIsAFindingUnderStartStopAgain(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	blockedStopRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedStopRelease) })

	cases := []struct {
		name      string
		stopFault func() error
		problem   string
	}{
		{"an error", func() error { return errNothingToClose },
			"Stop after the failed Start answered the error: nothing to close"},
		{"a panic", func() error { panic("already closed") }, "Stop after the failed Start panicked: already closed"},
		{"no return", func() error {
			<-blockedStopRelease
			return nil
		}, "Stop after the failed Start did not return within 200ms"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			faults := &startWithoutDeadlineFaults{
				startFault: func() error { return errNoDatabase }, stopFault: testCase.stopFault,
			}

			findings := Findings(eventsDir, events(faults.pluginFaults()).register)

			want := []Finding{
				{
					Rule:    "start-stop-again",
					Problem: "Start with a context that has no deadline answered the error: no database",
					Fix:     fixStartWithSiteContextText,
				},
				{Rule: "start-stop-again", Problem: testCase.problem, Fix: fixStopAfterFailedStartText},
			}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a Stop that fails after a failed Start) = %v, want %v", findings, want)
			}
		})
	}
}

func TestTheKitCountsAGoroutineOfAFailedStartBeforeItEndsTheContextOfStartAndStops(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	goroutineEnd := make(chan struct{})
	var isStartWithoutDeadlineCalled atomic.Bool
	faults := pluginFaults{
		start: func(_ *fixturePlugin, ctx context.Context) error {
			if _, hasDeadline := ctx.Deadline(); hasDeadline {
				return nil
			}
			isStartWithoutDeadlineCalled.Store(true)
			go func() {
				<-ctx.Done()
				close(goroutineEnd)
			}()
			return errNoDatabase
		},
		stop: func(*fixturePlugin) error {
			if isStartWithoutDeadlineCalled.Load() {
				<-goroutineEnd
			}
			return nil
		},
	}

	findings := Findings(eventsDir, events(faults).register)

	want := []Finding{
		{
			Rule:    "start-stop-again",
			Problem: "Start with a context that has no deadline answered the error: no database",
			Fix:     fixStartWithSiteContextText,
		},
		eventsGoroutineFinding(),
	}
	if !slices.Equal(findings, want) {
		t.Errorf("Findings(a failed Start whose goroutine and Stop wait for its context to end) = %v, want %v",
			findings, want)
	}
}

func TestAFaultTheLifecycleChecksNameUnderStartStopAgainIsTheOnlyFindingThere(t *testing.T) {
	t.Parallel()

	startErrorFault := func(*fixturePlugin, context.Context) error { return errNoDatabase }
	stopErrorAfterStartFault := func(plugin *fixturePlugin) error {
		if plugin.startCount == 0 {
			return nil
		}
		return errNothingToClose
	}
	startErrorWithoutDeadlineFault := func(_ *fixturePlugin, ctx context.Context) error {
		if _, hasDeadline := ctx.Deadline(); hasDeadline {
			return nil
		}
		return errNoDatabase
	}
	cases := []struct {
		name    string
		faults  pluginFaults
		problem string
	}{
		{"a Start that fails with any context", pluginFaults{start: startErrorFault},
			"the first Start answered the error: no database"},
		{"a Start that fails with any context and a Stop that fails after it",
			pluginFaults{start: startErrorFault, stop: stopErrorAfterStartFault},
			"the first Start answered the error: no database"},
		{"a first Stop that fails and a Start that fails with no deadline",
			pluginFaults{start: startErrorWithoutDeadlineFault, stop: stopErrorAfterStartFault},
			"the first Stop answered the error: nothing to close"},
		{"a Stop that fails after any Start that returned nil", pluginFaults{stop: stopErrorAfterStartFault},
			"the first Stop answered the error: nothing to close"},
		{"a Stop that answers a nil error pointer after any Start that returned nil",
			pluginFaults{stop: nilPointerErrorAfterStart},
			"the first Stop panicked: runtime error: invalid memory address or nil pointer dereference"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := Findings(eventsDir, events(testCase.faults).register)

			assertProblems(t, findings, "start-stop-again", testCase.problem)
		})
	}
}

func TestAGoroutineOfAStartThatFailsWithAnyContextIsAFindingBesideTheOneLifecycleFinding(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })

	findings := Findings(eventsDir, events(pluginFaults{start: func(*fixturePlugin, context.Context) error {
		go func() { <-blockedGoroutineRelease }()
		return errNoDatabase
	}}).register)

	wantProblems := []string{
		"the first Start answered the error: no database",
		"events left 1 goroutine running 100ms after Start returned",
	}
	if problems := problemsOf(findings); !slices.Equal(problems, wantProblems) {
		t.Fatalf("Findings(a Start that fails with any context and leaves a goroutine running) = %v, want the problems %q",
			findings, wantProblems)
	}
	if findings[0].Rule != "start-stop-again" {
		t.Errorf("the first finding falls under %s, want start-stop-again", findings[0].Rule)
	}
	if findings[1] != eventsGoroutineFinding() {
		t.Errorf("the second finding is %v, want %v", findings[1], eventsGoroutineFinding())
	}
}

func TestAStartThatReturnsNilWithNoDeadlineIsFollowedByTheHookCallsAndOneStop(t *testing.T) {
	t.Parallel()

	faults := &startWithoutDeadlineFaults{startFault: noFault, stopFault: noFault}
	plugins := headlines(faults.pluginFaults())

	findings := Findings(headlinesDir, plugins.register)

	if len(findings) != 0 {
		t.Errorf("Findings(a plugin that keeps every rule) = %v, want none", findings)
	}
	if pages, changes := pagesAndChanges(plugins.registeredPlugins()); len(pages) != 1 || len(changes) != 1 {
		t.Errorf("HeadTags was called %d times and ContentChanged %d, want each once", len(pages), len(changes))
	}
	if stopCount := faults.stopCountAfterStartWithoutDeadline.Load(); stopCount != 1 {
		t.Errorf("the kit stopped the plugin %d times after its Start with no deadline, want once", stopCount)
	}
}

// fixStopAfterStartText is the fix of a Stop that broke its promise after a Start that returned nil and no hook call.
const fixStopAfterStartText = "Let Stop release what a Start that returned nil opened, " +
	"and return nil by the time its context ends."

func TestAStopThatBreaksItsPromiseAfterAStartOfAPluginWithNoHookMethodIsAFindingUnderStartStopAgain(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	blockedStopRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedStopRelease) })

	cases := []struct {
		name      string
		stopFault func() error
		problem   string
	}{
		{"an error", func() error { return errNothingToClose },
			"Stop after the Start with a context that has no deadline answered the error: nothing to close"},
		{"a panic", func() error { panic("already closed") },
			"Stop after the Start with a context that has no deadline panicked: already closed"},
		{"no return", func() error {
			<-blockedStopRelease
			return nil
		}, "Stop after the Start with a context that has no deadline did not return within 200ms"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			faults := &startWithoutDeadlineFaults{startFault: noFault, stopFault: testCase.stopFault}

			findings := Findings(eventsDir, events(faults.pluginFaults()).register)

			want := []Finding{{Rule: "start-stop-again", Problem: testCase.problem, Fix: fixStopAfterStartText}}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a Stop that fails after a Start with no deadline) = %v, want %v", findings, want)
			}
			if stopCount := faults.stopCountAfterStartWithoutDeadline.Load(); stopCount != 1 {
				t.Errorf("the kit stopped the plugin %d times after that Start, want once", stopCount)
			}
		})
	}
}

func TestAStopThatFailsAfterAStartOfAPluginWithNoMethodOfAHookItListsIsAFindingUnderStartStopAgain(t *testing.T) {
	t.Parallel()

	faults := &startWithoutDeadlineFaults{startFault: noFault, stopFault: func() error { return errNothingToClose }}
	plugins := &fixtures{id: "headlines", faults: faults.pluginFaults()}

	findings := Findings(headlinesDir, plugins.register)

	want := []Finding{{
		Rule:    "start-stop-again",
		Problem: "Stop after the Start with a context that has no deadline answered the error: nothing to close",
		Fix:     fixStopAfterStartText,
	}}
	if ruleFindings := findingsUnder(findings, "start-stop-again"); !slices.Equal(ruleFindings, want) {
		t.Errorf("Findings(a Stop that fails with no hook method called) gives %v under start-stop-again, want %v",
			ruleFindings, want)
	}
	if ruleFindings := findingsUnder(findings, "hook-calls"); len(ruleFindings) != 0 {
		t.Errorf("Findings(a Stop that fails with no hook method called) gives %v under hook-calls, want none",
			ruleFindings)
	}
}

func TestAStopThatReturnsNilAfterAStartOfAPluginWithNoHookMethodGivesNoFinding(t *testing.T) {
	t.Parallel()

	faults := &startWithoutDeadlineFaults{startFault: noFault, stopFault: noFault}

	findings := Findings(eventsDir, events(faults.pluginFaults()).register)

	if len(findings) != 0 {
		t.Errorf("Findings(a plugin with no hook method that keeps every rule) = %v, want none", findings)
	}
	if stopCount := faults.stopCountAfterStartWithoutDeadline.Load(); stopCount != 1 {
		t.Errorf("the kit stopped the plugin %d times after its Start with no deadline, want once", stopCount)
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
