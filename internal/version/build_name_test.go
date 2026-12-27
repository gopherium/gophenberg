// SPDX-License-Identifier: Apache-2.0

package version_test

import (
	"crypto/sha256"
	"testing"

	"github.com/gopherium/gophenberg/internal/version"
)

func TestBuildNameIsTheVersionOfABuildNoPluginWasLinkedInto(t *testing.T) {
	t.Parallel()

	if got := version.BuildName(); got != version.Version() {
		t.Errorf("BuildName() = %q in a build no plugin was linked into, want the version %q", got, version.Version())
	}
}

func TestLinkedBuildNameHoldsTheVersionAndTheFirstTwelveDigitsOfTheChecksum(t *testing.T) {
	t.Parallel()

	linkInputsChecksum := [sha256.Size]byte{0x3f, 0xa9, 0xc1, 0xd2, 0xe4, 0xb7, 0x01, 0x02}

	got := version.LinkedBuildName("0.22.0", linkInputsChecksum)

	if want := "0.22.0-plugins-3fa9c1d2e4b7"; got != want {
		t.Errorf("LinkedBuildName() = %q, want %q", got, want)
	}
	if !version.Valid(got) || !version.IsLinkedBuildName(got) || version.CoreVersionOf(got) != "0.22.0" {
		t.Errorf("%q reads as a version %t, a linked build %t and a build of %q, want true, true and 0.22.0", got,
			version.Valid(got), version.IsLinkedBuildName(got), version.CoreVersionOf(got))
	}
}

func TestALinkedBuildNameTellsItsVersionAndAnyOtherNameIsItsOwn(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"0.22.0-plugins-3fa9c1d2e4b7":      "0.22.0",
		"0.22.0-rc.1-plugins-3fa9c1d2e4b7": "0.22.0-rc.1",
		"0.22.0-plugins-000000000000":      "0.22.0",
	} {
		if got := version.CoreVersionOf(name); got != want || !version.IsLinkedBuildName(name) {
			t.Errorf("CoreVersionOf(%q) = %q and it is a linked build %t, want %q and true", name, got,
				version.IsLinkedBuildName(name), want)
		}
	}
	for _, name := range []string{
		"0.22.0", "0.22.0-rc.1", "0.22.0-plugins-", "0.22.0-plugins-3fa9c1d2e4b", "0.22.0-plugins-3fa9c1d2e4b7a",
		"0.22.0-plugins-3FA9C1D2E4B7", "notes-plugins-3fa9c1d2e4b7", "../0.22.0-plugins-3fa9c1d2e4b7",
		"0.22.0-plugins-3fa9c1d2e4b7/..", "-plugins-3fa9c1d2e4b7", "",
	} {
		if got := version.CoreVersionOf(name); got != name || version.IsLinkedBuildName(name) {
			t.Errorf("CoreVersionOf(%q) = %q and it is a linked build %t, want the name itself and false", name, got,
				version.IsLinkedBuildName(name))
		}
	}
}
