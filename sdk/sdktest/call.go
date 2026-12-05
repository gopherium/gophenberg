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

// errorOfCall makes call with a context that ends at budget and returns its error, a *panicError or errOverBudget.
func errorOfCall(budget time.Duration, call func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	errs := make(chan error, 1)
	go func() {
		errs <- errorAtReturn(ctx, errorWithRecover(ctx, call))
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

// errorWithRecover makes call with ctx inside a recover and returns its error, or a *panicError when it panicked.
func errorWithRecover(ctx context.Context, call func(context.Context) error) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = &panicError{text: fmt.Sprint(value)}
		}
	}()
	return call(ctx)
}
