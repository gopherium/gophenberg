// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
)

// enterAuthorFolder moves the test into an empty folder where go runs script, and returns the folder.
func enterAuthorFolder(t *testing.T, script string) string {
	t.Helper()
	programFolder, authorFolder := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(programFolder, "go"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", programFolder)
	t.Chdir(authorFolder)
	return authorFolder
}

func TestPluginCreateOffersTheModulePathAndTheName(t *testing.T) {
	t.Parallel()

	got := testkit.Run(t, Program(testkit.Getenv(nil), noPlugins), "", "help", "plugin:create")

	want := strings.Join([]string{
		"write the files of a new plugin into a folder of its own, on your own computer",
		"",
		"Usage:",
		"  gophenberg plugin:create [flags] <id>",
		"",
		"Flags:",
		"  -module path",
		"    \tthe path of the plugin's Go module, which is the address of its repository without https://, " +
			"example.com/<id> when left out",
		"  -name text",
		"    \tthe text the admin shows as the plugin's name, the words of the id when left out",
		"",
	}, "\n")
	if got.Code != gonsole.ExitDone || got.Stdout != want || got.Stderr != "" {
		t.Errorf("help plugin:create = %d, stdout %q, stderr %q, want 0 and\n%s", got.Code, got.Stdout, got.Stderr, want)
	}
}

func TestPluginCreateWritesThePluginAndSaysWhatToRunNext(t *testing.T) {
	const sourceAdvice = ", name the folder with the source of Gophenberg"
	for name, tc := range map[string]struct{ stamp, wantAdvice, wantFlag string }{
		"a release":           {stamp: officialStamp},
		"a build from source": {wantAdvice: sourceAdvice, wantFlag: " -core FOLDER"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := enterAuthorFolder(t, "echo \"$@\" > go.sum\n")
			program := commandLine(testkit.Getenv(nil), binary{stamp: tc.stamp}, &exitCodes{})

			got := testkit.Run(t, program, "", "plugin:create", "events-pro")

			want := "The plugin events-pro is in the folder events-pro. To run it on a site of its own" + tc.wantAdvice + `:

  cd events-pro
  gophenberg dev` + tc.wantFlag + `

Its README.md says how to try it, how to test it and what to change before you publish it.
`
			if got.Code != gonsole.ExitDone || got.Stdout != want || got.Stderr != "Getting the Go modules the plugin needs.\n" {
				t.Errorf("plugin:create = %d, stdout %q, stderr %q, want 0 and\n%s", got.Code, got.Stdout, got.Stderr, want)
			}
			if goSum, err := os.ReadFile(filepath.Join(folder, "events-pro", "go.sum")); string(goSum) != "mod tidy\n" {
				t.Errorf("plugin:create ran go %q (%v), want mod tidy in the folder of the plugin", goSum, err)
			}
		})
	}
}

func TestPluginCreateTakesAModulePathAndAName(t *testing.T) {
	folder := enterAuthorFolder(t, "")

	got := testkit.Run(t, Program(testkit.Getenv(nil), noPlugins), "", "plugin:create", "hello",
		"-module", "github.com/maria/hello", "-name", "Good morning")

	manifest, err := os.ReadFile(filepath.Join(folder, "hello", "plugin.json"))
	if got.Code != gonsole.ExitDone || err != nil {
		t.Fatalf("plugin:create = %d with stderr %q (%v), want 0 and a plugin.json", got.Code, got.Stderr, err)
	}
	for _, want := range []string{`"name": "Good morning"`, `"backend": "github.com/maria/hello"`} {
		if !strings.Contains(string(manifest), want) {
			t.Errorf("plugin.json does not hold %s:\n%s", want, manifest)
		}
	}
}

func TestPluginCreateFailsAndLeavesTheFilesWhenGoDoesNotGetTheModules(t *testing.T) {
	for name, tc := range map[string]struct {
		script, wantReason string
		isStopped          bool
	}{
		"no network": {script: "echo 'dial tcp: no such host' >&2\nexit 1\n",
			wantReason: "exit status 1\ngophenberg: dial tcp: no such host"},
		"Ctrl+C that go sees first":          {script: "kill -INT $$\n", wantReason: "signal: interrupt"},
		"Ctrl+C that the program sees first": {isStopped: true, wantReason: "context canceled"},
	} {
		t.Run(name, func(t *testing.T) {
			folder := enterAuthorFolder(t, tc.script)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tc.isStopped {
				cancel()
			}
			var stdout, stderr strings.Builder

			code := Program(testkit.Getenv(nil), noPlugins).Run(
				ctx, []string{"plugin:create", "hello"}, strings.NewReader(""), &stdout, &stderr)

			wantStderr := "Getting the Go modules the plugin needs.\ngophenberg: go mod tidy: " + tc.wantReason + `
gophenberg: The files are written. Run go mod tidy in the folder hello before you test the plugin
`
			if code != gonsole.ExitFailed || stdout.String() != "" || stderr.String() != wantStderr {
				t.Errorf("plugin:create = %d, stdout %q, stderr %q, want %d, nothing and %q", code, stdout.String(),
					stderr.String(), gonsole.ExitFailed, wantStderr)
			}
			if _, err := os.Stat(filepath.Join(folder, "hello", "plugin.go")); err != nil {
				t.Errorf("plugin:create left no plugin.go: %v", err)
			}
		})
	}
}

func TestPluginCreateRejectsTheIDOfAPluginOfThisProgram(t *testing.T) {
	folder := enterAuthorFolder(t, "")

	got := testkit.Run(t, Program(testkit.Getenv(nil), listOf(idle("feed"))), "", "plugin:create", "feed")

	want := "gophenberg: this program has a plugin feed already, so pick another id\n"
	if got.Code != gonsole.ExitFailed || got.Stdout != "" || got.Stderr != want {
		t.Errorf("plugin:create feed = %d, stdout %q, stderr %q, want %d and %q", got.Code, got.Stdout, got.Stderr,
			gonsole.ExitFailed, want)
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 0 {
		t.Errorf("plugin:create feed wrote %v (%v), want nothing", entries, err)
	}
}
