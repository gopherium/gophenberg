// SPDX-License-Identifier: Apache-2.0

package wiring_test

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
	"github.com/gopherium/gophenberg/internal/wiring"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// writePlugin lays out a plugin directory under the plugins folder of root, with its manifest.
func writePlugin(t *testing.T, root, dir, manifestJSON string) {
	t.Helper()
	writePluginInRoot(t, root, "plugins", dir, manifestJSON)
}

// writePluginInRoot lays out a plugin directory under the pluginRoot folder of root, with its manifest.
func writePluginInRoot(t *testing.T, root, pluginRoot, dir, manifestJSON string) {
	t.Helper()
	pluginDir := filepath.Join(root, pluginRoot, dir)
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("creating %s: %v", pluginDir, err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("writing manifest: %v", err)
	}
}

func TestReservedIDsHoldTheIDTheCoreDeclaresItsRolesUnder(t *testing.T) {
	t.Parallel()

	if got := rules.ReservedIDs(); !slices.Contains(got, role.Source) {
		t.Errorf("rules.ReservedIDs() = %q, want %q among them", got, role.Source)
	}
}

func TestEveryWiringReservesTheIDsTheSDKRulesList(t *testing.T) {
	t.Parallel()

	for name, cfg := range map[string]wire.Config{"release": wiring.Release, "examples": wiring.Examples} {
		if want := rules.ReservedIDs(); !slices.Equal(cfg.Reserved, want) {
			t.Errorf("the %s wiring reserves %q, want %q", name, cfg.Reserved, want)
		}
	}
}

func TestExamplesWiringDiffersFromTheReleaseWiringOnlyInItsRootsAndItsGoFiles(t *testing.T) {
	t.Parallel()

	want := wiring.Release
	want.Roots = []string{"plugins", "examples"}
	want.GoWiringPath = "cmd/gophenberg-examples/plugins_gen.go"
	want.ManifestIndexPath = "cmd/gophenberg-examples/plugins_index.json"

	if !reflect.DeepEqual(wiring.Examples, want) {
		t.Errorf("wiring.Examples = %+v, want %+v", wiring.Examples, want)
	}
}

func TestExamplesWiringRejectsAnExampleThatTakesTheIDOfAShippedPlugin(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writePlugin(t, root, "gallery",
		`{"id": "gallery", "name": "Gallery", "backend": "github.com/gopherium/gophenberg/plugins/gallery"}`)
	writePluginInRoot(t, root, "examples", "gallery",
		`{"id": "gallery", "name": "Gallery", "backend": "github.com/gopherium/gophenberg/examples/gallery"}`)

	err := wire.Run(root, wiring.Examples)

	if err == nil || !strings.Contains(err.Error(), "plugin gallery appears under plugins and examples") {
		t.Errorf("wire.Run() error = %v, want the example rejected for the id the shipped plugin holds", err)
	}
}

func TestReleaseWiringRejectsThePluginIDTheCoreDeclaresItsRolesUnder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writePlugin(t, root, role.Source, fmt.Sprintf(
		`{"id": %q, "name": "Core", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, role.Source, role.Source))

	err := wire.Run(root, wiring.Release)

	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("id %q is reserved", role.Source)) {
		t.Errorf("wire.Run() error = %v, want the id %q rejected as reserved", err, role.Source)
	}
}

func TestReleaseWiringRejectsAPluginIDTheCommandLineKeeps(t *testing.T) {
	t.Parallel()

	for _, id := range []string{
		"help", "list", "version", "check", "serve", "migrate", "seed", "account", "about",
		"update", "server", "database", "plugin", "theme", "setup", "build", "health", "dev",
	} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writePlugin(t, root, "gallery",
				`{"id": "gallery", "name": "Gallery", "backend": "github.com/gopherium/gophenberg/plugins/gallery"}`)
			writePlugin(t, root, id, fmt.Sprintf(
				`{"id": %q, "name": "Taken", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, id, id))

			err := wire.Run(root, wiring.Release)

			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("id %q is reserved", id)) {
				t.Errorf("wire.Run() error = %v, want the id %q rejected as reserved", err, id)
			}
		})
	}
}

func TestReleaseWiringRejectsAPluginIDWhoseSettingsWouldReadOneUnderscoreFromACorePluginSetting(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"db", "query", "tx", "start", "hook", "hook-save", "hook-timed", "migration"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writePlugin(t, root, id, fmt.Sprintf(
				`{"id": %q, "name": "Near", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, id, id))

			err := wire.Run(root, wiring.Release)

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

	for name, tc := range map[string]struct {
		cfg         wire.Config
		pluginRoots []string
	}{
		"release":  {cfg: wiring.Release, pluginRoots: []string{"plugins"}},
		"examples": {cfg: wiring.Examples, pluginRoots: []string{"plugins", "examples"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo := filepath.Join("..", "..")
			scratchRoot := t.TempDir()
			cfg := tc.cfg
			for _, pluginRoot := range tc.pluginRoots {
				copyManifests(t, repo, scratchRoot, pluginRoot)
			}
			outputDirs := []string{path.Dir(cfg.GoWiringPath), path.Dir(cfg.TSWiringPath)}
			for _, dir := range append(outputDirs, tc.pluginRoots...) {
				if err := os.MkdirAll(filepath.Join(scratchRoot, dir), 0o755); err != nil {
					t.Fatalf("creating %s: %v", dir, err)
				}
			}

			if err := wire.Run(scratchRoot, cfg); err != nil {
				t.Fatalf("wire.Run() error = %v, want nil", err)
			}

			for _, outputPath := range []string{cfg.GoWiringPath, cfg.TSWiringPath, cfg.ManifestIndexPath} {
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
