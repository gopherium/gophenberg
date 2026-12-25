// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/sdk/rules"
)

func TestReservedIDsHoldTheIDTheCoreDeclaresItsRolesUnder(t *testing.T) {
	t.Parallel()

	if got := rules.ReservedIDs(); !slices.Contains(got, role.Source) {
		t.Errorf("rules.ReservedIDs() = %q, want %q among them", got, role.Source)
	}
}

func TestEveryWiringReservesTheIDsTheSDKRulesList(t *testing.T) {
	t.Parallel()

	for name, wiring := range map[string]wire.Config{"release": releaseWiring, "examples": examplesWiring} {
		if want := rules.ReservedIDs(); !slices.Equal(wiring.Reserved, want) {
			t.Errorf("the %s wiring reserves %q, want %q", name, wiring.Reserved, want)
		}
	}
}

func TestExamplesWiringDiffersFromTheReleaseWiringOnlyInItsRootsAndItsGoFiles(t *testing.T) {
	t.Parallel()

	want := releaseWiring
	want.Roots = []string{"plugins", "examples"}
	want.GoWiringPath = "cmd/gophenberg-examples/plugins_gen.go"
	want.ManifestIndexPath = "cmd/gophenberg-examples/plugins_index.json"

	if !reflect.DeepEqual(examplesWiring, want) {
		t.Errorf("examplesWiring = %+v, want %+v", examplesWiring, want)
	}
}

func TestExamplesWiringRejectsAnExampleThatTakesTheIDOfAShippedPlugin(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writePlugin(t, root, "gallery",
		`{"id": "gallery", "name": "Gallery", "backend": "github.com/gopherium/gophenberg/plugins/gallery"}`)
	writePluginInRoot(t, root, "examples", "gallery",
		`{"id": "gallery", "name": "Gallery", "backend": "github.com/gopherium/gophenberg/examples/gallery"}`)

	err := wire.Run(root, examplesWiring)

	if err == nil || !strings.Contains(err.Error(), "plugin gallery appears under plugins and examples") {
		t.Errorf("wire.Run() error = %v, want the example rejected for the id the shipped plugin holds", err)
	}
}

func TestConfigRejectsThePluginIDTheCoreDeclaresItsRolesUnder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writePlugin(t, root, role.Source, fmt.Sprintf(
		`{"id": %q, "name": "Core", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, role.Source, role.Source))

	err := wire.Run(root, releaseWiring)

	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("id %q is reserved", role.Source)) {
		t.Errorf("wire.Run() error = %v, want the id %q rejected as reserved", err, role.Source)
	}
}

func TestConfigRejectsAPluginIDTheCommandLineKeeps(t *testing.T) {
	t.Parallel()

	for _, id := range []string{
		"help", "list", "version", "check", "serve", "migrate", "seed", "account", "about",
		"update", "server", "plugin", "theme", "setup", "build", "health",
	} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writePlugin(t, root, "gallery",
				`{"id": "gallery", "name": "Gallery", "backend": "github.com/gopherium/gophenberg/plugins/gallery"}`)
			writePlugin(t, root, id, fmt.Sprintf(
				`{"id": %q, "name": "Taken", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, id, id))

			err := wire.Run(root, releaseWiring)

			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("id %q is reserved", id)) {
				t.Errorf("wire.Run() error = %v, want the id %q rejected as reserved", err, id)
			}
		})
	}
}

func TestConfigRejectsAPluginIDWhoseSettingsWouldReadOneUnderscoreFromACorePluginSetting(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"db", "query", "tx", "start", "hook", "hook-save", "hook-timed", "migration"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writePlugin(t, root, id, fmt.Sprintf(
				`{"id": %q, "name": "Near", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, id, id))

			err := wire.Run(root, releaseWiring)

			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("id %q is reserved", id)) {
				t.Errorf("wire.Run() error = %v, want the id %q rejected as reserved", err, id)
			}
		})
	}
}

// copyManifests copies each plugin manifest under pluginRoot of the repository to pluginRoot under scratchRoot.
func copyManifests(t *testing.T, repo, scratchRoot, pluginRoot string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, pluginRoot))
	if err != nil {
		t.Fatalf("reading the %s directory: %v", pluginRoot, err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := os.ReadFile(filepath.Join(repo, pluginRoot, entry.Name(), "plugin.json"))
		if err != nil {
			t.Fatalf("reading manifest: %v", err)
		}
		writePluginInRoot(t, scratchRoot, pluginRoot, entry.Name(), string(manifest))
	}
}

func TestRepositoryWiringIsUpToDate(t *testing.T) {
	t.Parallel()

	for name, testCase := range map[string]struct {
		wiring      wire.Config
		pluginRoots []string
	}{
		"release":  {wiring: releaseWiring, pluginRoots: []string{"plugins"}},
		"examples": {wiring: examplesWiring, pluginRoots: []string{"plugins", "examples"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := filepath.Join("..", "..")
			scratchRoot := t.TempDir()
			wiring := testCase.wiring
			for _, pluginRoot := range testCase.pluginRoots {
				copyManifests(t, repo, scratchRoot, pluginRoot)
			}
			outputDirs := []string{path.Dir(wiring.GoWiringPath), path.Dir(wiring.TSWiringPath)}
			for _, dir := range append(outputDirs, testCase.pluginRoots...) {
				if err := os.MkdirAll(filepath.Join(scratchRoot, dir), 0o755); err != nil {
					t.Fatalf("creating %s: %v", dir, err)
				}
			}

			if err := wire.Run(scratchRoot, wiring); err != nil {
				t.Fatalf("wire.Run() error = %v, want nil", err)
			}

			for _, outputPath := range []string{wiring.GoWiringPath, wiring.TSWiringPath, wiring.ManifestIndexPath} {
				scratchOutput, err := os.ReadFile(filepath.Join(scratchRoot, outputPath))
				if err != nil {
					t.Fatalf("reading the scratch %s: %v", outputPath, err)
				}
				repoOutput, err := os.ReadFile(filepath.Join(repo, outputPath))
				if err != nil {
					t.Fatalf("reading the repository's %s: %v", outputPath, err)
				}
				if string(scratchOutput) != string(repoOutput) {
					t.Errorf("%s is stale, run make generate", outputPath)
				}
			}
		})
	}
}

func TestExamplePluginsHaveNoFrontend(t *testing.T) {
	t.Parallel()

	manifestPaths, err := filepath.Glob(filepath.Join("..", "..", "examples", "*", "plugin.json"))
	if err != nil || len(manifestPaths) == 0 {
		t.Fatalf("listing the example manifests = %v, %v, want at least one", manifestPaths, err)
	}
	for _, manifestPath := range manifestPaths {
		manifestJSON, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatalf("reading %s: %v", manifestPath, err)
		}
		var manifest wire.Manifest
		if err := json.Unmarshal(manifestJSON, &manifest); err != nil {
			t.Fatalf("decoding %s: %v", manifestPath, err)
		}
		if manifest.Frontend != "" {
			t.Errorf("%s names the frontend %q, want none, so both wirings write the same admin wiring",
				manifestPath, manifest.Frontend)
		}
	}
}
