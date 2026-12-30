// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"testing"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/updater"
)

func TestACommandWhoseSwitchStandsAsksForTheRestartAlthoughAStepAfterItFailed(t *testing.T) {
	t.Parallel()

	exits := &exitCodes{}
	run := exits.keep(func(context.Context, gonsole.Call) error {
		return updater.SwitchedError{BuildName: "99.0.0", Err: errSettings}
	})

	err := run(t.Context(), gonsole.Call{})

	if code := exits.of(gonsole.ExitFailed); code != exitRestart || !errors.Is(err, errSettings) {
		t.Errorf("the command ends with %v and the exit code %d, want %v and %d", err, code, errSettings, exitRestart)
	}
}
