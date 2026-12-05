// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"go/build"
	"slices"
	"strings"
	"testing"
)

// importableModules are the modules outside the standard library the kit may import packages of.
var importableModules = []string{"github.com/gopherium/gophenberg/sdk", "github.com/gopherium/framework/pluginkit"}

// isImportable reports whether the kit may import importPath: a standard library package or one of importableModules.
func isImportable(importPath string) bool {
	if firstSegment, _, _ := strings.Cut(importPath, "/"); !strings.Contains(firstSegment, ".") {
		return true
	}
	return slices.ContainsFunc(importableModules, func(module string) bool {
		return importPath == module || strings.HasPrefix(importPath, module+"/")
	})
}

func TestTheKitImportsOnlyTheStandardLibraryTheSDKAndPluginkit(t *testing.T) {
	t.Parallel()

	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatalf("inspecting package: %v", err)
	}

	for _, importPath := range slices.Concat(pkg.Imports, pkg.TestImports, pkg.XTestImports) {
		if !isImportable(importPath) {
			t.Errorf("sdktest imports %q, want the standard library and packages of %q alone, "+
				"so a plugin's tests pull in nothing of the site", importPath, importableModules)
		}
	}
}
