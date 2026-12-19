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

// writePlugin lays out a plugin directory under the plugins folder of root, with a manifest when one is given.
func writePlugin(t *testing.T, root, dir, manifestJSON string) {
	t.Helper()
	writePluginInRoot(t, root, "plugins", dir, manifestJSON)
}

// writePluginInRoot lays out a plugin directory under the pluginRoot folder of root, with a manifest when one is given.
func writePluginInRoot(t *testing.T, root, pluginRoot, dir, manifestJSON string) {
	t.Helper()
	pluginDir := filepath.Join(root, pluginRoot, dir)
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("creating %s: %v", pluginDir, err)
	}
	if manifestJSON == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(manifestJSON), 0o644); err != nil {
		t.Fatalf("writing manifest: %v", err)
	}
}

func TestMainBinaryGeneratesWiring(t *testing.T) {
	t.Parallel()

	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "pluginwire")
	root := t.TempDir()
	writePlugin(t, root, "demo", `{
		"id": "demo",
		"name": "Demo",
		"backend": "github.com/gopherium/gophenberg/plugins/demo"
	}`)
	writePluginInRoot(t, root, "examples", "sample", `{
		"id": "sample",
		"name": "Sample",
		"backend": "github.com/gopherium/gophenberg/examples/sample"
	}`)
	for _, dir := range []string{"cmd/gophenberg", "cmd/gophenberg-examples", "frontend/src/plugins"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Dir = root
	cmd.Env = env
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("pluginwire on a valid tree: %v, stderr: %s", err, stderr.String())
	}

	for outputPath, wantBackends := range map[string][]string{
		"cmd/gophenberg/plugins_gen.go":              {"plugins/demo"},
		"cmd/gophenberg/plugins_index.json":          {"plugins/demo"},
		"cmd/gophenberg-examples/plugins_gen.go":     {"plugins/demo", "examples/sample"},
		"cmd/gophenberg-examples/plugins_index.json": {"plugins/demo", "examples/sample"},
	} {
		output, err := os.ReadFile(filepath.Join(root, outputPath))
		if err != nil {
			t.Fatalf("reading %s: %v", outputPath, err)
		}
		for _, backend := range wantBackends {
			if !strings.Contains(string(output), "github.com/gopherium/gophenberg/"+backend) {
				t.Errorf("%s = %q, want the plugin %s wired", outputPath, output, backend)
			}
		}
	}
	releaseWiringOutput, err := os.ReadFile(filepath.Join(root, "cmd", "gophenberg", "plugins_gen.go"))
	if err != nil || strings.Contains(string(releaseWiringOutput), "examples/sample") {
		t.Errorf("the release wiring = %q, %v, want it without the example plugin", releaseWiringOutput, err)
	}
	if _, err := os.Stat(filepath.Join(root, "frontend", "src", "plugins", "index.ts")); err != nil {
		t.Errorf("expected the admin wiring frontend/src/plugins/index.ts: %v", err)
	}
}

func TestMainBinaryWritesTheReleaseWiringThenFailsWithoutAnExamplesDirectory(t *testing.T) {
	t.Parallel()

	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "pluginwire")
	root := t.TempDir()
	writePlugin(t, root, "demo",
		`{"id": "demo", "name": "Demo", "backend": "github.com/gopherium/gophenberg/plugins/demo"}`)
	for _, dir := range []string{"cmd/gophenberg", "cmd/gophenberg-examples", "frontend/src/plugins"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Dir = root
	cmd.Env = env
	cmd.Stderr = &stderr

	err := cmd.Run()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("pluginwire without an examples directory: %v, want exit code 1", err)
	}
	if !strings.Contains(stderr.String(), "open examples") {
		t.Errorf("stderr = %q, want it to report the missing examples directory", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(root, "cmd", "gophenberg", "plugins_gen.go")); err != nil {
		t.Errorf("the release wiring after the examples run failed: %v, want it written first", err)
	}
	if _, err := os.Stat(filepath.Join(root, "cmd", "gophenberg-examples", "plugins_gen.go")); err == nil {
		t.Error("the examples wiring exists, want nothing written by the run that failed")
	}
}

func TestMainBinaryRejectsAnExamplePluginThatNamesAFrontend(t *testing.T) {
	t.Parallel()

	binary, env := testkit.CoverBinary(t, "GOPHENBERG_", "pluginwire")
	root := t.TempDir()
	writePlugin(t, root, "demo",
		`{"id": "demo", "name": "Demo", "backend": "github.com/gopherium/gophenberg/plugins/demo"}`)
	writePluginInRoot(t, root, "examples", "sample", `{"id": "sample", "name": "Sample", "frontend": "@example/sample"}`)
	for _, dir := range []string{"cmd/gophenberg", "cmd/gophenberg-examples", "frontend/src/plugins"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatalf("creating %s: %v", dir, err)
		}
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Dir = root
	cmd.Env = env
	cmd.Stderr = &stderr

	err := cmd.Run()

	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("pluginwire with an example that names a frontend: %v, want exit code 1", err)
	}
	if want := "the example plugin sample names a frontend"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want it to say %q", stderr.String(), want)
	}
	adminWiring, err := os.ReadFile(filepath.Join(root, "frontend", "src", "plugins", "index.ts"))
	if err != nil || strings.Contains(string(adminWiring), "@example/sample") {
		t.Errorf("the admin wiring = %q, %v, want it without the example's frontend", adminWiring, err)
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
