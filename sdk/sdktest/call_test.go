// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"testing"
	"time"
)

// errNoDatabase is the error the plugins of the kit's tests answer when they want to fail.
var errNoDatabase = errors.New("no database")

func TestACallThatReturnsInTimeAnswersItsOwnError(t *testing.T) {
	t.Parallel()

	if err := errorOfCall(time.Second, func(context.Context) error { return nil }); err != nil {
		t.Errorf("errorOfCall(a call answering nil) = %v, want nil", err)
	}
	err := errorOfCall(time.Second, func(context.Context) error { return errNoDatabase })
	if !errors.Is(err, errNoDatabase) {
		t.Errorf("errorOfCall(a call answering an error) = %v, want %v", err, errNoDatabase)
	}
}

func TestACallThatPanicsAnswersThePanicText(t *testing.T) {
	t.Parallel()

	err := errorOfCall(time.Second, func(context.Context) error { panic(errNoDatabase) })

	var panicErr *panicError
	if !errors.As(err, &panicErr) || panicErr.text != "no database" {
		t.Fatalf("errorOfCall(a call panicking) = %v, want a panic error holding the text no database", err)
	}
	if got := err.Error(); got != "panicked: no database" {
		t.Errorf("Error() = %q, want %q", got, "panicked: no database")
	}
}

func TestACallThatDoesNotReturnWithinTheBudgetIsCutAtTheBudget(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	callStart := time.Now()
	err := errorOfCall(20*time.Millisecond, func(context.Context) error {
		<-release
		return nil
	})

	if !errors.Is(err, errOverBudget) {
		t.Errorf("errorOfCall(a call that never returns) = %v, want %v", err, errOverBudget)
	}
	if callDuration := time.Since(callStart); callDuration > time.Second {
		t.Errorf("errorOfCall() took %s, want it cut near the budget of 20ms", callDuration)
	}
}

func TestACallThatReturnsOnlyOnceItsContextEndsIsOverTheBudget(t *testing.T) {
	t.Parallel()

	err := errorOfCall(20*time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	})

	if !errors.Is(err, errOverBudget) {
		t.Errorf("errorOfCall(a call waiting for its context) = %v, want %v", err, errOverBudget)
	}
}

func TestTheErrorOfACallIsOverTheBudgetWhenItsContextEndedFirst(t *testing.T) {
	t.Parallel()

	doneCtx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := errorAtReturn(doneCtx, errNoDatabase); !errors.Is(err, errOverBudget) {
		t.Errorf("errorAtReturn(an ended context) = %v, want %v", err, errOverBudget)
	}
	if err := errorAtReturn(t.Context(), errNoDatabase); !errors.Is(err, errNoDatabase) {
		t.Errorf("errorAtReturn(a live context) = %v, want %v", err, errNoDatabase)
	}
}

func TestAtTheDeadlineACallKeepsTheErrorItAlreadySent(t *testing.T) {
	t.Parallel()

	errs := make(chan error, 1)
	errs <- errNoDatabase

	if err := errorAtDeadline(errs); !errors.Is(err, errNoDatabase) {
		t.Errorf("errorAtDeadline(a sent error) = %v, want %v", err, errNoDatabase)
	}
	if err := errorAtDeadline(make(chan error, 1)); !errors.Is(err, errOverBudget) {
		t.Errorf("errorAtDeadline(nothing sent) = %v, want %v", err, errOverBudget)
	}
}
