// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// fixHookCallsText is the fix of the rule hook-calls.
const fixHookCallsText = "Let each hook method answer any page or change the site passes with no panic, " +
	"returning by the time its context ends."

// pagesAndChanges returns every page and every change the hook methods of plugins were called with, in order.
func pagesAndChanges(plugins []*fixturePlugin) ([]sdk.PageMeta, []sdk.ContentChange) {
	var pages []sdk.PageMeta
	var changes []sdk.ContentChange
	for _, plugin := range plugins {
		pages = append(pages, plugin.pages...)
		changes = append(changes, plugin.changes...)
	}
	return pages, changes
}

func TestTheKitCallsEachListedHookMethodOnceOnAPlainPageOrChange(t *testing.T) {
	t.Parallel()

	plugins := headlines(pluginFaults{})

	findings := Findings(headlinesDir, plugins.register)

	if len(findings) != 0 {
		t.Errorf("Findings(the headlines plugin) = %v, want none", findings)
	}
	pages, changes := pagesAndChanges(plugins.registeredPlugins())
	wantPage := sdk.PageMeta{Kind: sdk.PageArchive, Type: "post", Path: "/", Page: 1, SiteTitle: "Gophenberg"}
	if !slices.Equal(pages, []sdk.PageMeta{wantPage}) {
		t.Errorf("HeadTags was called with %+v, want once with %+v", pages, wantPage)
	}
	if len(changes) != 1 || fmt.Sprint(changes[0]) != fmt.Sprint(publishedPostChange()) {
		t.Errorf("ContentChanged was called with %+v, want once with %+v", changes, publishedPostChange())
	}
}

func TestTheKitCallsAHookListedTwiceOnceAndAMethodNoHookListsNever(t *testing.T) {
	t.Parallel()

	plugins := headlines(pluginFaults{})

	Findings("testdata/odd-hooks", plugins.register)

	if pages, changes := pagesAndChanges(plugins.registeredPlugins()); len(pages) != 1 || len(changes) != 0 {
		t.Errorf("HeadTags was called %d times and ContentChanged %d, want once and never", len(pages), len(changes))
	}
}

func TestTheChangeTheKitPassesIsAPostPublishedForTheFirstTime(t *testing.T) {
	t.Parallel()

	change := publishedPostChange()

	publishTime := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	want := sdk.ContentChange{Kind: sdk.Published, Item: sdk.Item{
		ID: sdk.ID{0x01}, Type: "post", Path: "hello-world", Slug: "hello-world", Title: "Hello world",
		Excerpt: "A first post.", Content: "<p>A first post.</p>", PublishedAt: publishTime, UpdatedAt: publishTime,
	}}
	if fmt.Sprint(change) != fmt.Sprint(want) {
		t.Errorf("publishedPostChange() = %+v, want %+v", change, want)
	}
}

func TestAHookMethodThatPanicsIsAFindingUnderHookCalls(t *testing.T) {
	t.Parallel()

	panicFault := func(*fixturePlugin, context.Context) error { panic("boom") }
	cases := []struct {
		name    string
		faults  pluginFaults
		problem string
	}{
		{"HeadTags", pluginFaults{headTags: panicFault}, "HeadTags panicked on a plain page: boom"},
		{"ContentChanged", pluginFaults{contentChanged: panicFault}, "ContentChanged panicked on a plain change: boom"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := Findings(headlinesDir, headlines(testCase.faults).register)

			want := []Finding{{Rule: "hook-calls", Problem: testCase.problem, Fix: fixHookCallsText}}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a hook method that panics) = %v, want %v", findings, want)
			}
		})
	}
}

func TestTheKitCallsEachHookMethodWhileTheContextOfStartIsOpen(t *testing.T) {
	t.Parallel()

	findings := Findings(headlinesDir, headlines(pluginFaults{headTags: panicWhenStartContextEnded}).register)

	if len(findings) != 0 {
		t.Errorf("Findings(a HeadTags that needs the context of Start open) = %v, want none", findings)
	}
}

func TestAHookMethodThatAnswersAnErrorGivesNoFinding(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		hookErr error
	}{
		{"an error", errNoDatabase},
		{"a nil error pointer", nilPointerError()},
		{"an error that matches every target", everyTargetError{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := Findings(headlinesDir, headlines(pluginFaults{
				headTags: func(*fixturePlugin, context.Context) error { return testCase.hookErr },
			}).register)

			if len(findings) != 0 {
				t.Errorf("Findings(a HeadTags answering %s) = %v, want none, as the site only logs it",
					testCase.name, findings)
			}
		})
	}
}

func TestAMisreadInAHookMethodIsAFindingUnderSettingsReads(t *testing.T) {
	t.Parallel()

	findings := Findings(headlinesDir, headlines(pluginFaults{
		headTags: func(plugin *fixturePlugin, _ context.Context) error {
			plugin.deps.Settings.Text("items")
			return nil
		},
	}).register)

	assertProblems(t, findings, "settings-reads", "headlines read items, a count setting, with Text")
}

func TestAHookMethodSlowerThanTheStepBudgetIsAFindingUnderHookCalls(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	findings := Findings(headlinesDir, headlines(pluginFaults{headTags: func(*fixturePlugin, context.Context) error {
		<-release
		return nil
	}}).register)

	assertProblems(t, findings, "hook-calls", "HeadTags did not return within 200ms on a plain page")
}

// fixStopAfterHookCallsText is the fix of a Stop that broke its promise after the hook calls.
const fixStopAfterHookCallsText = "Let Stop release what Start and the hook methods opened, " +
	"and return nil by the time its context ends."

// stopFaultAfterHookCalls returns the fault of a Stop that answers stopFault once the plugin's hook methods ran.
func stopFaultAfterHookCalls(stopFault func() error) func(plugin *fixturePlugin) error {
	return func(plugin *fixturePlugin) error {
		if len(plugin.pages) == 0 {
			return nil
		}
		return stopFault()
	}
}

func TestAStopThatBreaksItsPromiseAfterTheHookCallsIsAFindingUnderHookCalls(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	blockedStopRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedStopRelease) })

	cases := []struct {
		name      string
		stopFault func() error
		problem   string
	}{
		{"an error", func() error { return errNoDatabase }, "Stop after the hook calls answered the error: no database"},
		{"a panic", func() error { panic("cache not saved") }, "Stop after the hook calls panicked: cache not saved"},
		{"no return", func() error {
			<-blockedStopRelease
			return nil
		}, "Stop after the hook calls did not return within 200ms"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			faults := pluginFaults{stop: stopFaultAfterHookCalls(testCase.stopFault)}

			findings := Findings(headlinesDir, headlines(faults).register)

			want := []Finding{{Rule: "hook-calls", Problem: testCase.problem, Fix: fixStopAfterHookCallsText}}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a Stop that fails after the hook calls) = %v, want %v", findings, want)
			}
		})
	}
}

func TestTheKitEndsTheContextOfStartBeforeTheStopAfterTheHookCalls(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	goroutineEnd := make(chan struct{})
	faults := pluginFaults{
		headTags: func(plugin *fixturePlugin, _ context.Context) error {
			go func() {
				<-plugin.startCtx.Done()
				close(goroutineEnd)
			}()
			return nil
		},
		stop: stopFaultAfterHookCalls(func() error {
			<-goroutineEnd
			return nil
		}),
	}

	findings := Findings(headlinesDir, headlines(faults).register)

	if len(findings) != 0 {
		t.Errorf("Findings(a Stop that waits for the context of Start to end) = %v, want none", findings)
	}
}

func TestAStopOfAPluginWithNoHookMethodIsNoFindingUnderHookCalls(t *testing.T) {
	t.Parallel()

	findings := Findings(eventsDir, events(pluginFaults{stop: func(plugin *fixturePlugin) error {
		if plugin.startCount == 0 {
			return nil
		}
		return errNoDatabase
	}}).register)

	assertProblems(t, findings, "start-stop-again", "the first Stop answered the error: no database")
}

func TestTheKitCallsNoHookMethodOfAPluginThatDidNotStart(t *testing.T) {
	t.Parallel()

	plugins := headlines(pluginFaults{start: func(*fixturePlugin, context.Context) error { return errNoDatabase }})

	findings := Findings(headlinesDir, plugins.register)

	assertProblems(t, findings, "start-stop-again", "the first Start answered the error: no database")
	if pages, changes := pagesAndChanges(plugins.registeredPlugins()); len(pages) != 0 || len(changes) != 0 {
		t.Errorf("the hook methods were called %d and %d times, want never", len(pages), len(changes))
	}
}
