// SPDX-License-Identifier: Apache-2.0

// Command storetool makes the store of a release, from which a server without Go links plugins into its program.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/gopherium/framework/pluginkit/link"
	"github.com/gopherium/framework/pluginkit/link/compile"

	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/internal/wiring"
)

// storeWriter writes the store of source into the new folder, as compile.WriteStore does.
type storeWriter func(ctx context.Context, source compile.StoreSource, folder string) error

// main makes the store the arguments ask for, until an interrupt, a terminate or a hangup, and exits with its code.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	code := run(ctx, os.Args[1:], os.Stderr, compile.WriteStore)
	stop()
	os.Exit(code)
}

// run makes the store args ask for with writeStore and returns the exit code: 0 done, 1 failed, 2 misused.
func run(ctx context.Context, args []string, stderr io.Writer, writeStore storeWriter) int {
	flags := flag.NewFlagSet("storetool", flag.ContinueOnError)
	flags.SetOutput(stderr)
	programFile := flags.String("program", "", "the release program make build-release wrote, a `file`")
	storeFolder := flags.String("out", "", "the new `folder` the store is written into")
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return 2
	case *programFile == "" || *storeFolder == "" || flags.NArg() > 0:
		flags.Usage()
		return 2
	}
	source, err := storeSource(ctx, *programFile)
	if err == nil {
		err = writeStore(ctx, source, *storeFolder)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "storetool:", err)
		return 1
	}
	return 0
}

// aboutFacts is what about -json of a program says it is.
type aboutFacts struct {
	Version   string `json:"version"`
	BuildName string `json:"build_name"`
	Commit    string `json:"commit"`
	Stamp     string `json:"stamp"`
}

// storeSource returns what the store of programFile is made from, rejecting a build not named after this version.
func storeSource(ctx context.Context, programFile string) (compile.StoreSource, error) {
	cmd := exec.CommandContext(ctx, programFile, "about", "-json")
	cmd.Path, cmd.Err = programFile, nil
	out, err := cmd.Output()
	if err != nil {
		return compile.StoreSource{}, fmt.Errorf("%s about -json failed: %w", programFile, err)
	}
	var facts aboutFacts
	_ = json.Unmarshal(out, &facts)
	if facts.BuildName != version.Version() {
		return compile.StoreSource{}, fmt.Errorf("%s is the build %q, and a store is made from the build %q of this source",
			programFile, facts.BuildName, version.Version())
	}
	return compile.StoreSource{
		ProgramFile: programFile, ModuleFolder: ".", Version: facts.Version, Commit: facts.Commit,
		Wiring: wiring.Release, ExtraPackages: []string{"std"},
		Variables: []link.Variable{
			{Name: version.StampVariable, Value: facts.Stamp},
			{Name: version.CommitVariable, Value: facts.Commit},
			{Name: version.BuildNameVariable},
		},
	}, nil
}
