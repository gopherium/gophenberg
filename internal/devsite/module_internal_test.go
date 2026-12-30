// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// notesPlugin returns the plugin notes in a new folder with goMod as its go.mod.
func notesPlugin(t *testing.T, goMod string) plugin {
	t.Helper()

	folder := pluginFolder(t, goMod, notesManifest)
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"hello"`)})
	p, err := readPlugin(folder)
	if err != nil {
		t.Fatalf("reading the plugin: %v", err)
	}
	return p
}

// goModIn returns the go.mod of the module in folder.
func goModIn(t *testing.T, folder string) *modfile.File {
	t.Helper()

	goMod, err := readGoMod(folder)
	if err != nil {
		t.Fatalf("reading the go.mod of the site: %v", err)
	}
	return goMod
}

// replacements returns the folder each module of goMod is replaced by.
func replacements(goMod *modfile.File) map[string]string {
	folderByModule := map[string]string{}
	for _, replace := range goMod.Replace {
		folderByModule[replace.Old.Path] = replace.New.Path
	}
	return folderByModule
}

func TestASiteFromAFolderTakesTheWholeCoreFromThere(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	p, folder := notesPlugin(t, notesGoMod), t.TempDir()

	if err := writeModule(folder, source, p); err != nil {
		t.Fatalf("writeModule() = %v, want a module", err)
	}

	goMod := goModIn(t, folder)
	got := replacements(goMod)
	for path, want := range map[string]string{
		corePath: source.folder, sdkPath: filepath.Join(source.folder, "sdk"),
		sdkTestPath: filepath.Join(source.folder, "sdk", "sdktest"), "example.com/notes": p.folder,
	} {
		if got[path] != want {
			t.Errorf("%s is replaced by %q, want %q", path, got[path], want)
		}
	}
	if path := goMod.Module.Mod.Path; path != "github.com/gopherium/gophenberg/devsite" {
		t.Errorf("the module of the site is %s, want a path below the one of the core", path)
	}
}

func TestASiteFromAReleaseTakesThatReleaseAlone(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), standInRelease)
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	p, folder := notesPlugin(t, notesGoMod), t.TempDir()

	if err := writeModule(folder, source, p); err != nil {
		t.Fatalf("writeModule() = %v, want a module", err)
	}

	goMod := goModIn(t, folder)
	if got := requiredVersion(goMod, corePath); got != "v"+standInRelease {
		t.Errorf("the site requires Gophenberg %q, want v%s", got, standInRelease)
	}
	replacedModules := map[string]module.Version{}
	for _, replace := range goMod.Replace {
		replacedModules[replace.Old.Path] = replace.New
	}
	want := map[string]module.Version{
		"example.com/notes": {Path: p.folder}, corePath: {Path: corePath, Version: "v" + standInRelease},
	}
	if !maps.Equal(replacedModules, want) {
		t.Errorf("the site replaces %v, want %v", replacedModules, want)
	}
}

func TestTheSiteHoldsThePluginsOfTheCoreAndTheAuthors(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	folder := t.TempDir()

	if err := writeModule(folder, source, notesPlugin(t, notesGoMod)); err != nil {
		t.Fatalf("writeModule() = %v, want a module", err)
	}

	index, err := os.ReadFile(filepath.Join(folder, "plugins_index.json"))
	if err != nil {
		t.Fatalf("reading the index of the plugins: %v", err)
	}
	var manifests []struct{ ID string }
	if err := json.Unmarshal(index, &manifests); err != nil {
		t.Fatalf("reading the index %s: %v", index, err)
	}
	if len(manifests) != 2 || manifests[0].ID != "feed" || manifests[1].ID != "notes" {
		t.Errorf("the site holds the plugins %+v, want feed and notes", manifests)
	}
}

func TestAModuleIsWrittenAnewButKeepsItsChecksums(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		"go.sum": "checksums", "go.mod": "of the last build", "plugins/memo/plugin.json": "{}", "old.go": "package main",
	})

	if err := writeModule(folder, source, notesPlugin(t, notesGoMod)); err != nil {
		t.Fatalf("writeModule() = %v, want a module", err)
	}

	if text, err := os.ReadFile(filepath.Join(folder, "go.sum")); string(text) != "checksums" {
		t.Errorf("go.sum holds %q, %v, want it kept", text, err)
	}
	for _, name := range []string{"old.go", "plugins/memo"} {
		if _, err := os.Stat(filepath.Join(folder, name)); err == nil {
			t.Errorf("%s of the last build is still there, want it gone", name)
		}
	}
}

func TestAPluginOfAnyMajorVersionIsRequiredUnderAVersionThatFits(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]string{
		"example.com/notes": "v0.0.0", "example.com/notes/v3": "v3.0.0", "gopkg.in/notes.v2": "v2.0.0", "notes": "v0.0.0",
	} {
		if got := versionFor(path); got != want {
			t.Errorf("versionFor(%s) = %s, want %s", path, got, want)
		}
	}
}

func TestAModuleWithSpacesInItsPathsCanBeReadBack(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	p, folder := notesPlugin(t, notesGoMod), t.TempDir()
	p.folder = filepath.Join(t.TempDir(), "my notes")

	if err := writeModule(folder, source, p); err != nil {
		t.Fatalf("writeModule() = %v, want a module", err)
	}

	if got := replacements(goModIn(t, folder))["example.com/notes"]; got != p.folder {
		t.Errorf("the plugin is replaced by %q, want %q", got, p.folder)
	}
}

func TestAWrongManifestIsNamedAsTheAuthorKnowsIt(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	p := notesPlugin(t, notesGoMod)
	p.manifestText = []byte(`{"id": "notes", "backend": "example.com/notes"}`)

	err = writeModule(t.TempDir(), source, p)

	if err == nil || err.Error() != "pluginwire: plugin.json: name is required" {
		t.Errorf("writeModule() of a plugin with no name = %v, want the file and the missing name", err)
	}
}

func TestAnIDOfAPluginOfTheCoreIsRejected(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	p := notesPlugin(t, notesGoMod)
	p.manifest.ID = "feed"

	err = writeModule(t.TempDir(), source, p)

	if want := `plugin.json: the id "feed" belongs to a plugin of Gophenberg, so take another one`; err == nil ||
		err.Error() != want {
		t.Errorf("writeModule() = %v, want %q", err, want)
	}
}

func TestAModuleThatCannotBeWrittenIsAnError(t *testing.T) {
	t.Parallel()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	p := notesPlugin(t, notesGoMod)
	if err := os.Remove(filepath.Join(source.folder, "cmd", "gophenberg", "main.go")); err != nil {
		t.Fatalf("removing the main.go of the core: %v", err)
	}

	if err := writeModule(t.TempDir(), source, p); err == nil || !strings.Contains(err.Error(), "main.go") {
		t.Errorf("writeModule() from a core with no main.go = %v, want an error naming the file", err)
	}

	file := filepath.Join(t.TempDir(), "file")
	writeFiles(t, filepath.Dir(file), map[string]string{"file": ""})
	if err := writeModule(file, source, p); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("writeModule() into a file = %v, want that it is no folder", err)
	}
}

func TestAFolderWithoutTheSourceOfGophenbergIsNoCore(t *testing.T) {
	t.Parallel()

	for name, folder := range map[string]string{
		"no go.mod": t.TempDir(), "another module": pluginFolder(t, notesGoMod, ""),
		"no version of Go": pluginFolder(t, "module github.com/gopherium/gophenberg\n", ""),
	} {
		if _, err := coreIn(folder, ""); err == nil || err.Error() != folder+" does not hold the source of Gophenberg" {
			t.Errorf("coreIn() of a folder with %s = %v, want that it holds no source of Gophenberg", name, err)
		}
	}
}

func TestAPluginThatNeedsANewerSDKThanTheReleaseIsRejected(t *testing.T) {
	t.Parallel()

	coreFolder := standInCore(t)
	releasedCore, err := coreIn(coreFolder, standInRelease)
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	newerPlugin := notesPlugin(t, strings.Replace(notesGoMod, "sdk v0.7.0", "sdk v0.8.0", 1))

	err = writeModule(t.TempDir(), releasedCore, newerPlugin)

	want := "the plugin needs the SDK v0.8.0, and Gophenberg 0.22.0 holds v0.7.0. Get a newer Gophenberg, or run " +
		"go get github.com/gopherium/gophenberg/sdk@v0.7.0"
	if err == nil || err.Error() != want {
		t.Errorf("writeModule() = %v, want %q", err, want)
	}
	folderCore, err := coreIn(coreFolder, "")
	if err != nil {
		t.Fatalf("coreIn() = %v, want the core", err)
	}
	if err := folderCore.checkSDK(newerPlugin); err != nil {
		t.Errorf("checkSDK() on a core from a folder = %v, want none, its SDK is that of the folder", err)
	}
	for _, goMod := range []string{notesGoMod, strings.Replace(notesGoMod, "sdk v0.7.0", "sdk v0.6.0", 1),
		"module example.com/notes\n"} {
		if err := releasedCore.checkSDK(notesPlugin(t, goMod)); err != nil {
			t.Errorf("checkSDK() of a plugin with %q = %v, want none", goMod, err)
		}
	}
}
