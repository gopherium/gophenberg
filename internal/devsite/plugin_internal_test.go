// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// notesGoMod is the go.mod of the plugin the tests run.
const notesGoMod = "module example.com/notes\n\ngo 1.27\n\nrequire github.com/gopherium/gophenberg/sdk v0.7.0\n"

// notesManifest is the plugin.json of the plugin the tests run.
const notesManifest = `{"id": "notes", "name": "Notes", "backend": "example.com/notes"}`

// writeFiles writes each text of textByName into folder under its slash path, making the folders above it.
func writeFiles(t *testing.T, folder string, textByName map[string]string) {
	t.Helper()

	for name, text := range textByName {
		file := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatalf("making the folder of %s: %v", name, err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
}

// pluginFolder returns a new folder that holds goMod and manifest, leaving out an empty one.
func pluginFolder(t *testing.T, goMod, manifest string) string {
	t.Helper()

	folder := t.TempDir()
	for name, text := range map[string]string{goModName: goMod, manifestName: manifest} {
		if text != "" {
			writeFiles(t, folder, map[string]string{name: text})
		}
	}
	return folder
}

func TestReadPluginTellsWhatTheFolderHolds(t *testing.T) {
	t.Parallel()

	folder := pluginFolder(t, notesGoMod, notesManifest)

	plugin, err := readPlugin(folder)

	if err != nil {
		t.Fatalf("readPlugin() = %v, want the plugin", err)
	}
	if plugin.manifest.ID != "notes" || plugin.goMod.Module.Mod.Path != "example.com/notes" || plugin.folder != folder {
		t.Errorf("readPlugin() = %q of the module %q in %s, want notes of example.com/notes in %s", plugin.manifest.ID,
			plugin.goMod.Module.Mod.Path, plugin.folder, folder)
	}
	if string(plugin.manifestText) != notesManifest {
		t.Errorf("the text of plugin.json is %q, want it as the folder holds it", plugin.manifestText)
	}
}

func TestReadPluginTakesAPluginThatListsSQLiteOrNoEngineAtAll(t *testing.T) {
	t.Parallel()

	for _, manifest := range []string{
		`{"id": "notes", "name": "Notes", "backend": "example.com/notes", "engines": ["postgres", "sqlite"]}`,
		`{"id": "notes", "name": "Notes", "backend": "example.com/notes/backend", "engines": []}`,
	} {
		if _, err := readPlugin(pluginFolder(t, notesGoMod, manifest)); err != nil {
			t.Errorf("readPlugin() of %s = %v, want the plugin", manifest, err)
		}
	}
}

func TestReadPluginNamesTheFileAndTheWayOut(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		goMod, manifest, want string
	}{
		"no go.mod": {"", notesManifest,
			"no go.mod in this folder, so there is no plugin to run. Go to the folder of a plugin, or write a new one with " +
				"gophenberg plugin:create"},
		"a broken go.mod":       {"modul example.com/notes\n", notesManifest, "go.mod:1: unknown directive: modul"},
		"a go.mod with no path": {"go 1.27\n", notesManifest, "go.mod: the line that names the module is missing"},
		"no plugin.json":        {notesGoMod, "", "no plugin.json in this folder"},
		"a broken plugin.json":  {notesGoMod, `{"id": 7}`, "plugin.json: "},
		"a missing id":          {notesGoMod, `{"name": "Notes"}`, `plugin.json: id "" must match`},
		"an id that is a path":  {notesGoMod, `{"id": "../notes"}`, `plugin.json: id "../notes" must match`},
		"no name": {notesGoMod, `{"id": "notes", "backend": "example.com/notes"}`,
			"plugin.json: name is required"},
		"a reserved id": {notesGoMod, `{"id": "account", "name": "Account", "backend": "example.com/notes"}`,
			"plugin.json: id \"account\" is reserved"},
		"no backend": {notesGoMod, `{"id": "notes", "name": "Notes", "frontend": "@example/notes"}`,
			"plugin.json: backend is missing, and a site can run a plugin only by its Go package"},
		"a backend of another module": {notesGoMod, `{"id": "notes", "name": "Notes", "backend": "example.com/notesapp"}`,
			"plugin.json: the backend example.com/notesapp is no package of the module example.com/notes that go.mod names"},
		"engines without sqlite": {notesGoMod,
			`{"id": "notes", "name": "Notes", "backend": "example.com/notes", "engines": ["postgres"]}`,
			"plugin.json: engines lists no sqlite, and this command runs the site on SQLite only"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := readPlugin(pluginFolder(t, tc.goMod, tc.manifest))

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("readPlugin() = %v, want an error holding %q", err, tc.want)
			}
		})
	}
}

func TestReadPluginPassesOnWhyAFileCannotBeRead(t *testing.T) {
	t.Parallel()

	for _, name := range []string{goModName, manifestName} {
		folder := pluginFolder(t, notesGoMod, notesManifest)
		if err := os.Remove(filepath.Join(folder, name)); err != nil {
			t.Fatalf("removing %s: %v", name, err)
		}
		if err := os.Mkdir(filepath.Join(folder, name), 0o755); err != nil {
			t.Fatalf("making a folder called %s: %v", name, err)
		}

		if _, err := readPlugin(folder); err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Errorf("readPlugin() with a folder called %s = %v, want why it cannot be read", name, err)
		}
	}
}

func TestIgnoredPartsNameWhatTheSiteLeavesOut(t *testing.T) {
	t.Parallel()

	plugin, err := readPlugin(pluginFolder(t, notesGoMod+"\nreplace example.com/lib => ../lib\n",
		`{"id": "notes", "name": "Notes", "backend": "example.com/notes", "frontend": "@example/notes"}`))
	if err != nil {
		t.Fatalf("reading the plugin: %v", err)
	}

	got := strings.Join(plugin.ignoredParts(), "\n")

	for _, want := range []string{"replace lines of go.mod", "admin screens"} {
		if !strings.Contains(got, want) {
			t.Errorf("ignoredParts() = %q, want a line on the %s", got, want)
		}
	}
}

func TestIgnoredPartsAreNoneForAPluginTheSiteRunsWhole(t *testing.T) {
	t.Parallel()

	plugin, err := readPlugin(pluginFolder(t, notesGoMod, notesManifest))
	if err != nil {
		t.Fatalf("reading the plugin: %v", err)
	}

	if got := plugin.ignoredParts(); len(got) != 0 {
		t.Errorf("ignoredParts() = %q, want none", got)
	}
}
