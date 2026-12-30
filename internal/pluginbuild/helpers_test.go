// SPDX-License-Identifier: Apache-2.0

package pluginbuild_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/pluginbuild"
	"github.com/gopherium/gophenberg/internal/pluginbuild/pluginbuildtest"
	"github.com/gopherium/gophenberg/internal/signature"
	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/updater"
)

// release is the version the sites of the tests run.
const release = "0.21.0"

var (
	// events is the first plugin the test repository offers.
	events = pluginbuildtest.Plugin{ID: "events", Version: "1.0.0"}
	// forms is the second plugin the test repository offers.
	forms = pluginbuildtest.Plugin{ID: "forms", Version: "2.0.0"}
)

// siteFixture is a site on an install root, and the plugin repository and the update site it reads.
type siteFixture struct {
	t          *testing.T
	repository *pluginbuildtest.Repository
	rootKey    *ecdsa.PrivateKey
	layout     updater.Layout
	env        map[string]string
	store      *memoryStore
	stderr     strings.Builder
	// runningBuild is the name of the build that runs, and compiledIDs are the ids of its plugins.
	runningBuild string
	compiledIDs  []string
}

// newSiteFixture returns a site that runs the build of release linked with installedPlugins, the official one for none.
func newSiteFixture(t *testing.T, installedPlugins ...pluginbuildtest.Plugin) *siteFixture {
	t.Helper()
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &siteFixture{
		t: t, repository: pluginbuildtest.NewRepository(t, release, events, forms), rootKey: rootKey,
		layout: updater.Layout{Root: t.TempDir()}, store: &memoryStore{values: map[string]string{}},
		runningBuild: release, compiledIDs: []string{"feed"},
	}
	f.env = map[string]string{
		"GOPHENBERG_INSTALL_ROOT": f.layout.Root, "GOPHENBERG_PLUGIN_REPOSITORY_URL": f.repository.Address,
		"GOPHENBERG_PLUGIN_LINK_MEMORY_MB": "0",
	}
	f.publishKeyList(f.repository.ListedKeys()...)
	f.placeOfficialProgram("#!/bin/sh\n")
	if len(installedPlugins) > 0 {
		f.runningBuild = f.repository.LinkBuild(f.layout, installedPlugins...)
	}
	for _, plugin := range installedPlugins {
		f.compiledIDs = append(f.compiledIDs, plugin.ID)
	}
	return f
}

// publishKeyList serves a key list of the update site that names pluginKeys beside a timestamp key of its own.
func (f *siteFixture) publishKeyList(pluginKeys ...update.ListedKey) {
	f.t.Helper()
	_, timestampKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		f.t.Fatal(err)
	}
	timestampName, err := signature.Multikey(timestampKey.Public())
	if err != nil {
		f.t.Fatal(err)
	}
	keyList := marshal(f.t, update.KeyList{
		Schema: 1, Serial: 1, Expires: time.Now().AddDate(1, 0, 0),
		Keys: append([]update.ListedKey{{Role: update.RoleTimestamp, Multikey: timestampName}}, pluginKeys...),
	})
	signedLine, err := update.SignKeyList(keyList, f.rootKey)
	if err != nil {
		f.t.Fatal(err)
	}
	timestamp := marshal(f.t, update.Timestamp{Schema: 1, Expires: time.Now().AddDate(0, 0, 7), Keys: 1})
	f.repository.Put(update.KeyListPath, keyList)
	f.repository.Put(update.KeyListPath+update.SignatureSuffix, []byte(signedLine))
	f.repository.Put(update.TimestampPath, timestamp)
	f.repository.Put(update.TimestampPath+update.SignatureSuffix, []byte(update.SignIndex(timestamp, timestampKey)))
}

// marshal returns v as JSON.
func marshal(t *testing.T, v any) []byte {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// placeOfficialProgram writes script as the program of the official build of release.
func (f *siteFixture) placeOfficialProgram(script string) {
	f.t.Helper()
	if err := os.MkdirAll(f.layout.Build(release), 0o755); err != nil {
		f.t.Fatal(err)
	}
	writeScript(f.t, f.layout.Binary(release), script)
}

// site returns the site under the settings of the fixture.
func (f *siteFixture) site() pluginbuild.Site {
	f.t.Helper()
	env := gonsole.Env{Prefix: "GOPHENBERG_", Getenv: testkit.Getenv(f.env)}
	updaterSettings, err := updater.SettingsFrom(env)
	if err != nil {
		f.t.Fatal(err)
	}
	settings, err := pluginbuild.SettingsFrom(env)
	if err != nil {
		f.t.Fatal(err)
	}
	address, err := update.ParseAddress(f.repository.Address)
	if err != nil {
		f.t.Fatal(err)
	}
	return pluginbuild.Site{
		Job: updater.Job{
			Settings: updaterSettings, Store: f.store, RunningBuild: f.runningBuild,
			Check: update.Config{
				Address: address, Roots: []*ecdsa.PublicKey{&f.rootKey.PublicKey}, Client: update.NewClient(10 * time.Second),
				Site: update.Site{Running: release}, Now: time.Now,
			},
		},
		Settings: settings, CompiledIDs: f.compiledIDs, Stderr: &f.stderr,
	}
}

// writeProgram has the build of change write its program into a new folder and returns the program's file.
func (f *siteFixture) writeProgram(change pluginbuild.Change) (string, error) {
	f.t.Helper()
	folder := f.t.TempDir()
	return filepath.Join(folder, "gophenberg"), change.SiteBuild.WriteProgram(f.t.Context(), folder)
}

// wantProgram fails the test unless change links the program of repository's build with plugins.
func (f *siteFixture) wantProgram(change pluginbuild.Change, plugins ...pluginbuildtest.Plugin) {
	f.t.Helper()
	name := f.repository.BuildName(plugins...)
	if change.SiteBuild == nil || change.SiteBuild.Name != name {
		f.t.Fatalf("the change has the build %+v, want %s", change.SiteBuild, name)
	}
	program, err := f.writeProgram(change)
	if err != nil {
		f.t.Fatalf("WriteProgram() error = %v, want a program\nstderr: %s", err, f.stderr.String())
	}
	about, err := exec.CommandContext(f.t.Context(), program, "about", "-json").Output()
	want := `{"version":"` + release + `","build_name":"` + name + `","stamp":"linked"}`
	if err != nil || strings.TrimSpace(string(about)) != want {
		f.t.Errorf("the program answers %q, %v, want %s", about, err, want)
	}
}

// writeScript writes script into file as a program everyone can run, or fails the test.
func writeScript(t *testing.T, file, script string) {
	t.Helper()
	if err := pluginbuildtest.WriteScript(file, script); err != nil {
		t.Fatal(err)
	}
}

// wantError fails the test unless err says text.
func wantError(t *testing.T, err error, text string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("error = %v, want one saying %q", err, text)
	}
}

// memoryStore is a site setting store in memory.
type memoryStore struct {
	values map[string]string
	// lookupErrs and updateErrs are the errors of the keys it cannot read or update.
	lookupErrs, updateErrs map[string]error
}

// Lookup returns the value of key and whether there is one.
func (m *memoryStore) Lookup(_ context.Context, key string) (string, bool, error) {
	value, found := m.values[key]
	return value, found, m.lookupErrs[key]
}

// Save stores values.
func (m *memoryStore) Save(_ context.Context, values map[string]string) error {
	maps.Copy(m.values, values)
	return nil
}

// Update stores what change returns for the values of keys.
func (m *memoryStore) Update(
	_ context.Context, keys []string, change func(map[string]string) (map[string]string, error),
) error {
	oldValues := map[string]string{}
	for _, key := range keys {
		if err := m.updateErrs[key]; err != nil {
			return err
		}
		oldValues[key] = m.values[key]
	}
	newValues, err := change(oldValues)
	maps.Copy(m.values, newValues)
	return err
}
