// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"cmp"
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// callChecksPerStepBudget is how many times Benchmark looks at the running hook call over the step budget.
	callChecksPerStepBudget = 100
	// noCallRunning is the value of runningCallStart while the worker of a hook call loop is between two calls.
	noCallRunning = -1
	// callOverStepBudget is the value of runningCallStart once its call ran past the step budget, which ends the loop.
	callOverStepBudget = -2
)

// benchmarkReporter is the part of a *testing.B that Benchmark reports through.
type benchmarkReporter interface {
	Helper()
	Logf(format string, args ...any)
	Skipf(format string, args ...any)
}

// hookTimer is the part of a *testing.B that the sub-benchmark of one hook method loops, logs and skips through.
type hookTimer interface {
	Loop() bool
	Logf(format string, args ...any)
	Skipf(format string, args ...any)
}

// Benchmark times each hook method the plugin in dir lists as a sub-benchmark, logging a call over the hook budget.
func Benchmark(b *testing.B, dir string, register RegisterFunc) {
	b.Helper()
	benchmarkHooks(b, dir, register, subBenchmarkRunner(b))
}

// subBenchmarkRunner returns the function that runs the timing of one hook method as a sub-benchmark of b.
func subBenchmarkRunner(b *testing.B) func(method string, timeCalls func(hookTimer)) {
	return func(method string, timeCalls func(hookTimer)) {
		b.Run(method, func(b *testing.B) { timeCalls(b) })
	}
}

// benchmarkHooks starts the plugin in dir, runs a sub-benchmark per listed hook method and stops it, skipping if none.
func benchmarkHooks(
	reporter benchmarkReporter, dir string, register RegisterFunc,
	runSubBenchmark func(method string, timeCalls func(hookTimer)),
) {
	reporter.Helper()
	kitSettings, settingsFindings := kitSettingsFrom(os.Getenv)
	for _, finding := range settingsFindings {
		reporter.Logf("%s", finding)
	}
	manifest, manifestFindings := manifestFindingsIn(dir)
	if len(manifestFindings) > 0 {
		reporter.Skipf("Benchmark timed no hook, since plugin.json breaks the rule %s, which Check names",
			manifestFindings[0].Rule)
		return
	}
	plugin, err := newPluginRun(manifest, kitSettings).pluginFromRegister(register)
	if err != nil {
		reporter.Skipf("Benchmark timed no hook, since Register failed: %v", err)
		return
	}
	runCtx, endRun := context.WithCancel(context.Background())
	defer endRun()
	startPlugin := func(context.Context) error { return plugin.Start(runCtx) }
	if err := errorOfCall(kitSettings.stepBudget, startPlugin); err != nil {
		endRun()
		stopAfterFailedStart(reporter, plugin, err, kitSettings.stepBudget)
		reporter.Skipf("Benchmark timed no hook, since Start failed: %v", err)
		return
	}
	hookCalls := listedHookCalls(plugin, manifest.Hooks)
	if len(hookCalls) == 0 {
		endRun()
		stopPlugin(reporter, plugin, "Stop", kitSettings.stepBudget)
		reporter.Skipf("Benchmark timed no hook, since the plugin lists no hook it has a method for")
		return
	}
	for _, call := range hookCalls {
		runSubBenchmark(call.method, func(timer hookTimer) { timeHookCalls(timer, call, kitSettings) })
	}
	endRun()
	stopPlugin(reporter, plugin, "Stop", kitSettings.stepBudget)
}

// timeHookCalls makes the call as timer loops, logging its last panic, its slowest call and one over the step budget.
func timeHookCalls(timer hookTimer, call listedHookCall, kitSettings kitSettings) {
	ticker := time.NewTicker(max(kitSettings.stepBudget/callChecksPerStepBudget, time.Nanosecond))
	defer ticker.Stop()
	timeHookCallsWithTicks(timer, call, kitSettings, ticker.C)
}

// timeHookCallsWithTicks times the calls as timeHookCalls does, looking at the running call at each of callCheckTicks.
func timeHookCallsWithTicks(
	timer hookTimer, call listedHookCall, kitSettings kitSettings, callCheckTicks <-chan time.Time,
) {
	timingCtx, endTiming := context.WithCancel(context.Background())
	defer endTiming()
	callLoop := newHookCallLoop()
	loopEnd := make(chan struct{})
	go func() {
		hasCallLoopReturned := false
		defer func() {
			if !hasCallLoopReturned {
				callLoop.runningCallStart.Store(callOverStepBudget)
			}
			close(loopEnd)
		}()
		callLoop.makeCalls(timingCtx, timer, call, kitSettings)
		hasCallLoopReturned = true
	}()
	isLoopEndWithinStepBudget := callLoop.isLoopEndWithinStepBudget(loopEnd, callCheckTicks, kitSettings.stepBudget)
	logLastPanic(timer, call, callLoop.lastPanic)
	if !isLoopEndWithinStepBudget {
		timer.Skipf("%s did not return within %s on %s", call.method, kitSettings.stepBudget, call.argumentText)
		return
	}
	if callLoop.slowestDuration > kitSettings.hookBudget {
		timer.Logf("%s took %s on %s at its slowest, over the hook budget of %s that %s sets",
			call.method, callLoop.slowestDuration, call.argumentText, kitSettings.hookBudget, hookBudgetSetting)
	}
}

// logLastPanic logs the last panic of the call's method, when it panicked.
func logLastPanic(timer hookTimer, call listedHookCall, lastPanic *panicError) {
	if lastPanic != nil {
		timer.Logf("%s panicked on %s: %s", call.method, call.argumentText, lastPanic.text)
	}
}

// hookCallLoop is the loop of one hook method's calls that one worker goroutine makes, and what its calls gave.
type hookCallLoop struct {
	loopStart        time.Time
	runningCallStart atomic.Int64
	slowestDuration  time.Duration
	lastPanic        *panicError
}

// newHookCallLoop returns a hook call loop that starts now, with no call running.
func newHookCallLoop() *hookCallLoop {
	callLoop := &hookCallLoop{loopStart: time.Now()}
	callLoop.runningCallStart.Store(noCallRunning)
	return callLoop
}

// makeCalls makes the call as timer loops and keeps what each call gave, until the loop ends or a call is over budget.
func (l *hookCallLoop) makeCalls(ctx context.Context, timer hookTimer, call listedHookCall, kitSettings kitSettings) {
	for timer.Loop() {
		callDuration, callPanic, isMarkedOverStepBudget := l.hookCallDuration(ctx, call, kitSettings.hookBudget)
		if isMarkedOverStepBudget || callDuration > kitSettings.stepBudget {
			l.runningCallStart.Store(callOverStepBudget)
			return
		}
		l.slowestDuration, l.lastPanic = max(l.slowestDuration, callDuration), cmp.Or(callPanic, l.lastPanic)
	}
}

// hookCallDuration makes the call in a hookBudget child of ctx, returning its duration, panic and if a check marked it.
func (l *hookCallLoop) hookCallDuration(
	ctx context.Context, call listedHookCall, hookBudget time.Duration,
) (time.Duration, *panicError, bool) {
	hookCtx, cancel := context.WithTimeout(ctx, hookBudget)
	defer cancel()
	callStart := time.Now()
	callStartOffset := int64(callStart.Sub(l.loopStart))
	l.runningCallStart.Store(callStartOffset)
	callPanic, _ := errorWithRecover(hookCtx, call.call).(*panicError)
	isMarkedOverStepBudget := !l.runningCallStart.CompareAndSwap(callStartOffset, noCallRunning)
	return time.Since(callStart), callPanic, isMarkedOverStepBudget
}

// isLoopEndWithinStepBudget waits for loopEnd and reports whether it came before a call ran past stepBudget.
func (l *hookCallLoop) isLoopEndWithinStepBudget(
	loopEnd <-chan struct{}, callCheckTicks <-chan time.Time, stepBudget time.Duration,
) bool {
	for {
		select {
		case <-loopEnd:
			return l.runningCallStart.Load() != callOverStepBudget
		case <-callCheckTicks:
			if l.isRunningCallOverStepBudget(stepBudget) {
				return false
			}
		}
	}
}

// isRunningCallOverStepBudget reports whether the running call ran past stepBudget, marking it so its worker stops.
func (l *hookCallLoop) isRunningCallOverStepBudget(stepBudget time.Duration) bool {
	callStart := l.runningCallStart.Load()
	if callStart == noCallRunning || time.Since(l.loopStart)-time.Duration(callStart) <= stepBudget {
		return false
	}
	return l.runningCallStart.CompareAndSwap(callStart, callOverStepBudget)
}

// stopAfterFailedStart stops plugin within stepBudget after a Start that answered startErr, unless Start still runs.
func stopAfterFailedStart(reporter benchmarkReporter, plugin sdk.Plugin, startErr error, stepBudget time.Duration) {
	if !errors.Is(startErr, errOverBudget) {
		stopPlugin(reporter, plugin, "Stop after the failed Start", stepBudget)
	}
}

// stopPlugin stops plugin within stepBudget and logs a Stop that broke its promise, naming the call callName.
func stopPlugin(reporter benchmarkReporter, plugin sdk.Plugin, callName string, stepBudget time.Duration) {
	if problem := callProblem(callName, errorOfCall(stepBudget, plugin.Stop), stepBudget); problem != "" {
		reporter.Logf("%s", problem)
	}
}
