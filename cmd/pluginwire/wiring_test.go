// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"
	"path/filepath"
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

func TestConfigReservesTheIDsTheSDKRulesList(t *testing.T) {
	t.Parallel()

	if want := rules.ReservedIDs(); !slices.Equal(config.Reserved, want) {
		t.Errorf("config.Reserved = %q, want %q", config.Reserved, want)
	}
}

func TestConfigRejectsThePluginIDTheCoreDeclaresItsRolesUnder(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writePlugin(t, root, role.Source, fmt.Sprintf(
		`{"id": %q, "name": "Core", "backend": "github.com/gopherium/gophenberg/plugins/%s"}`, role.Source, role.Source))

	err := wire.Run(root, config)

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

			err := wire.Run(root, config)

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

			err := wire.Run(root, config)

			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("id %q is reserved", id)) {
				t.Errorf("wire.Run() error = %v, want the id %q rejected as reserved", err, id)
			}
		})
	}
}

func TestRepositoryWiringIsUpToDate(t *testing.T) {
	t.Parallel()

	repo := filepath.Join("..", "..")
	tmp := t.TempDir()
	entries, err := os.ReadDir(filepath.Join(repo, "plugins"))
	if err != nil {
		t.Fatalf("reading plugins directory: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifest, err := os.ReadFile(filepath.Join(repo, "plugins", entry.Name(), "plugin.json"))
		if err != nil {
			t.Fatalf("reading manifest: %v", err)
		}
		writePlugin(t, tmp, entry.Name(), string(manifest))
	}
	for _, dir := range []string{"plugins", "cmd/gophenberg", "frontend/src/plugins"} {
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}

	if err := wire.Run(tmp, config); err != nil {
		t.Fatalf("wire.Run() error = %v, want nil", err)
	}

	for _, generated := range []string{config.GoWiringPath, config.TSWiringPath, config.ManifestIndexPath} {
		fresh, err := os.ReadFile(filepath.Join(tmp, generated))
		if err != nil {
			t.Fatalf("reading fresh %s: %v", generated, err)
		}
		committed, err := os.ReadFile(filepath.Join(repo, generated))
		if err != nil {
			t.Fatalf("reading committed %s: %v", generated, err)
		}
		if string(fresh) != string(committed) {
			t.Errorf("%s is stale, run make generate", generated)
		}
	}
}
