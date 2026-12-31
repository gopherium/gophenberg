// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"context"
	"os/exec"
	"runtime"
	"slices"
)

// toolchain runs the go command of the author's computer, its temporary files in tempFolder.
type toolchain struct {
	environ    []string
	tempFolder string
}

// command returns the go command with args in folder, killed with all it started once ctx ends.
func (t toolchain) command(ctx context.Context, folder string, args ...string) *exec.Cmd {
	command := groupCommand(ctx, "go", args...)
	command.Dir = folder
	command.Env = append(slices.Clone(t.environ), "GOWORK=off", "GO111MODULE=on", "CGO_ENABLED=0", "GOOS="+runtime.GOOS,
		"GOARCH="+runtime.GOARCH, "GOTMPDIR="+t.tempFolder)
	return command
}
