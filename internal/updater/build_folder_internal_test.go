// SPDX-License-Identifier: Apache-2.0

package updater

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestReplaceBuildLosesNoFolderWhenTheNewOneCannotTakeItsName(t *testing.T) {
	t.Parallel()

	layout, name := Layout{Root: t.TempDir()}, "0.20.0-plugins-3fa9c1d2e4b7"
	if err := os.MkdirAll(layout.Build(name), 0o755); err != nil {
		t.Fatalf("making the build folder: %v", err)
	}
	if err := os.WriteFile(layout.Binary(name), []byte("the build before"), 0o600); err != nil {
		t.Fatalf("writing the program of the build: %v", err)
	}

	if err := layout.replaceBuild(name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("replaceBuild() with no partial folder = %v, want an error that is fs.ErrNotExist", err)
	}
	layout.restoreOldBuild(name)

	program, err := os.ReadFile(layout.Binary(name))
	if err != nil || string(program) != "the build before" {
		t.Errorf("the program after a failed replacement = %q, %v, want the one of the old folder", program, err)
	}
}
