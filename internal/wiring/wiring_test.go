// SPDX-License-Identifier: Apache-2.0

package wiring_test

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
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
	pluginDir := filepath.Join(root, "plugins", dir)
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

func TestReleaseWiringReservesTheIDsTheSDKRulesList(t *testing.T) {
	t.Parallel()

	if want := rules.ReservedIDs(); !slices.Equal(wiring.Release.Reserved, want) {
		t.Errorf("wiring.Release.Reserved = %q, want %q", wiring.Release.Reserved, want)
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

// copyManifests copies each plugin manifest under the plugins folder of repo to the plugins folder of scratchRoot.
func copyManifests(t *testing.T, repo, scratchRoot string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, "plugins"))
	if err != nil {
		t.Fatalf("reading the plugins directory: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := os.ReadFile(filepath.Join(repo, "plugins", entry.Name(), "plugin.json"))
		if err != nil {
			t.Fatalf("reading manifest: %v", err)
		}
		writePlugin(t, scratchRoot, entry.Name(), string(manifest))
	}
}

func TestRepositoryWiringIsUpToDate(t *testing.T) {
	t.Parallel()

	repo := filepath.Join("..", "..")
	scratchRoot := t.TempDir()
	cfg := wiring.Release
	copyManifests(t, repo, scratchRoot)
	for _, dir := range []string{path.Dir(cfg.GoWiringPath), path.Dir(cfg.TSWiringPath)} {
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
}
