// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/version"
)

func TestDevOffersAnotherSourceAndANewSite(t *testing.T) {
	t.Parallel()

	got := testkit.Run(t, Program(testkit.Getenv(nil), noPlugins), "", "help", "dev")

	want := strings.Join([]string{
		"run the plugin in this folder on a site of its own, on your own computer",
		"",
		"Usage:",
		"  gophenberg dev [flags]",
		"",
		"Flags:",
		"  -core folder",
		"    \tthe folder with the source of Gophenberg to build the site from, needed when this program is no release",
		"  -reset",
		"    \tdelete the content of the site and start with a new one",
		"",
	}, "\n")
	if got.Code != gonsole.ExitDone || got.Stdout != want || got.Stderr != "" {
		t.Errorf("help dev = %d, stdout %q, stderr %q, want 0 and\n%s", got.Code, got.Stdout, got.Stderr, want)
	}
}

func TestDevOutsideTheFolderOfAPluginSaysWhereToRunIt(t *testing.T) {
	t.Parallel()

	got := testkit.Run(t, Program(testkit.Getenv(nil), noPlugins), "", "dev", "-reset")

	want := "gophenberg: no go.mod in this folder, so there is no plugin to run. Go to the folder of a plugin, or write " +
		"a new one with gophenberg plugin:create\n"
	if got.Code != gonsole.ExitFailed || got.Stdout != "" || got.Stderr != want {
		t.Errorf("dev = %d, stdout %q, stderr %q, want %d and %q", got.Code, got.Stdout, got.Stderr, gonsole.ExitFailed,
			want)
	}
}

func TestMainBinaryEndsDevByItselfWhenNobodyReadsItsOutput(t *testing.T) {
	t.Parallel()

	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "gophenberg")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("opening a pipe: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("closing the reading end: %v", err)
	}
	cmd := exec.CommandContext(t.Context(), binary, "dev")
	cmd.Dir, cmd.Env, cmd.Stderr = t.TempDir(), env, writer

	err = errors.Join(cmd.Run(), writer.Close())

	if code := cmd.ProcessState.ExitCode(); code != gonsole.ExitFailed {
		t.Errorf("gophenberg dev = %v, want exit code %d and no end by a signal", err, gonsole.ExitFailed)
	}
}

func TestTheRecordedVersionOfAPluginComesFromTheDatabaseOfItsSite(t *testing.T) {
	t.Parallel()

	databasePath := migratedSQLiteFile(t)
	const notesVersion = "2:0f1e2d"
	records := sqlite.NewPluginStore(openSQLiteFile(t, databasePath))
	if err := records.Record(t.Context(), "notes", notesVersion); err != nil {
		t.Fatalf("recording the version of notes: %v", err)
	}

	for pluginID, want := range map[string]string{"notes": notesVersion, "links": ""} {
		got, err := recordedPluginVersion(t.Context(), sqlitePrefix+databasePath, pluginID)
		if err != nil || got != want {
			t.Errorf("recordedPluginVersion(%s) = %q, %v, want %q", pluginID, got, err, want)
		}
	}
}

func TestTheRecordedVersionNeedsTheDatabaseOfASite(t *testing.T) {
	t.Parallel()

	missingAddress := sqlitePrefix + filepath.Join(t.TempDir(), "site.db")
	tests := map[string]struct{ databaseURL, wantError string }{
		"no file":  {missingAddress, sqlite.ErrNoFile.Error()},
		"no table": {emptySQLiteAddress(t), "reading the plugin migration versions"},
	}
	for name, tc := range tests {
		got, err := recordedPluginVersion(t.Context(), tc.databaseURL, "notes")
		if err == nil || !strings.Contains(err.Error(), tc.wantError) || got != "" {
			t.Errorf("%s: recordedPluginVersion() = %q, %v, want an error that holds %q", name, got, err, tc.wantError)
		}
	}
}

func TestOnlyAStampedBuildIsARelease(t *testing.T) {
	t.Parallel()

	for stamp, want := range map[string]string{"": "", "official": version.Version(), "linked": version.Version()} {
		if got := (binary{stamp: stamp}).release(); got != want {
			t.Errorf("the release of a build stamped %q is %q, want %q", stamp, got, want)
		}
	}
}
