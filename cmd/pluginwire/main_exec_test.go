// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole/testkit"
)

func TestMainBinaryGeneratesWiring(t *testing.T) {
	t.Parallel()

	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "pluginwire")
	root := t.TempDir()
	for _, dir := range []string{"plugins/demo", "cmd/gophenberg", "frontend/src/plugins"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	manifestJSON := `{"id": "demo", "name": "Demo", "backend": "github.com/gopherium/gophenberg/plugins/demo"}`
	manifestPath := filepath.Join(root, "plugins", "demo", "plugin.json")
	if err := os.WriteFile(manifestPath, []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("writing manifest: %v", err)
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Dir = root
	cmd.Env = env
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("pluginwire on a valid tree: %v, stderr: %s", err, stderr.String())
	}

	for _, outputPath := range []string{"cmd/gophenberg/plugins_gen.go", "cmd/gophenberg/plugins_index.json"} {
		output, err := os.ReadFile(filepath.Join(root, outputPath))
		if err != nil || !strings.Contains(string(output), "github.com/gopherium/gophenberg/plugins/demo") {
			t.Errorf("%s = %q, %v, want the plugin demo wired", outputPath, output, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "frontend", "src", "plugins", "index.ts")); err != nil {
		t.Errorf("expected the admin wiring frontend/src/plugins/index.ts: %v", err)
	}
}

func TestMainBinaryFailsWithoutPluginsDirectory(t *testing.T) {
	t.Parallel()

	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "pluginwire")
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Dir = t.TempDir()
	cmd.Env = env
	cmd.Stderr = &stderr

	err := cmd.Run()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("pluginwire without a plugins directory: %v, want exit code 1", err)
	}
	if !strings.Contains(stderr.String(), "reading plugins directory") {
		t.Errorf("stderr = %q, want it to report the missing plugins directory", stderr.String())
	}
}
