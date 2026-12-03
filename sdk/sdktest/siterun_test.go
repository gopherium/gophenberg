// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// fixRegisterOnEveryCallText is the fix of a Register that failed in the run that starts the plugin as the site does.
const fixRegisterOnEveryCallText = "Let Register answer the same plugin on every call."

// siteRunKitSettings are the kit's settings of a site run test, with a step budget of 200ms.
var siteRunKitSettings = kitSettings{
	stepBudget: 200 * time.Millisecond, hookBudget: defaultHookBudget, goroutineWait: defaultGoroutineWait,
}

func TestARegisterThatFailsInTheRunThatStartsThePluginAsTheSiteDoesIsAFindingUnderRegister(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		register RegisterFunc
		problem  string
	}{
		{"an error", func(sdk.Deps) (sdk.Plugin, error) { return nil, errNoDatabase },
			"Register of the run that starts the plugin as the site does answered the error: no database"},
		{"an error that matches every target", func(sdk.Deps) (sdk.Plugin, error) { return nil, everyTargetError{} },
			"Register of the run that starts the plugin as the site does answered the error: no database"},
		{"a panic", func(sdk.Deps) (sdk.Plugin, error) { panic("no settings") },
			"Register of the run that starts the plugin as the site does panicked: no settings"},
		{"no plugin", func(sdk.Deps) (sdk.Plugin, error) { return nil, nil },
			"Register of the run that starts the plugin as the site does answered no plugin, " +
				"or one that calls itself by another id"},
		{"a nil plugin pointer whose ID is the manifest id", registerNilConstantIDPlugin,
			"Register of the run that starts the plugin as the site does answered no plugin, " +
				"or one that calls itself by another id"},
		{"another id", (&fixtures{id: "news"}).register,
			"Register of the run that starts the plugin as the site does answered no plugin, " +
				"or one that calls itself by another id"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := newPluginRun(eventsManifest(t), siteRunKitSettings).siteRunFindings(testCase.register)

			want := []Finding{{Rule: "register", Problem: testCase.problem, Fix: fixRegisterOnEveryCallText}}
			if !slices.Equal(findings, want) {
				t.Errorf("siteRunFindings(a Register that fails with %s) = %v, want %v", testCase.name, findings, want)
			}
		})
	}
}

func TestARegisterThatDoesNotReturnInTheRunThatStartsThePluginAsTheSiteDoesIsAFindingUnderRegisterTime(t *testing.T) {
	t.Parallel()

	blockedRegisterRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedRegisterRelease) })
	blockedRegister := func(sdk.Deps) (sdk.Plugin, error) {
		<-blockedRegisterRelease
		return nil, errNoDatabase
	}

	findings := newPluginRun(eventsManifest(t), siteRunKitSettings).siteRunFindings(blockedRegister)

	want := []Finding{{
		Rule:    "register-time",
		Problem: "Register of the run that starts the plugin as the site does did not return within 200ms",
		Fix:     "Keep Register to building the plugin, and open connections or read data in Start.",
	}}
	if !slices.Equal(findings, want) {
		t.Errorf("siteRunFindings(a Register that does not return) = %v, want %v", findings, want)
	}
}

func TestARegisterFaultTheLifecycleChecksNameIsTheOnlyFindingUnderRegister(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	blockedRegisterRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedRegisterRelease) })
	cases := []struct {
		name          string
		firstRegister RegisterFunc
		rule          string
		problem       string
	}{
		{"an error", func(sdk.Deps) (sdk.Plugin, error) { return nil, errNoDatabase },
			"register", "Register answered the error: no database"},
		{"no return", func(sdk.Deps) (sdk.Plugin, error) {
			<-blockedRegisterRelease
			return nil, errNoDatabase
		}, "register-time", "Register did not return within 200ms"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var registerCallCount atomic.Int32

			findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
				if registerCallCount.Add(1) == 1 {
					return testCase.firstRegister(deps)
				}
				panic("no settings")
			})

			assertProblems(t, findings, testCase.rule, testCase.problem)
		})
	}
}

func TestARegisterThatReturnsThePluginInTheRunThatStartsItAsTheSiteDoesGivesNoFindingUnderRegister(t *testing.T) {
	t.Parallel()

	plugins := events(pluginFaults{})

	findings := newPluginRun(eventsManifest(t), siteRunKitSettings).siteRunFindings(plugins.register)

	if registerFindings := findingsUnder(findings, "register"); len(registerFindings) != 0 {
		t.Errorf("siteRunFindings(a Register that returns the plugin) gives %v under register, want none",
			registerFindings)
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || registeredPlugins[0].startCount != 1 {
		t.Errorf("siteRunFindings(a Register that returns the plugin) registered %d plugins, want one it started once",
			len(registeredPlugins))
	}
}
