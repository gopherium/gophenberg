// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

// benchmarkRecorder is a benchmark reporter and hook timer that keeps its log lines, skip text and sub-benchmarks.
type benchmarkRecorder struct {
	loopsPerTimer     int
	loopsLeft         int
	logLines          []string
	skipText          string
	subBenchmarkNames []string
}

// Helper marks nothing.
func (r *benchmarkRecorder) Helper() {}

// Logf keeps the line.
func (r *benchmarkRecorder) Logf(format string, args ...any) {
	r.logLines = append(r.logLines, fmt.Sprintf(format, args...))
}

// Skipf keeps the line as Logf does and as why the benchmark skipped, and returns where a real benchmark would stop.
func (r *benchmarkRecorder) Skipf(format string, args ...any) {
	r.skipText = fmt.Sprintf(format, args...)
	r.logLines = append(r.logLines, r.skipText)
}

// Loop reports whether a loop of the sub-benchmark is left, counting it down.
func (r *benchmarkRecorder) Loop() bool {
	if r.loopsLeft == 0 {
		return false
	}
	r.loopsLeft--
	return true
}

// runSubBenchmark keeps the name of the sub-benchmark and times its calls with loopsPerTimer loops.
func (r *benchmarkRecorder) runSubBenchmark(method string, timeCalls func(hookTimer)) {
	r.subBenchmarkNames = append(r.subBenchmarkNames, method)
	r.loopsLeft = r.loopsPerTimer
	timeCalls(r)
}

// headTagsFaultWaitingFor returns the fault of a HeadTags that ignores its context until blockedCallRelease closes.
func headTagsFaultWaitingFor(blockedCallRelease <-chan struct{}) func(*fixturePlugin, context.Context) error {
	return func(*fixturePlugin, context.Context) error {
		<-blockedCallRelease
		return nil
	}
}

func TestBenchmarkTimesTheHookMethodsWhileTheContextOfStartIsOpen(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	recorder := &benchmarkRecorder{loopsPerTimer: 2}
	plugins := headlines(pluginFaults{headTags: panicWhenStartContextEnded})

	benchmarkHooks(recorder, "testdata/head-tags", plugins.register, recorder.runSubBenchmark)

	if len(recorder.logLines) != 0 || len(recorder.subBenchmarkNames) != 1 {
		t.Errorf("Benchmark logged %q and ran %q, want no line and the HeadTags sub-benchmark",
			recorder.logLines, recorder.subBenchmarkNames)
	}
}

func TestBenchmarkTimesEachListedHookMethodAndStopsThePlugin(t *testing.T) {
	t.Parallel()

	recorder := &benchmarkRecorder{loopsPerTimer: 2}
	plugins := headlines(pluginFaults{})

	benchmarkHooks(recorder, headlinesDir, plugins.register, recorder.runSubBenchmark)

	if want := []string{"HeadTags", "ContentChanged"}; !slices.Equal(recorder.subBenchmarkNames, want) {
		t.Errorf("the sub-benchmarks are %q, want %q", recorder.subBenchmarkNames, want)
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || len(registeredPlugins[0].pages) != 2 || len(registeredPlugins[0].changes) != 2 {
		t.Fatalf("Benchmark registered %d plugins, want one called twice on each hook", len(registeredPlugins))
	}
	if plugin := registeredPlugins[0]; plugin.startCount != 1 || plugin.stopCount != 1 {
		t.Errorf("the plugin started %d times and stopped %d, want once each", plugin.startCount, plugin.stopCount)
	}
	if recorder.skipText != "" {
		t.Errorf("Benchmark skipped with %q, want it to time each hook method", recorder.skipText)
	}
}

func TestBenchmarkLogsAKitSettingThatIsNotADurationAboveZeroAndRunsOnItsDefault(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "0s")
	recorder := &benchmarkRecorder{loopsPerTimer: 1}

	benchmarkHooks(recorder, "testdata/head-tags", headlines(pluginFaults{}).register, recorder.runSubBenchmark)

	want := Finding{
		Rule:    "kit-settings",
		Problem: `GOPHENBERG_SDKTEST_HOOK_BUDGET is "0s", not a duration above zero`,
		Fix:     "Set GOPHENBERG_SDKTEST_HOOK_BUDGET to a duration above zero, such as its default 2ms, or leave it unset.",
	}
	if !slices.Contains(recorder.logLines, want.String()) || len(recorder.subBenchmarkNames) != 1 {
		t.Errorf("Benchmark logged %q and ran %q, want %q among its lines and the HeadTags sub-benchmark",
			recorder.logLines, recorder.subBenchmarkNames, want.String())
	}
}

func TestBenchmarkSkipsAPluginItCannotRun(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		dir      string
		register RegisterFunc
		skipText string
	}{
		{"a plugin.json the site rejects", "testdata/reserved-id", headlines(pluginFaults{}).register,
			"Benchmark timed no hook, since plugin.json breaks the rule reserved-id, which Check names"},
		{"a Register that fails", headlinesDir, func(sdk.Deps) (sdk.Plugin, error) { return nil, errNoDatabase },
			"Benchmark timed no hook, since Register failed: no database"},
		{"a Register that answers a nil plugin pointer", eventsDir, registerNilConstantIDPlugin,
			"Benchmark timed no hook, since Register failed: " +
				"sdktest: Register answered no plugin, or one that calls itself by another id"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			recorder := &benchmarkRecorder{loopsPerTimer: 1}

			benchmarkHooks(recorder, testCase.dir, testCase.register, recorder.runSubBenchmark)

			if recorder.skipText != testCase.skipText || len(recorder.subBenchmarkNames) != 0 {
				t.Errorf("Benchmark skipped with %q after %q, want %q and no sub-benchmark",
					recorder.skipText, recorder.subBenchmarkNames, testCase.skipText)
			}
		})
	}
}

func TestBenchmarkStopsAPluginWhoseStartFailedUnlessStartStillRuns(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	blockedStartRelease := make(chan struct{})
	defer close(blockedStartRelease)
	cases := []struct {
		name          string
		start         func(plugin *fixturePlugin, ctx context.Context) error
		skipText      string
		wantStopCount int
	}{
		{"a Start that answers an error", func(*fixturePlugin, context.Context) error { return errNoDatabase },
			"Benchmark timed no hook, since Start failed: no database", 1},
		{"a Start that panics", func(*fixturePlugin, context.Context) error { panic("boom") },
			"Benchmark timed no hook, since Start failed: panicked: boom", 1},
		{"a Start that does not return within the step budget", func(*fixturePlugin, context.Context) error {
			<-blockedStartRelease
			return nil
		}, "Benchmark timed no hook, since Start failed: sdktest: the call did not return within its budget", 0},
		{"a Start that answers a nil error pointer",
			func(*fixturePlugin, context.Context) error { return nilPointerError() },
			"Benchmark timed no hook, since Start failed: <nil>", 1},
		{"a Start that answers an error that matches every target",
			func(*fixturePlugin, context.Context) error { return everyTargetError{} },
			"Benchmark timed no hook, since Start failed: no database", 1},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &benchmarkRecorder{loopsPerTimer: 1}
			plugins := headlines(pluginFaults{start: testCase.start})

			benchmarkHooks(recorder, headlinesDir, plugins.register, recorder.runSubBenchmark)

			if want := []string{testCase.skipText}; !slices.Equal(recorder.logLines, want) {
				t.Errorf("Benchmark logged %q, want only the skip %q", recorder.logLines, want)
			}
			if recorder.skipText != testCase.skipText || len(recorder.subBenchmarkNames) != 0 {
				t.Errorf("Benchmark skipped with %q after %q, want %q and no sub-benchmark",
					recorder.skipText, recorder.subBenchmarkNames, testCase.skipText)
			}
			registeredPlugins := plugins.registeredPlugins()
			if len(registeredPlugins) != 1 {
				t.Fatalf("Benchmark registered %d plugins, want one", len(registeredPlugins))
			}
			if stopCount := registeredPlugins[0].stopCount; stopCount != testCase.wantStopCount {
				t.Errorf("Benchmark stopped the plugin %d times after its Start failed, want %d",
					stopCount, testCase.wantStopCount)
			}
		})
	}
}

func TestBenchmarkLogsAStopThatFailsAfterAFailedStartBeforeTheSkip(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	blockedCallRelease := make(chan struct{})
	defer close(blockedCallRelease)
	cases := []struct {
		name    string
		stop    func(plugin *fixturePlugin) error
		logLine string
	}{
		{"a Stop that panics", func(*fixturePlugin) error { panic("boom") },
			"Stop after the failed Start panicked: boom"},
		{"a Stop that answers an error", func(*fixturePlugin) error { return errNothingToClose },
			"Stop after the failed Start answered the error: nothing to close"},
		{"a Stop that does not return within the step budget", func(*fixturePlugin) error {
			<-blockedCallRelease
			return nil
		}, "Stop after the failed Start did not return within 100ms"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &benchmarkRecorder{loopsPerTimer: 1}
			plugins := headlines(pluginFaults{
				start: func(*fixturePlugin, context.Context) error { return errNoDatabase }, stop: testCase.stop,
			})

			benchmarkHooks(recorder, headlinesDir, plugins.register, recorder.runSubBenchmark)

			want := []string{testCase.logLine, "Benchmark timed no hook, since Start failed: no database"}
			if !slices.Equal(recorder.logLines, want) {
				t.Errorf("Benchmark logged %q, want %q", recorder.logLines, want)
			}
		})
	}
}

func TestBenchmarkEndsTheContextOfStartBeforeTheStopAfterAFailedStart(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	recorder := &benchmarkRecorder{loopsPerTimer: 1}
	plugins := headlines(pluginFaults{
		start: func(*fixturePlugin, context.Context) error { return errNoDatabase },
		stop: func(plugin *fixturePlugin) error {
			<-plugin.startCtx.Done()
			return nil
		},
	})

	benchmarkHooks(recorder, headlinesDir, plugins.register, recorder.runSubBenchmark)

	want := []string{"Benchmark timed no hook, since Start failed: no database"}
	if !slices.Equal(recorder.logLines, want) {
		t.Errorf("Benchmark logged %q, want %q", recorder.logLines, want)
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || registeredPlugins[0].stopCount != 1 {
		t.Errorf("Benchmark registered %d plugins, want one it stopped once after its Start failed",
			len(registeredPlugins))
	}
}

func TestBenchmarkLogsAHookCallThatDoesNotReturnWithinTheStepBudgetAndEndsItsTiming(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	blockedCallRelease := make(chan struct{})
	defer close(blockedCallRelease)
	recorder := &benchmarkRecorder{loopsPerTimer: 3}
	plugins := headlines(pluginFaults{headTags: headTagsFaultWaitingFor(blockedCallRelease)})

	benchmarkHooks(recorder, "testdata/head-tags", plugins.register, recorder.runSubBenchmark)

	want := "HeadTags did not return within 100ms on a plain page"
	if !slices.Equal(recorder.logLines, []string{want}) {
		t.Errorf("Benchmark logged %q, want %q", recorder.logLines, want)
	}
	if recorder.skipText != want || recorder.loopsLeft != 2 {
		t.Errorf("Benchmark skipped with %q and left %d loops, want %q after the first loop",
			recorder.skipText, recorder.loopsLeft, want)
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || registeredPlugins[0].stopCount != 1 {
		t.Errorf("Benchmark registered %d plugins, want one it stopped once the timing ended", len(registeredPlugins))
	}
}

func TestBenchmarkLogsTheLastPanicOfAHookMethodBeforeItsCallThatDoesNotReturn(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	blockedCallRelease := make(chan struct{})
	defer close(blockedCallRelease)
	recorder := &benchmarkRecorder{loopsPerTimer: 3}
	plugins := headlines(pluginFaults{headTags: func(plugin *fixturePlugin, _ context.Context) error {
		if len(plugin.pages) == 1 {
			panic("boom")
		}
		<-blockedCallRelease
		return nil
	}})

	benchmarkHooks(recorder, "testdata/head-tags", plugins.register, recorder.runSubBenchmark)

	want := []string{"HeadTags panicked on a plain page: boom", "HeadTags did not return within 100ms on a plain page"}
	if !slices.Equal(recorder.logLines, want) || recorder.loopsLeft != 1 {
		t.Errorf("Benchmark logged %q and left %d loops, want %q after the second loop",
			recorder.logLines, recorder.loopsLeft, want)
	}
}

func TestBenchmarkSkipsWithoutFailingTheSubBenchmarkOfAHookCallThatDoesNotReturn(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	blockedCallRelease := make(chan struct{})
	defer close(blockedCallRelease)
	plugins := headlines(pluginFaults{headTags: headTagsFaultWaitingFor(blockedCallRelease)})
	var hasFailed, isSubBenchmarkSkipped bool

	testing.Benchmark(func(b *testing.B) {
		runSubBenchmark := subBenchmarkRunner(b)
		benchmarkHooks(b, "testdata/head-tags", plugins.register, func(method string, timeCalls func(hookTimer)) {
			runSubBenchmark(method, func(timer hookTimer) {
				defer func() {
					subBenchmark, isTestingTB := timer.(testing.TB)
					isSubBenchmarkSkipped = isTestingTB && subBenchmark.Skipped()
				}()
				timeCalls(timer)
			})
		})
		hasFailed = b.Failed()
	})

	if hasFailed || !isSubBenchmarkSkipped {
		t.Errorf("Benchmark failed (%t) and skipped the HeadTags sub-benchmark (%t), want a skip and no failure",
			hasFailed, isSubBenchmarkSkipped)
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || registeredPlugins[0].stopCount != 1 {
		t.Errorf("Benchmark registered %d plugins, want one it stopped once the timing ended", len(registeredPlugins))
	}
}

func TestBenchmarkEndsTheContextOfAHookCallThatDoesNotReturnWithinTheStepBudgetBeforeStop(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	hookContexts := make(chan context.Context, 1)
	hookContextErrorsAtStop := make(chan error, 1)
	plugins := headlines(pluginFaults{
		headTags: func(_ *fixturePlugin, ctx context.Context) error {
			hookContexts <- ctx
			<-ctx.Done()
			return ctx.Err()
		},
		stop: func(*fixturePlugin) error {
			hookContextErrorsAtStop <- (<-hookContexts).Err()
			return nil
		},
	})

	testing.Benchmark(func(b *testing.B) { Benchmark(b, "testdata/head-tags", plugins.register) })

	select {
	case err := <-hookContextErrorsAtStop:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the context of HeadTags had the error %v when Stop began, want %v", err, context.Canceled)
		}
	case <-time.After(10 * time.Second):
		t.Errorf("Stop read no context of HeadTags 10s after Benchmark returned, want the one of its call")
	}
}

func TestBenchmarkLogsAStopThatPanicsAnswersAnErrorOrDoesNotReturn(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "100ms")
	blockedCallRelease := make(chan struct{})
	defer close(blockedCallRelease)
	cases := []struct {
		name    string
		stop    func(plugin *fixturePlugin) error
		logLine string
	}{
		{"a Stop that panics", func(*fixturePlugin) error { panic("boom") }, "Stop panicked: boom"},
		{"a Stop that answers an error", func(*fixturePlugin) error { return errNoDatabase },
			"Stop answered the error: no database"},
		{"a Stop that does not return within the step budget", func(*fixturePlugin) error {
			<-blockedCallRelease
			return nil
		}, "Stop did not return within 100ms"},
		{"a Stop that answers a nil error pointer", func(*fixturePlugin) error { return nilPointerError() },
			"Stop answered the error: <nil>"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &benchmarkRecorder{loopsPerTimer: 1}
			plugins := headlines(pluginFaults{stop: testCase.stop})

			benchmarkHooks(recorder, "testdata/head-tags", plugins.register, recorder.runSubBenchmark)

			if want := []string{testCase.logLine}; !slices.Equal(recorder.logLines, want) {
				t.Errorf("Benchmark logged %q, want %q", recorder.logLines, want)
			}
		})
	}
}

func TestBenchmarkRunsASubBenchmarkOfTheGoTestingPackagePerListedHookMethod(t *testing.T) {
	t.Parallel()

	plugins := headlines(pluginFaults{})

	testing.Benchmark(func(b *testing.B) { Benchmark(b, "testdata/head-tags", plugins.register) })

	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || len(registeredPlugins[0].pages) == 0 || registeredPlugins[0].stopCount != 1 {
		t.Errorf("Benchmark registered %d plugins, want one whose HeadTags it timed and that it stopped",
			len(registeredPlugins))
	}
}

func TestBenchmarkStopsAndSkipsAPluginThatListsNoHookItHasAMethodFor(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	stopThatWaitsForStartContextEnd := pluginFaults{stop: func(plugin *fixturePlugin) error {
		<-plugin.startCtx.Done()
		return nil
	}}
	cases := []struct {
		name    string
		dir     string
		plugins *fixtures
	}{
		{"a plugin that lists no hook", eventsDir, events(stopThatWaitsForStartContextEnd)},
		{"a plugin that lists none of its hook methods", "testdata/unlisted-hooks",
			headlines(stopThatWaitsForStartContextEnd)},
		{"a plugin that has no method for the hooks it lists", headlinesDir,
			&fixtures{id: "headlines", faults: stopThatWaitsForStartContextEnd}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			recorder := &benchmarkRecorder{loopsPerTimer: 1}

			benchmarkHooks(recorder, testCase.dir, testCase.plugins.register, recorder.runSubBenchmark)

			skipText := "Benchmark timed no hook, since the plugin lists no hook it has a method for"
			if want := []string{skipText}; !slices.Equal(recorder.logLines, want) {
				t.Errorf("Benchmark logged %q, want only the skip %q", recorder.logLines, want)
			}
			if recorder.skipText != skipText || len(recorder.subBenchmarkNames) != 0 {
				t.Errorf("Benchmark skipped with %q after %q, want %q and no sub-benchmark",
					recorder.skipText, recorder.subBenchmarkNames, skipText)
			}
			registeredPlugins := testCase.plugins.registeredPlugins()
			if len(registeredPlugins) != 1 {
				t.Fatalf("Benchmark registered %d plugins, want one", len(registeredPlugins))
			}
			if plugin := registeredPlugins[0]; plugin.startCount != 1 || plugin.stopCount != 1 {
				t.Errorf("the plugin started %d times and stopped %d, want once each", plugin.startCount, plugin.stopCount)
			}
		})
	}
}

func TestBenchmarkLogsAStopThatFailsBeforeItSkipsAPluginThatListsNoHookItHasAMethodFor(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "1h")
	recorder := &benchmarkRecorder{loopsPerTimer: 1}
	plugins := events(pluginFaults{stop: func(*fixturePlugin) error { return errNothingToClose }})

	benchmarkHooks(recorder, eventsDir, plugins.register, recorder.runSubBenchmark)

	want := []string{
		"Stop answered the error: nothing to close",
		"Benchmark timed no hook, since the plugin lists no hook it has a method for",
	}
	if !slices.Equal(recorder.logLines, want) {
		t.Errorf("Benchmark logged %q, want %q", recorder.logLines, want)
	}
}

func TestBenchmarkRegistersAPluginThatListsNoHookItHasAMethodForOnceAndDoesNotFail(t *testing.T) {
	t.Parallel()

	plugins := events(pluginFaults{})
	var hasFailed, hasSkipped bool

	testing.Benchmark(func(b *testing.B) {
		defer func() { hasFailed, hasSkipped = b.Failed(), b.Skipped() }()
		Benchmark(b, eventsDir, plugins.register)
	})

	if hasFailed || !hasSkipped {
		t.Errorf("b.Failed() = %t and b.Skipped() = %t, want a skip and no failure", hasFailed, hasSkipped)
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || registeredPlugins[0].stopCount != 1 {
		t.Errorf("Benchmark registered %d plugins, want one it stopped once", len(registeredPlugins))
	}
}
