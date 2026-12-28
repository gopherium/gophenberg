// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/link"
	"github.com/gopherium/framework/pluginkit/link/compile"

	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/internal/wiring"
)

// releaseCommit is the commit the program of a test release names.
const releaseCommit = "4c3ba6000f6e3b3a1a9d2c8f7e5b4a3c2d1e0f9a"

// startWait is how long a test waits for a program it started to run.
const startWait = 10 * time.Second

// storeCall is what a stand-in for compile.WriteStore was called with.
type storeCall struct {
	source compile.StoreSource
	folder string
}

// runTool runs storetool in process and returns its exit code, its standard error and each store it asked for.
func runTool(t *testing.T, writeErr error, args ...string) (int, string, []storeCall) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var calls []storeCall
	writeStore := func(ctx context.Context, source compile.StoreSource, folder string) error {
		calls = append(calls, storeCall{source: source, folder: folder})
		cancel()
		if ctx.Err() == nil {
			t.Error("what stops storetool does not stop the writing of the store")
		}
		return writeErr
	}
	var stderr strings.Builder
	code := run(ctx, args, &stderr, writeStore)
	return code, stderr.String(), calls
}

// writeProgram writes a shell script that stands in for a release program into dir and returns its path.
func writeProgram(t *testing.T, dir, script string) string {
	t.Helper()
	path := filepath.Join(dir, "gophenberg")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
	return path
}

// aboutScript returns a script that answers about -json as the build called buildName, and fails for anything else.
func aboutScript(buildName string) string {
	return fmt.Sprintf(`test "$*" = "about -json" && echo '{"version":%q,"build_name":%q,"commit":%q,"stamp":"official"}'`,
		version.Version(), buildName, releaseCommit)
}

func TestRunMakesTheStoreOfWhatTheProgramSaysItIs(t *testing.T) {
	programFile := writeProgram(t, t.TempDir(), aboutScript(version.Version()))

	code, stderr, calls := runTool(t, nil, "-program", programFile, "-out", "dist/store")

	want := []storeCall{{folder: "dist/store", source: compile.StoreSource{
		ProgramFile: programFile, ModuleFolder: ".", Version: version.Version(), Commit: releaseCommit,
		Wiring: wiring.Release, ExtraPackages: []string{"std"},
		Variables: []link.Variable{
			{Name: version.StampVariable, Value: "official"},
			{Name: version.CommitVariable, Value: releaseCommit},
			{Name: version.BuildNameVariable},
		},
	}}}
	if code != 0 || stderr != "" || !reflect.DeepEqual(calls, want) {
		t.Errorf("run() = %d, %q after asking for the stores %+v, want 0, nothing said and %+v", code, stderr, calls, want)
	}
}

func TestRunRejectsAProgramThatIsNotTheReleaseOfThisSource(t *testing.T) {
	for name, tc := range map[string]struct{ script, wantBuildName string }{
		"a program with plugins linked in": {
			script:        aboutScript(version.Version() + "-plugins-3fa9c1d2e4b7"),
			wantBuildName: version.Version() + "-plugins-3fa9c1d2e4b7",
		},
		"a program of another version":  {script: aboutScript("99.0.0"), wantBuildName: "99.0.0"},
		"a program that names no build": {script: `echo '{"version":"0.1.0"}'`},
		"a program that writes no JSON": {script: "echo Gophenberg"},
	} {
		t.Run(name, func(t *testing.T) {
			programFile := writeProgram(t, t.TempDir(), tc.script)

			code, stderr, calls := runTool(t, nil, "-program", programFile, "-out", "dist/store")

			want := fmt.Sprintf("storetool: %s is the build %q, and a store is made from the build %q of this source\n",
				programFile, tc.wantBuildName, version.Version())
			if code != 1 || stderr != want || calls != nil {
				t.Errorf("run() = %d, %q after asking for the stores %+v, want 1, %q and none", code, stderr, calls, want)
			}
		})
	}
}

func TestRunNamesAProgramThatDoesNotAnswer(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "gophenberg")
	failingFile := writeProgram(t, t.TempDir(), "exit 3")

	for programFile, reason := range map[string]string{
		missingFile: "no such file or directory", failingFile: "exit status 3",
	} {
		code, stderr, calls := runTool(t, nil, "-program", programFile, "-out", "dist/store")

		if code != 1 || !strings.HasPrefix(stderr, "storetool: "+programFile+" about -json failed: ") ||
			!strings.Contains(stderr, reason) || calls != nil {
			t.Errorf("run() = %d, %q after asking for the stores %+v, want 1, %s named with %q and none", code, stderr,
				calls, programFile, reason)
		}
	}
}

func TestRunStartsTheFileOfThatNameInTheFolderAndNoneOfThePATH(t *testing.T) {
	installedFolder, repository := t.TempDir(), t.TempDir()
	writeProgram(t, installedFolder, aboutScript("99.0.0"))
	writeProgram(t, repository, aboutScript(version.Version()))
	t.Chdir(repository)

	for _, searchPath := range []string{installedFolder, t.TempDir()} {
		t.Setenv("PATH", searchPath)

		code, stderr, calls := runTool(t, nil, "-program", "gophenberg", "-out", "dist/store")

		if code != 0 || len(calls) != 1 || calls[0].source.ProgramFile != "gophenberg" {
			t.Errorf("run() = %d, %q after asking for the stores %+v, want 0 and one of the file gophenberg", code, stderr,
				calls)
		}
	}
}

func TestRunSaysWhyThereIsNoStore(t *testing.T) {
	programFile := writeProgram(t, t.TempDir(), aboutScript(version.Version()))

	code, stderr, _ := runTool(t, errors.New("compile: no space left"), "-program", programFile, "-out", "dist/store")

	if code != 1 || stderr != "storetool: compile: no space left\n" {
		t.Errorf("run() = %d, %q, want 1 and the reason", code, stderr)
	}
}

func TestRunShowsItsFlagsWhenMisused(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want int
	}{
		"no flags":        {want: 2},
		"no folder":       {args: []string{"-program", "dist/gophenberg"}, want: 2},
		"no program":      {args: []string{"-out", "dist/store"}, want: 2},
		"an extra word":   {args: []string{"-program", "dist/gophenberg", "-out", "dist/store", "now"}, want: 2},
		"an unknown flag": {args: []string{"-platform", "linux/amd64"}, want: 2},
		"a call for help": {args: []string{"-h"}, want: 0},
	} {
		code, stderr, calls := runTool(t, nil, tc.args...)

		if code != tc.want || !strings.Contains(stderr, "-program file") || !strings.Contains(stderr, "-out folder") ||
			calls != nil {
			t.Errorf("%s: run() = %d, %q after asking for the stores %+v, want %d, both flags shown and none", name, code,
				stderr, calls, tc.want)
		}
	}
}

func TestMainBinaryEndsWhenItIsToldToStop(t *testing.T) {
	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "storetool")

	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		dir := t.TempDir()
		programFile := writeProgram(t, dir, `: > "$0.started" && exec sleep 60`)
		var stderr strings.Builder
		cmd := exec.CommandContext(t.Context(), binary, "-program", programFile, "-out", filepath.Join(dir, "store"))
		cmd.Env, cmd.Stderr = env, &stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("starting storetool: %v", err)
		}
		waitForFile(t, programFile+".started")

		if err := cmd.Process.Signal(sig); err != nil {
			t.Fatalf("sending %s: %v", sig, err)
		}
		_ = cmd.Wait()

		if code := cmd.ProcessState.ExitCode(); code != 1 || !strings.Contains(stderr.String(), "about -json failed") {
			t.Errorf("storetool after %s = %d, %q, want 1 and what it was doing", sig, code, stderr.String())
		}
	}
}

// waitForFile returns once path exists, and fails the test when it does not within startWait.
func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(startWait); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			return
		}
	}
	t.Fatalf("%s is still missing after %s", path, startWait)
}
