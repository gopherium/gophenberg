// SPDX-License-Identifier: Apache-2.0

package version

import "testing"

func TestBuildNameIsTheNameTheLinkSet(t *testing.T) {
	buildName = "0.22.0-plugins-3fa9c1d2e4b7"
	t.Cleanup(func() { buildName = "" })

	if got := BuildName(); got != "0.22.0-plugins-3fa9c1d2e4b7" {
		t.Errorf("BuildName() = %q, want the name the link set", got)
	}
}
