// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// serverStopErrorPrefix is the text serverStopError puts before the error of a run a server stop cut short.
const serverStopErrorPrefix = "the server stopped while the scheduled backup ran, and the backup runs again after " +
	"the restart, so if the host stops the site when nobody visits, have the host's cron call the cron address: "

func TestServerStopErrorNamesTheStopWhenTheServerCutTheRun(t *testing.T) {
	t.Parallel()

	got := serverStopError(canceledContext(t), errReadCanceled)

	want := serverStopErrorPrefix + errReadCanceled.Error()
	if fmt.Sprint(got) != want || !errors.Is(got, context.Canceled) {
		t.Errorf("serverStopError() of a run the server cut = %v, want %q that still wraps the cancel error", got, want)
	}
}

func TestServerStopErrorLeavesEveryOtherErrorAsItIs(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		ctx context.Context
		err error
	}{
		"no error under a canceled context":   {canceledContext(t), nil},
		"an error past a deadline":            {contextPastDeadline(t), errReadPastDeadline},
		"an error under a context still live": {t.Context(), errRead},
	} {
		if got := serverStopError(tc.ctx, tc.err); got != tc.err {
			t.Errorf("serverStopError() with %s = %v, want %v as it is", name, got, tc.err)
		}
	}
}
