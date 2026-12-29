// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"context"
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

// checkProgram rejects the new program in programFile when it fails its own check and the running program does not.
func (s Site) checkProgram(ctx context.Context, programFile string) error {
	output, err := s.runCheck(ctx, programFile)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if _, runningErr := s.runCheck(ctx, s.layout().Binary(s.Job.RunningBuild)); runningErr != nil {
		s.report("the new program fails its check, and so does the running one, so the plugins may be fine: %s", output)
		return nil
	}
	return fmt.Errorf("pluginbuild: the new program fails its check, which the running one passes: %s: %w", output, err)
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
