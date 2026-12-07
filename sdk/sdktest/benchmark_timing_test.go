// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"regexp"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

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

// childCancelContext is a context that never ends and calls onChildCancel when the cancel of a child context runs.
type childCancelContext struct {
	context.Context
	done          chan struct{}
	onChildCancel func()
}

// Done returns a channel that never closes, so a child context registers through AfterFunc.
func (c childCancelContext) Done() <-chan struct{} {
	return c.done
}

// AfterFunc returns the stop function that the cancel of a child context calls, which calls onChildCancel.
func (c childCancelContext) AfterFunc(func()) func() bool {
	return func() bool {
		c.onChildCancel()
		return true
	}
}

// sendTwoCallCheckTicks waits past stepBudget and sends two ticks, the second after the check of the first ended.
func sendTwoCallCheckTicks(stepBudget time.Duration, callCheckTicks chan<- time.Time, callChecksEnd <-chan struct{}) {
	time.Sleep(stepBudget + time.Millisecond)
	for range 2 {
		select {
		case callCheckTicks <- time.Now():
		case <-callChecksEnd:
		}
	}
}

func TestACheckAfterAHookCallReturnedWithinTheStepBudgetDoesNotEndItsTiming(t *testing.T) {
	t.Parallel()

	stepBudget := 100 * time.Millisecond
	callCheckTicks := make(chan time.Time)
	callChecksEnd := make(chan struct{})
	ctx := childCancelContext{Context: context.Background(), done: make(chan struct{}), onChildCancel: func() {
		sendTwoCallCheckTicks(stepBudget, callCheckTicks, callChecksEnd)
	}}
	timer := &benchmarkRecorder{loopsLeft: 1}
	callLoop := newHookCallLoop()
	loopEnd := make(chan struct{})
	go func() {
		defer close(loopEnd)
		callLoop.makeCalls(ctx, timer, noOpHeadTagsCall(), kitSettings{
			stepBudget: stepBudget, hookBudget: time.Hour, goroutineWait: defaultGoroutineWait,
		})
	}()

	isLoopEndWithinStepBudget := callLoop.isLoopEndWithinStepBudget(loopEnd, callCheckTicks, stepBudget)
	close(callChecksEnd)
	<-loopEnd

	if !isLoopEndWithinStepBudget || timer.loopsLeft != 0 {
		t.Errorf("isLoopEndWithinStepBudget() = %t with %d loops left after a check once the call returned, "+
			"want true and every loop run", isLoopEndWithinStepBudget, timer.loopsLeft)
	}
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

func TestAHookCallThatReturnsPastTheStepBudgetBeforeAnyCheckIsSkippedAsOneThatDidNotReturn(t *testing.T) {
	t.Parallel()

	timer := &benchmarkRecorder{loopsLeft: 3}
	callPastTheStepBudget := headTagsCallOf(t, pluginFaults{headTags: func(*fixturePlugin, context.Context) error {
		time.Sleep(20 * time.Millisecond)
		return nil
	}})
	stepBudgetBelowTheCall := kitSettings{
		stepBudget: time.Millisecond, hookBudget: time.Hour, goroutineWait: defaultGoroutineWait,
	}
	var noCallCheckTicks <-chan time.Time

	timeHookCallsWithTicks(timer, callPastTheStepBudget, stepBudgetBelowTheCall, noCallCheckTicks)

	want := "HeadTags did not return within 1ms on a plain page"
	if !slices.Equal(timer.logLines, []string{want}) || timer.skipText != want {
		t.Errorf("timeHookCallsWithTicks() logged %q and skipped with %q, want only the skip %q",
			timer.logLines, timer.skipText, want)
	}
	if timer.loopsLeft != 2 {
		t.Errorf("timeHookCallsWithTicks() left %d loops, want 2 after the call past the step budget", timer.loopsLeft)
	}
}

func TestAHookCallThatEndsItsGoroutineIsSkippedAsOneThatDidNotReturn(t *testing.T) {
	t.Parallel()

	timer := &benchmarkRecorder{loopsLeft: 3}
	goexitCall := headTagsCallOf(t, pluginFaults{headTags: func(*fixturePlugin, context.Context) error {
		runtime.Goexit()
		return nil
	}})
	var noCallCheckTicks <-chan time.Time

	timeHookCallsWithTicks(timer, goexitCall, kitSettingsWithHookBudget(time.Hour), noCallCheckTicks)

	want := "HeadTags did not return within 1s on a plain page"
	if !slices.Equal(timer.logLines, []string{want}) || timer.skipText != want {
		t.Errorf("timeHookCallsWithTicks() logged %q and skipped with %q, want only the skip %q",
			timer.logLines, timer.skipText, want)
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
