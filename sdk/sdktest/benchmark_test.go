// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"fmt"
	"regexp"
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

// headTagsCallOf returns the listed call of the HeadTags method of a headlines plugin with faults.
func headTagsCallOf(t *testing.T, faults pluginFaults) listedHookCall {
	t.Helper()
	plugin, _ := headlines(faults).register(sdk.Deps{Settings: NewSettings(t, headlinesDir)})
	calls := listedHookCalls(plugin, []string{sdk.HeadTagsHook})
	if len(calls) != 1 {
		t.Fatalf("listedHookCalls() = %d calls, want the one of HeadTags", len(calls))
	}
	return calls[0]
}

// kitSettingsWithHookBudget returns the kit's default settings with hookBudget as the hook budget.
func kitSettingsWithHookBudget(hookBudget time.Duration) kitSettings {
	return kitSettings{stepBudget: defaultStepBudget, hookBudget: hookBudget, goroutineWait: defaultGoroutineWait}
}

// headTagsFaultWaitingFor returns the fault of a HeadTags that ignores its context until blockedCallRelease closes.
func headTagsFaultWaitingFor(blockedCallRelease <-chan struct{}) func(*fixturePlugin, context.Context) error {
	return func(*fixturePlugin, context.Context) error {
		<-blockedCallRelease
		return nil
	}
}

// noOpHeadTagsCall returns a listed HeadTags call on a plain page that does nothing and answers nil.
func noOpHeadTagsCall() listedHookCall {
	return listedHookCall{
		method: "HeadTags", argumentText: "a plain page", call: func(context.Context) error { return nil },
	}
}

// timedLoopsAllocations returns the allocations of one timeHookCalls run of call over loopCount loops.
func timedLoopsAllocations(call listedHookCall, loopCount int) float64 {
	timer := &benchmarkRecorder{}
	return testing.AllocsPerRun(5, func() {
		timer.loopsLeft = loopCount
		timeHookCalls(timer, call, kitSettingsWithHookBudget(time.Hour))
	})
}

// slowLoopTimer is a recording hook timer whose Loop waits loopDelay before it answers.
type slowLoopTimer struct {
	*benchmarkRecorder
	loopDelay time.Duration
}

// Loop waits loopDelay, then reports whether a loop of the sub-benchmark is left, counting it down.
func (s slowLoopTimer) Loop() bool {
	time.Sleep(s.loopDelay)
	return s.benchmarkRecorder.Loop()
}

func TestTimeInLoopBetweenTwoHookCallsDoesNotCountTowardTheStepBudget(t *testing.T) {
	t.Parallel()

	timer := slowLoopTimer{benchmarkRecorder: &benchmarkRecorder{loopsLeft: 1}, loopDelay: 100 * time.Millisecond}
	stepBudgetBelowLoopDelay := kitSettings{
		stepBudget: 50 * time.Millisecond, hookBudget: time.Hour, goroutineWait: defaultGoroutineWait,
	}

	timeHookCalls(timer, noOpHeadTagsCall(), stepBudgetBelowLoopDelay)

	if timer.loopsLeft != 0 || len(timer.logLines) != 0 {
		t.Errorf("timeHookCalls() left %d loops and logged %q, want every loop run and no line",
			timer.loopsLeft, timer.logLines)
	}
}

func TestTimingAHookCallAllocatesNoMoreThanTheCallWithItsContextAndRecover(t *testing.T) {
	call := noOpHeadTagsCall()
	callAllocations := testing.AllocsPerRun(100, func() {
		hookCtx, cancel := context.WithTimeout(context.Background(), time.Hour)
		_ = errorWithRecover(hookCtx, call.call)
		cancel()
	})

	loopAllocations := (timedLoopsAllocations(call, 200) - timedLoopsAllocations(call, 100)) / 100

	if loopAllocations >= callAllocations+1 {
		t.Errorf("timeHookCalls() made %.2f allocations per loop, want at most the %.0f of the call "+
			"with its context and its recover", loopAllocations, callAllocations)
	}
}

func TestAHookCallWithinTheHookBudgetLogsNothing(t *testing.T) {
	t.Parallel()

	timer := &benchmarkRecorder{loopsLeft: 3}

	timeHookCalls(timer, headTagsCallOf(t, pluginFaults{}), kitSettingsWithHookBudget(time.Hour))

	if timer.loopsLeft != 0 || len(timer.logLines) != 0 {
		t.Errorf("timeHookCalls() left %d loops and logged %q, want every loop run and no line",
			timer.loopsLeft, timer.logLines)
	}
}

func TestAHookCallSlowerThanTheHookBudgetLogsItsSlowestCall(t *testing.T) {
	t.Parallel()

	timer := &benchmarkRecorder{loopsLeft: 2}
	slowHeadTagsCall := headTagsCallOf(t, pluginFaults{headTags: func(*fixturePlugin, context.Context) error {
		time.Sleep(5 * time.Millisecond)
		return nil
	}})

	timeHookCalls(timer, slowHeadTagsCall, kitSettingsWithHookBudget(time.Millisecond))

	logLine := regexp.MustCompile(`^HeadTags took (\S+) on a plain page at its slowest, ` +
		`over the hook budget of 1ms that GOPHENBERG_SDKTEST_HOOK_BUDGET sets$`)
	if len(timer.logLines) != 1 || !logLine.MatchString(timer.logLines[0]) {
		t.Fatalf("timeHookCalls() logged %q, want one line matching %s", timer.logLines, logLine)
	}
	slowestDuration, err := time.ParseDuration(logLine.FindStringSubmatch(timer.logLines[0])[1])
	if err != nil || slowestDuration < 5*time.Millisecond {
		t.Errorf("the slowest call took %v (%v), want at least 5ms", slowestDuration, err)
	}
}

func TestAHookCallThatWaitsForItsContextEndsAtTheHookBudgetAndIsLogged(t *testing.T) {
	t.Parallel()

	timer := &benchmarkRecorder{loopsLeft: 2}
	contextWaitCall := headTagsCallOf(t, pluginFaults{headTags: func(_ *fixturePlugin, ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}})

	timeHookCalls(timer, contextWaitCall, kitSettingsWithHookBudget(time.Millisecond))

	logLine := regexp.MustCompile(`^HeadTags took \S+ on a plain page at its slowest, ` +
		`over the hook budget of 1ms that GOPHENBERG_SDKTEST_HOOK_BUDGET sets$`)
	if timer.loopsLeft != 0 || len(timer.logLines) != 1 || !logLine.MatchString(timer.logLines[0]) {
		t.Errorf("timeHookCalls() left %d loops and logged %q, want every loop run and one line matching %s",
			timer.loopsLeft, timer.logLines, logLine)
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

func TestAHookCallThatPanicsIsLoggedOnceAndTheTimingGoesOn(t *testing.T) {
	t.Parallel()

	timer := &benchmarkRecorder{loopsLeft: 3}
	callCount := 0
	panicHeadTagsCall := headTagsCallOf(t, pluginFaults{headTags: func(*fixturePlugin, context.Context) error {
		callCount++
		panic("boom")
	}})

	timeHookCalls(timer, panicHeadTagsCall, kitSettingsWithHookBudget(time.Hour))

	want := []string{"HeadTags panicked on a plain page: boom"}
	if !slices.Equal(timer.logLines, want) || callCount != 3 {
		t.Errorf("timeHookCalls() made %d calls and logged %q, want 3 calls and %q", callCount, timer.logLines, want)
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
	if !slices.Equal(recorder.logLines, []string{want.String()}) || len(recorder.subBenchmarkNames) != 1 {
		t.Errorf("Benchmark logged %q and ran %q, want %q and the HeadTags sub-benchmark",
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
		{"a Start that fails", headlinesDir,
			headlines(pluginFaults{start: func(*fixturePlugin, context.Context) error { return errNoDatabase }}).register,
			"Benchmark timed no hook, since Start failed: no database"},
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
	var hasFailed bool

	testing.Benchmark(func(b *testing.B) {
		Benchmark(b, "testdata/head-tags", plugins.register)
		hasFailed = b.Failed()
	})

	if hasFailed {
		t.Errorf("Benchmark failed, want the HeadTags sub-benchmark skipped and no failure")
	}
	registeredPlugins := plugins.registeredPlugins()
	if len(registeredPlugins) != 1 || registeredPlugins[0].stopCount != 1 {
		t.Errorf("Benchmark registered %d plugins, want one it stopped once the timing ended", len(registeredPlugins))
	}
}

func TestBenchmarkLogsAStopThatPanicsAnswersAnErrorOrDoesNotReturn(t *testing.T) {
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
