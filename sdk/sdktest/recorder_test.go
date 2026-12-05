// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"testing"
)

// failure is one failure a recorder kept: its text and the function a real test would blame for it.
type failure struct {
	text           string
	blamedFunction string
}

// recorder is a [testing.TB] that keeps each failure it is told about and goes on.
type recorder struct {
	testing.TB
	mu              sync.Mutex
	helperFunctions []string
	failures        []failure
}

// callerFunctions returns the names of the functions on the stack, from the caller of the function that asks.
func callerFunctions() []string {
	programCounters := make([]uintptr, 32)
	frames := runtime.CallersFrames(programCounters[:runtime.Callers(3, programCounters)])
	var functions []string
	for {
		frame, hasMore := frames.Next()
		functions = append(functions, frame.Function)
		if !hasMore {
			return functions
		}
	}
}

// Helper marks the function that called it as one no failure is blamed on, as a real test does.
func (r *recorder) Helper() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.helperFunctions = append(r.helperFunctions, callerFunctions()[0])
}

// Errorf keeps the failure.
func (r *recorder) Errorf(format string, args ...any) {
	r.addFailure(fmt.Sprintf(format, args...), callerFunctions())
}

// Fatalf keeps the failure and returns, where a real test would stop.
func (r *recorder) Fatalf(format string, args ...any) {
	r.addFailure(fmt.Sprintf(format, args...), callerFunctions())
}

// addFailure adds the failure text, blaming the nearest of callers that no Helper call marked, as a real test does.
func (r *recorder) addFailure(text string, callers []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	nonHelperIndex := slices.IndexFunc(callers, func(function string) bool {
		return !slices.Contains(r.helperFunctions, function)
	})
	r.failures = append(r.failures, failure{text: text, blamedFunction: callers[max(nonHelperIndex, 0)]})
}

// failureTexts returns the text of each failure kept so far, in order.
func (r *recorder) failureTexts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	texts := make([]string, len(r.failures))
	for i := range r.failures {
		texts[i] = r.failures[i].text
	}
	return texts
}

// blamedFunctions returns the function each failure kept so far is blamed on, in order.
func (r *recorder) blamedFunctions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	functions := make([]string, len(r.failures))
	for i := range r.failures {
		functions[i] = r.failures[i].blamedFunction
	}
	return functions
}
