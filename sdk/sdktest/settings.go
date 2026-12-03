// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

var _ sdk.Settings = (*Settings)(nil)

// testReporter is the part of a testing.TB the settings fail a test through.
type testReporter interface {
	Helper()
	Errorf(format string, args ...any)
}

// discardReporter is the test reporter of the settings the kit builds for its own run, which has no test to fail.
type discardReporter struct{}

// Helper marks nothing.
func (discardReporter) Helper() {}

// Errorf fails nothing.
func (discardReporter) Errorf(string, ...any) {}

// Settings is the site's settings reader for one plugin's tests, over the settings its plugin.json declares.
type Settings struct {
	sdk.HostOnly
	pluginID        string
	schema          settings.Schema
	test            testReporter
	mu              sync.Mutex
	envValues       map[string]string
	values          settings.Values
	coreValues      map[string]string
	misreadFindings []Finding
}

// NewSettings returns the settings plugin.json in dir declares, at their defaults, failing t on any misread.
func NewSettings(t testing.TB, dir string) *Settings {
	t.Helper()
	manifest, readErr := manifestIn(dir)
	reader, checkErr := newSettings(manifest)
	if err := cmp.Or(readErr, checkErr); err != nil {
		t.Fatalf("NewSettings(%q): %v", dir, err)
	}
	reader.test = t
	return reader
}

// manifestIn returns the manifest of the plugin whose plugin.json sits in dir, or why the site rejects that file.
func manifestIn(dir string) (wire.Manifest, error) {
	manifest, err := wire.Read(os.DirFS(dir))
	if err != nil {
		return wire.Manifest{}, fmt.Errorf("plugin.json: %w", err)
	}
	return manifest, nil
}

// newSettings returns the reader of the settings manifest declares, at their defaults, and why the site rejects them.
func newSettings(manifest wire.Manifest) (*Settings, error) {
	reader := &Settings{pluginID: manifest.ID, test: discardReporter{}, coreValues: map[string]string{}}
	schema, err := settings.Check(manifest.ID, manifest.Settings, settings.Rules{
		Prefix: rules.SettingsPrefix, Reserved: rules.ReservedSettingStarts(),
	})
	if err != nil {
		return reader, err
	}
	reader.schema = schema
	return reader, reader.resolve(map[string]string{})
}

// resolve works out each setting from envValues, then its default, and keeps both unless a setting rejects its value.
func (s *Settings) resolve(envValues map[string]string) error {
	values, _, err := s.schema.Resolve(settings.Sources{Env: envValues})
	if err != nil {
		return err
	}
	s.envValues, s.values = envValues, values
	return nil
}

// Set changes the setting key to value, written as its variable holds it, failing the test when the setting rejects it.
func (s *Settings) Set(key, value string) {
	s.test.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	fieldIndex := slices.IndexFunc(s.schema.Fields, func(field settings.Field) bool { return field.Key == key })
	if fieldIndex < 0 {
		s.test.Errorf("Set(%q): the plugin.json of %s declares no such setting", key, s.pluginID)
		return
	}
	envValues := maps.Clone(s.envValues)
	envValues[s.schema.Fields[fieldIndex].Env] = value
	if err := s.resolve(envValues); err != nil {
		s.test.Errorf("Set(%q): %v", key, err)
	}
}

// SetCore sets the core setting name to value, failing the test when the site does not lend name to plugins.
func (s *Settings) SetCore(name, value string) {
	s.test.Helper()
	if !slices.Contains(rules.CoreSettings(), name) {
		s.test.Errorf("SetCore(%q): the site does not lend the core setting %s to plugins", name, name)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.coreValues[name] = strings.TrimSpace(value)
}
