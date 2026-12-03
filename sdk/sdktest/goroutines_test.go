// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"runtime/pprof"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// fixNoStandingGoroutinesText is the fix of the rule no-standing-goroutines.
const fixNoStandingGoroutinesText = "Let each goroutine Start launches end soon after Start returns, " +
	"and do the plugin's work inside its requests and its hook methods."

// goroutineLeavingStart returns the fault of a Start that leaves count goroutines running until release closes.
func goroutineLeavingStart(count int, release <-chan struct{}) func(*fixturePlugin, context.Context) error {
	return func(*fixturePlugin, context.Context) error {
		for range count {
			go func() { <-release }()
		}
		return nil
	}
}

func TestAGoroutineStartLeavesRunningIsAFindingOnceTheWaitEnds(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	findings := Findings(eventsDir, events(pluginFaults{start: goroutineLeavingStart(1, release)}).register)

	want := []Finding{{
		Rule:    "no-standing-goroutines",
		Problem: "events left 1 goroutine running 100ms after Start returned",
		Fix:     fixNoStandingGoroutinesText,
	}}
	if !slices.Equal(findings, want) {
		t.Errorf("Findings(a plugin that leaves a goroutine running) = %v, want %v", findings, want)
	}
}

func TestEveryGoroutineStartLeavesRunningCounts(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	findings := Findings(headlinesDir, headlines(pluginFaults{start: func(*fixturePlugin, context.Context) error {
		go func() {
			go func() { <-release }()
			<-release
		}()
		return nil
	}}).register)

	assertProblems(t, findings, "no-standing-goroutines", "headlines left 2 goroutines running 100ms after Start returned")
}

func TestAGoroutineThatRunsUntilTheContextOfStartEndsIsAFinding(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")

	findings := Findings(eventsDir, events(pluginFaults{start: func(_ *fixturePlugin, ctx context.Context) error {
		go func() { <-ctx.Done() }()
		return nil
	}}).register)

	assertProblems(t, findings, "no-standing-goroutines", "events left 1 goroutine running 100ms after Start returned")
}

func TestAGoroutineThatEndsWithinTheWaitGivesNoFinding(t *testing.T) {
	t.Parallel()

	findings := Findings(eventsDir, events(pluginFaults{start: func(*fixturePlugin, context.Context) error {
		go time.Sleep(50 * time.Millisecond)
		context.AfterFunc(endedContext(), func() { time.Sleep(50 * time.Millisecond) })
		return nil
	}}).register)

	if len(findings) != 0 {
		t.Errorf("Findings(a plugin whose goroutines end soon after Start) = %v, want none", findings)
	}
}

// endedContext returns a context that has already ended.
func endedContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestAGoroutineCodeOfAnotherPackageLaunchesForStartCounts(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })

	findings := Findings(eventsDir, events(pluginFaults{start: func(*fixturePlugin, context.Context) error {
		context.AfterFunc(endedContext(), func() { <-blockedGoroutineRelease })
		return nil
	}}).register)

	assertProblems(t, findings, "no-standing-goroutines", "events left 1 goroutine running 100ms after Start returned")
}

func TestAGoroutineCountsOnceTheGoroutineThatLaunchedItEnded(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })

	findings := Findings(eventsDir, events(pluginFaults{start: func(*fixturePlugin, context.Context) error {
		go func() {
			go func() { <-blockedGoroutineRelease }()
		}()
		return nil
	}}).register)

	assertProblems(t, findings, "no-standing-goroutines", "events left 1 goroutine running 100ms after Start returned")
}

func TestAGoroutineStartLaunchesUnderAPprofLabelOfItsOwnCounts(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })

	findings := Findings(eventsDir, events(pluginFaults{start: func(_ *fixturePlugin, ctx context.Context) error {
		pprof.Do(ctx, pprof.Labels("worker", "mail"), func(context.Context) {
			go func() { <-blockedGoroutineRelease }()
		})
		return nil
	}}).register)

	assertProblems(t, findings, "no-standing-goroutines", "events left 1 goroutine running 100ms after Start returned")
}

func TestAGoroutineOfAPluginWhoseTypeHasNoNameCounts(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })
	plugins := events(pluginFaults{start: goroutineLeavingStart(1, blockedGoroutineRelease)})

	findings := Findings(eventsDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		plugin, err := plugins.register(deps)
		return struct{ sdk.Plugin }{plugin}, err
	})

	assertProblems(t, findings, "no-standing-goroutines", "events left 1 goroutine running 100ms after Start returned")
}

func TestTheGoroutinesOfAnotherRunAtTheSameTimeDoNotCount(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })
	eventsPlugins := events(pluginFaults{start: goroutineLeavingStart(1, blockedGoroutineRelease)})
	headlinesPlugins := headlines(pluginFaults{start: goroutineLeavingStart(2, blockedGoroutineRelease)})
	var eventsFindings, headlinesFindings []Finding
	var runs sync.WaitGroup

	runs.Go(func() { eventsFindings = Findings(eventsDir, eventsPlugins.register) })
	runs.Go(func() { headlinesFindings = Findings(headlinesDir, headlinesPlugins.register) })
	runs.Wait()

	assertProblems(t, eventsFindings, "no-standing-goroutines",
		"events left 1 goroutine running 100ms after Start returned")
	assertProblems(t, headlinesFindings, "no-standing-goroutines",
		"headlines left 2 goroutines running 100ms after Start returned")
}

// eventsGoroutineFinding returns the finding of one goroutine a Start of the events plugin left running for 100ms.
func eventsGoroutineFinding() Finding {
	return Finding{
		Rule:    "no-standing-goroutines",
		Problem: "events left 1 goroutine running 100ms after Start returned",
		Fix:     fixNoStandingGoroutinesText,
	}
}

func TestAGoroutineAFailedStartLeavesRunningIsAFindingAfterTheStartFinding(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })

	cases := []struct {
		name       string
		startFault func() error
		problem    string
	}{
		{"an error", func() error { return errNoDatabase },
			"Start with a context that has no deadline answered the error: no database"},
		{"a panic", func() error { panic("no mail server") },
			"Start with a context that has no deadline panicked: no mail server"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			faults := &startWithoutDeadlineFaults{stopFault: noFault, startFault: func() error {
				go func() { <-blockedGoroutineRelease }()
				return testCase.startFault()
			}}

			findings := Findings(eventsDir, events(faults.pluginFaults()).register)

			want := []Finding{
				{Rule: "start-stop-again", Problem: testCase.problem, Fix: fixStartWithSiteContextText},
				eventsGoroutineFinding(),
			}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a failed Start that leaves a goroutine running) = %v, want %v", findings, want)
			}
			if stopCount := faults.stopCountAfterStartWithoutDeadline.Load(); stopCount != 1 {
				t.Errorf("the kit stopped the plugin %d times after that Start, want once", stopCount)
			}
		})
	}
}

func TestTheGoroutineFindingOfAFailedStartComesInRuleOrderAfterTheFindingOfItsStop(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedGoroutineRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedGoroutineRelease) })
	faults := &startWithoutDeadlineFaults{
		startFault: func() error {
			go func() { <-blockedGoroutineRelease }()
			return errNoDatabase
		},
		stopFault: func() error { return errNothingToClose },
	}

	findings := Findings(eventsDir, events(faults.pluginFaults()).register)

	want := []Finding{
		{
			Rule:    "start-stop-again",
			Problem: "Start with a context that has no deadline answered the error: no database",
			Fix:     fixStartWithSiteContextText,
		},
		{
			Rule:    "start-stop-again",
			Problem: "Stop after the failed Start answered the error: nothing to close",
			Fix:     fixStopAfterFailedStartText,
		},
		eventsGoroutineFinding(),
	}
	if !slices.Equal(findings, want) {
		t.Errorf("Findings(a failed Start that leaves a goroutine running, then a failed Stop) = %v, want %v",
			findings, want)
	}
}

func TestAFailedStartThatLeavesNoGoroutineTakesNoGoroutineWait(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "1m")

	cases := []struct {
		name       string
		startFault func() error
		problem    string
	}{
		{"an error", func() error { return errNoDatabase },
			"Start with a context that has no deadline answered the error: no database"},
		{"a panic", func() error { panic("no mail server") },
			"Start with a context that has no deadline panicked: no mail server"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			faults := &startWithoutDeadlineFaults{startFault: testCase.startFault, stopFault: noFault}

			timeBeforeFindings := time.Now()
			findings := Findings(eventsDir, events(faults.pluginFaults()).register)
			findingsDuration := time.Since(timeBeforeFindings)

			want := []Finding{{Rule: "start-stop-again", Problem: testCase.problem, Fix: fixStartWithSiteContextText}}
			if !slices.Equal(findings, want) {
				t.Errorf("Findings(a failed Start that leaves no goroutine) = %v, want %v", findings, want)
			}
			if findingsDuration >= time.Minute {
				t.Errorf("Findings() took %s, want less than the goroutine wait of 1m", findingsDuration)
			}
		})
	}
}

func TestAStartPastTheStepBudgetThatLaunchedAGoroutineGetsNoGoroutineFindingAndNoStop(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "200ms")
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "100ms")
	blockedStartRelease := make(chan struct{})
	t.Cleanup(func() { close(blockedStartRelease) })
	faults := &startWithoutDeadlineFaults{stopFault: noFault, startFault: func() error {
		go func() { <-blockedStartRelease }()
		<-blockedStartRelease
		return nil
	}}

	findings := Findings(eventsDir, events(faults.pluginFaults()).register)

	want := []Finding{{
		Rule:    "start-stop-again",
		Problem: "Start with a context that has no deadline did not return within 200ms",
		Fix:     fixStartWithSiteContextText,
	}}
	if !slices.Equal(findings, want) {
		t.Errorf("Findings(a Start past the step budget that launched a goroutine) = %v, want %v", findings, want)
	}
	if stopCount := faults.stopCountAfterStartWithoutDeadline.Load(); stopCount != 0 {
		t.Errorf("the kit stopped the plugin %d times after that Start, want no Stop", stopCount)
	}
}

func TestTheProfileCountsEachGoroutineOfTheGroupsThatCarryTheStartLabel(t *testing.T) {
	t.Parallel()

	profile := "goroutine profile: total 10\n" +
		"1 @ 0x1 0x2\n#\t0x1\tmain.main+0x1\t/main.go:9\n\n" +
		"3 @ 0x3\n# labels: {\"gophenberg-sdktest-start\":\"7\"}\n#\t0x3\tevents.loop+0x1\t/a @ b/loop.go:5\n\n" +
		"2 @ 0x4\n# labels: {\"gophenberg-sdktest-start\":\"7\", \"worker\":\"mail @ night\"}\n" +
		"#\t0x4\tmailer.Run+0x1\t/mailer.go:5\n\n" +
		"4 @ 0x5\n# labels: {\"gophenberg-sdktest-start\":\"17\"}\n#\t0x5\tevents.loop+0x1\t/loop.go:5\n\n"

	if count := labeledGoroutineCount(profile, "7"); count != 5 {
		t.Errorf("labeledGoroutineCount(the start label 7) = %d, want 5, the goroutines of the groups carrying it", count)
	}
}
