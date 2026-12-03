// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// errOverBudget is the error of a call of plugin code that did not return within its budget.
var errOverBudget = errors.New("sdktest: the call did not return within its budget")

// panicError is the error of a call of plugin code that panicked, holding the text of the panic.
type panicError struct {
	text string
}

// Error returns the text of the panic after the word panicked.
func (e *panicError) Error() string {
	return "panicked: " + e.text
}

// answeredError is the error of a call of plugin code that answered an error, holding the text of that error.
type answeredError struct {
	text string
}

// Error returns the text of the error the call answered.
func (e *answeredError) Error() string {
	return e.text
}

// answeredErrorOf returns an *answeredError holding the text of err as fmt prints it, or nil when err is nil.
func answeredErrorOf(err error) error {
	if err == nil {
		return nil
	}
	return &answeredError{text: fmt.Sprint(err)}
}

// errorOfCall makes call with a context ending at budget and returns its *answeredError, *panicError or errOverBudget.
func errorOfCall(budget time.Duration, call func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	errs := make(chan error, 1)
	go func() {
		errs <- errorAtReturn(ctx, errorWithRecover(ctx, func(callCtx context.Context) error {
			return answeredErrorOf(call(callCtx))
		}))
	}()
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		return errorAtDeadline(errs)
	}
}

// errorAtReturn returns err, or errOverBudget when ctx ended before the call that answered err returned.
func errorAtReturn(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errOverBudget
	}
	return err
}

// errorAtDeadline returns the error the call already sent on errs, or errOverBudget when it sent none.
func errorAtDeadline(errs <-chan error) error {
	select {
	case err := <-errs:
		return err
	default:
		return errOverBudget
	}
}

// callProblem returns how the call name that answered err within stepBudget broke its promise, or "" for nil.
func callProblem(name string, err error, stepBudget time.Duration) string {
	var panicErr *panicError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &panicErr):
		return name + " panicked: " + panicErr.text
	case errors.Is(err, errOverBudget):
		return fmt.Sprintf("%s did not return within %s", name, stepBudget)
	default:
		return name + " answered the error: " + err.Error()
	}
}

// errorWithRecover makes call with ctx inside a recover and returns its error, or a *panicError when it panicked.
func errorWithRecover(ctx context.Context, call func(context.Context) error) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = &panicError{text: fmt.Sprint(value)}
		}
	}()
	return call(ctx)
}
