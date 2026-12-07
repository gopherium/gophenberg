// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"go/build"
	"slices"
	"strings"
	"testing"
)

// sdkPath is the import path of package sdk, the one package outside the standard library that rules may import.
const sdkPath = "github.com/gopherium/gophenberg/sdk"

func TestRulesImportOnlyTheStandardLibraryAndTheSDK(t *testing.T) {
	t.Parallel()

	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("inspecting package: %v", err)
	}

	for _, importPath := range slices.Concat(pkg.Imports, pkg.TestImports, pkg.XTestImports) {
		if firstSegment, _, _ := strings.Cut(importPath, "/"); strings.Contains(firstSegment, ".") && importPath != sdkPath {
			t.Errorf("rules imports %q, want the standard library and %s alone, so the rules need no outside module",
				importPath, sdkPath)
		}
	}
}
