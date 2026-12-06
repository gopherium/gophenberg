// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"
)

// timeLimitErrorPrefix is the text timeLimitError puts before the error that cut a run past its time limit.
const timeLimitErrorPrefix = "the scheduled backup ran past GOPHENBERG_SQLITE_BACKUP_TIME_LIMIT, " +
	"so raise it for a large file: "

var (
	// errReadPastDeadline is the failure of a fingerprint read its deadline cut, wrapped as dbkit wraps it.
	errReadPastDeadline = fmt.Errorf("dbkit: begin the fingerprint read: %w", context.DeadlineExceeded)
	// errReadCanceled is the failure of a fingerprint read its caller stopped, wrapped as dbkit wraps it.
	errReadCanceled = fmt.Errorf("dbkit: begin the fingerprint read: %w", context.Canceled)
)

// contextPastDeadline returns a context whose deadline passed a second ago.
func contextPastDeadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	t.Cleanup(cancel)
	return ctx
}

// canceledContext returns a context its caller canceled, with no deadline.
func canceledContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestTimeLimitErrorNamesTheSettingWhenTheContextPassedItsDeadline(t *testing.T) {
	t.Parallel()

	names := settingsEnv(testkit.Getenv(nil))

	got := timeLimitError(contextPastDeadline(t), names, errReadPastDeadline)

	want := timeLimitErrorPrefix + errReadPastDeadline.Error()
	if fmt.Sprint(got) != want || !errors.Is(got, context.DeadlineExceeded) {
		t.Errorf("timeLimitError() past the deadline = %v, want %q that still wraps the deadline error", got, want)
	}
}

func TestTimeLimitErrorNamesTheSettingWhenARunPastItsDeadlineReturnsNoError(t *testing.T) {
	t.Parallel()

	names := settingsEnv(testkit.Getenv(nil))

	got := timeLimitError(contextPastDeadline(t), names, nil)

	want := timeLimitErrorPrefix + context.DeadlineExceeded.Error()
	if fmt.Sprint(got) != want || !errors.Is(got, context.DeadlineExceeded) {
		t.Errorf("timeLimitError() with no error past the deadline = %v, want %q that wraps the deadline error",
			got, want)
	}
}

func TestTimeLimitErrorLeavesEveryOtherErrorAsItIs(t *testing.T) {
	t.Parallel()

	names := settingsEnv(testkit.Getenv(nil))
	for name, tc := range map[string]struct {
		ctx context.Context
		err error
	}{
		"a canceled context":                  {canceledContext(t), errReadCanceled},
		"no error under a canceled context":   {canceledContext(t), nil},
		"an error under a context still live": {t.Context(), errRead},
	} {
		if got := timeLimitError(tc.ctx, names, tc.err); got != tc.err {
			t.Errorf("timeLimitError() with %s = %v, want %v as it is", name, got, tc.err)
		}
	}
}
