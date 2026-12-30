// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk"
)

// outputWait is the wait for the output of a checked program that ended while a process it started keeps it open.
const outputWait = 5 * time.Second

// checkManifest rejects a plugin that needs another plugin or does not run on PostgreSQL.
func checkManifest(manifest wire.Manifest) error {
	for _, id := range slices.Sorted(maps.Keys(manifest.Requires)) {
		if id != "gophenberg" {
			return fmt.Errorf("pluginbuild: %s needs the plugin %s, and no command installs a plugin that needs another one "+
				"yet", manifest.ID, id)
		}
	}
	if len(manifest.Engines) > 0 && !slices.Contains(manifest.Engines, string(sdk.Postgres)) {
		return fmt.Errorf("pluginbuild: %s does not run on PostgreSQL, the database of this site", manifest.ID)
	}
	return nil
}

// checkProgram rejects the new program in programFile unless it passes its check or the running program fails it too.
func (s Site) checkProgram(ctx context.Context, programFile string) error {
	output, err := s.runCheck(ctx, programFile)
	if err == nil {
		return nil
	}
	if !isExitError(err) {
		return fmt.Errorf("pluginbuild: the check of the new program did not finish: %w", err)
	}
	_, runningErr := s.runCheck(ctx, s.layout().Binary(s.Job.RunningBuild))
	switch {
	case runningErr == nil:
		return fmt.Errorf("pluginbuild: the new program fails its check, which the running one passes: %s: %w", output, err)
	case !isExitError(runningErr):
		return fmt.Errorf("pluginbuild: the new program fails its check: %s, and the check of the running one did not "+
			"finish: %w", output, runningErr)
	}
	s.report("the new program fails its check, and so does the running one, so the plugins may be fine: %s", output)
	return nil
}

// isExitError reports whether err says how a program ended, by an exit code or a signal.
func isExitError(err error) bool {
	_, isExit := errors.AsType[*exec.ExitError](err)
	return isExit
}

// runCheck runs the check command of the program in programFile within the verify timeout and returns what it printed.
func (s Site) runCheck(ctx context.Context, programFile string) (string, error) {
	checkCtx, cancel := context.WithTimeout(ctx, s.Job.Settings.VerifyTimeout)
	defer cancel()
	cmd := exec.CommandContext(checkCtx, programFile, "check")
	cmd.WaitDelay = outputWait
	output, err := cmd.CombinedOutput()
	if checkCtx.Err() != nil {
		err = checkCtx.Err()
	}
	return strings.TrimSpace(string(output)), err
}
