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

// wrappingError is an error whose Error and Unwrap methods read its cause through the pointer.
type wrappingError struct {
	cause error
}

// Error returns the text of the cause, panicking on a nil receiver.
func (e *wrappingError) Error() string {
	return e.cause.Error()
}

// Unwrap returns the cause, panicking on a nil receiver.
func (e *wrappingError) Unwrap() error {
	return e.cause
}

// nilPointerError returns a nil *wrappingError as an error, which is not nil and panics in each of its methods.
func nilPointerError() error {
	var nilWrappingErr *wrappingError
	return nilWrappingErr
}

// everyTargetError is an error whose Is method answers yes for every target, the kit's own errors among them.
type everyTargetError struct{}

// Error returns the text no database.
func (everyTargetError) Error() string {
	return "no database"
}

// Is reports that the error matches target, whatever target is.
func (everyTargetError) Is(error) bool {
	return true
}

func TestACallThatReturnsInTimeAnswersTheTextOfItsError(t *testing.T) {
	t.Parallel()

	if err := errorOfCall(time.Second, func(context.Context) error { return nil }); err != nil {
		t.Errorf("errorOfCall(a call answering nil) = %v, want nil", err)
	}
	err := errorOfCall(time.Second, func(context.Context) error { return errNoDatabase })
	if err == nil || err.Error() != "no database" {
		t.Errorf("errorOfCall(a call answering an error) = %v, want an error reading no database", err)
	}
}

func TestAnErrorWhoseMethodsPanicOrMatchEveryTargetIsReadAsTheErrorTheCallAnswered(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		answeredErr error
		problem     string
	}{
		{"a nil error pointer", nilPointerError(), "Stop answered the error: <nil>"},
		{"an error that matches every target", everyTargetError{}, "Stop answered the error: no database"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := errorOfCall(time.Second, func(context.Context) error { return testCase.answeredErr })

			if problem := callProblem("Stop", err, time.Second); problem != testCase.problem {
				t.Errorf("callProblem(%s) = %q, want %q", testCase.name, problem, testCase.problem)
			}
		})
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
