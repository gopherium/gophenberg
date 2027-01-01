// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gopherium/framework/pluginkit/wire"
	"golang.org/x/mod/modfile"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

const (
	// goModName is the file that names a Go module and what it requires.
	goModName = "go.mod"
	// manifestName is the file that describes a plugin.
	manifestName = "plugin.json"
)

// plugin is the plugin in the author's folder: its go.mod, its manifest and the manifest's text.
type plugin struct {
	folder       string
	goMod        *modfile.File
	manifest     wire.Manifest
	manifestText []byte
}

// readPlugin returns the plugin in folder, or an error naming the file that stops a site from running it.
func readPlugin(folder string) (plugin, error) {
	goMod, err := readGoMod(folder)
	if err != nil {
		return plugin{}, err
	}
	text, err := os.ReadFile(filepath.Join(folder, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return plugin{}, fmt.Errorf("no %s in this folder, so there is no plugin to run", manifestName)
	}
	if err != nil {
		return plugin{}, err
	}
	manifest, err := wire.Read(os.DirFS(folder))
	if err == nil {
		err = checkManifest(manifest, goMod.Module.Mod.Path)
	}
	if err != nil {
		return plugin{}, fmt.Errorf("%s: %w", manifestName, err)
	}
	return plugin{folder: folder, goMod: goMod, manifest: manifest, manifestText: text}, nil
}

// readGoMod returns the go.mod of folder, or an error saying what is wrong with it.
func readGoMod(folder string) (*modfile.File, error) {
	text, err := os.ReadFile(filepath.Join(folder, goModName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no %s in this folder, so there is no plugin to run. Go to the folder of a plugin, or "+
			"write a new one with gophenberg plugin:create", goModName)
	}
	if err != nil {
		return nil, err
	}
	goMod, err := modfile.Parse(goModName, text, nil)
	if err != nil {
		return nil, err
	}
	if goMod.Module == nil {
		return nil, fmt.Errorf("%s: the line that names the module is missing", goModName)
	}
	return goMod, nil
}

// checkManifest returns why a site on SQLite cannot run the plugin of manifest from the module at modulePath.
func checkManifest(manifest wire.Manifest, modulePath string) error {
	if err := wire.CheckID(manifest, rules.ReservedIDs()); err != nil {
		return err
	}
	if manifest.Backend == "" {
		return errors.New("backend is missing, and a site can run a plugin only by its Go package")
	}
	if manifest.Backend != modulePath && !strings.HasPrefix(manifest.Backend, modulePath+"/") {
		return fmt.Errorf("the backend %s is no package of the module %s that %s names", manifest.Backend, modulePath,
			goModName)
	}
	if len(manifest.Engines) > 0 && !slices.Contains(manifest.Engines, string(sdk.SQLite)) {
		return fmt.Errorf("engines lists no %s, and this command runs the site on SQLite only", sdk.SQLite)
	}
	return nil
}

// ignoredParts returns a line on each part of the plugin the site leaves out.
func (p plugin) ignoredParts() []string {
	var lines []string
	if len(p.goMod.Replace) > 0 {
		lines = append(lines, "The replace lines of go.mod are not used, as on a site that installs the plugin.")
	}
	if p.manifest.Frontend != "" {
		lines = append(lines, "The plugin's admin screens are not shown, this command runs its Go package only.")
	}
	return lines
}
