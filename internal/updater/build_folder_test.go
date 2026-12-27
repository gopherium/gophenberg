// SPDX-License-Identifier: Apache-2.0

package updater_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oldBuildFolder is the folder of an install root that a job moves the old folder of linkedBuild to.
var oldBuildFolder = filepath.Join("versions", "."+linkedBuild+".old")

func TestApplyReplacesABuildWhoseOldFolderItCannotDelete(t *testing.T) {
	t.Parallel()

	for name, mode := range map[string]os.FileMode{
		"a folder it cannot list": 0o300, "a folder it cannot delete from": 0o500,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
			keepFile(t, f.layout, filepath.Join("versions", linkedBuild, "record.json"), "of the build before")
			modeRestored(t, filepath.Join(f.layout.Root, oldBuildFolder))
			denied(t, f.layout.Build(linkedBuild), mode)

			applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

			wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
			wantFile(t, filepath.Join(f.layout.Root, oldBuildFolder, "record.json"), "of the build before")
		})
	}
}

func TestApplyReplacesABuildWhateverAnEarlierJobMovedAway(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
	keepFile(t, f.layout, filepath.Join(oldBuildFolder, "record.json"), "of an earlier job")

	applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
	f.wantNothingHalfWritten()
}

func TestApplyKeepsTheOldFolderOfASiteBuildItCannotMoveAway(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	f.placeProgram(linkedBuild, linkedProgram(otherLinkedBuild))
	keepFile(t, f.layout, filepath.Join(oldBuildFolder, "record.json"), "of an earlier job")
	denied(t, filepath.Join(f.layout.Root, oldBuildFolder), 0o300)

	_, err := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}).Apply(t.Context())

	wantRefused(t, err, "updater: save the build of Gophenberg "+linkedBuild+" to disk")
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), oldBuildFolder) {
		t.Errorf("Apply() = %v, want it to name %s and the permission it lacks", err, oldBuildFolder)
	}
	wantLink(t, filepath.Join(f.layout.Root, "current"), filepath.Join("versions", running))
	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(otherLinkedBuild))
}

func TestApplyPutsASiteBuildInThePlaceOfALinkAndKeepsTheBuildTheLinkNames(t *testing.T) {
	t.Parallel()

	f := newJobFixture(t)
	if err := os.Symlink(running, f.layout.Build(linkedBuild)); err != nil {
		t.Fatalf("linking the folder of the linked build: %v", err)
	}

	applied(t, f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}))

	wantFile(t, f.layout.Binary(running), "#!/bin/sh\n")
	wantFile(t, f.layout.Binary(linkedBuild), linkedProgram(linkedBuild))
}
