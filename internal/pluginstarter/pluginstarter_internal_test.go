// SPDX-License-Identifier: Apache-2.0

package pluginstarter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/internal/pluginstarter/noticeboard"
	"github.com/gopherium/gophenberg/sdk/rules"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

// writeProgram writes a shell script called name into a folder of its own and returns that folder.
func writeProgram(t *testing.T, name, script string) string {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return folder
}

func TestAFolderHalfWrittenIsRemoved(t *testing.T) {
	t.Parallel()

	folder := filepath.Join(t.TempDir(), "hello")

	err := writeFolder(folder, map[string]string{"plugin": "a file", "plugin/plugin.go": "a file below it"})

	if err == nil {
		t.Error("writeFolder() error = nil, want why a file was not written")
	}
	if _, statErr := os.Stat(folder); !os.IsNotExist(statErr) {
		t.Errorf("writeFolder() left the folder (%v), want it removed", statErr)
	}
}

func TestTheStarterIsThePluginItsNamesSay(t *testing.T) {
	t.Parallel()

	plugin, err := noticeboard.Register(sdktest.Deps(t, starterFolder))

	if err != nil || plugin.ID() != starter.ID {
		t.Fatalf("Register() = %v, %v, want the plugin %s", plugin, err, starter.ID)
	}
	if got := starter.packageName(); got != starterFolder {
		t.Errorf("packageName() = %q, want %s", got, starterFolder)
	}
}

func TestTheLongestIDFillsTheLongestNamePostgreSQLTakes(t *testing.T) {
	t.Parallel()

	const longestPostgresName = 63

	if got := len(rules.MigrationVersionTable(strings.Repeat("a", maxIDLength))); got != longestPostgresName {
		t.Errorf("the version table of an id of %d characters has %d, want %d", maxIDLength, got, longestPostgresName)
	}
}

func TestTidyRunsInTheFolderOfThePluginWithNoWorkspace(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("PATH", writeProgram(t, "go", `echo "$@ $GOWORK $GOFLAGS" > arguments`))

	err := Tidy(t.Context(), folder, []string{"GOWORK=/srv/go.work", "GOFLAGS=-v"})

	arguments, readErr := os.ReadFile(filepath.Join(folder, "arguments"))
	if err != nil || readErr != nil || string(arguments) != "mod tidy off -v\n" {
		t.Errorf("Tidy() ran go %q (%v, %v), want mod tidy with no workspace", arguments, err, readErr)
	}
}

func TestTidyAnswersWhatGoSaysWhenItFails(t *testing.T) {
	t.Setenv("PATH", writeProgram(t, "go", "echo 'dial tcp: no such host' >&2\nexit 1\n"))

	err := Tidy(t.Context(), t.TempDir(), nil)

	if err == nil || err.Error() != "exit status 1\ndial tcp: no such host" {
		t.Errorf("Tidy() error = %v, want the code and what Go said", err)
	}
}

func TestTidySaysThatGoIsMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	err := Tidy(t.Context(), t.TempDir(), nil)

	if err == nil || !strings.Contains(err.Error(), "executable file not found") || strings.HasSuffix(err.Error(), "\n") {
		t.Errorf("Tidy() error = %v, want that go is not found", err)
	}
}
