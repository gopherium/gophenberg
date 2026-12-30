// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"github.com/gopherium/gophenberg/internal/version"
)

const (
	// corePath is the path of Gophenberg's Go module.
	corePath = "github.com/gopherium/gophenberg"
	// sdkPath is the path of the SDK's Go module.
	sdkPath = corePath + "/sdk"
	// sdkTestPath is the path of the Go module that holds the test kit.
	sdkTestPath = sdkPath + "/sdktest"
	// versionFile is the file in the source of Gophenberg that holds its version.
	versionFile = "internal/version/VERSION"
)

// core is the source of Gophenberg a site is built from, its release empty when the author named the folder.
type core struct {
	folder  string
	goMod   *modfile.File
	release string
}

// coreIn returns the source of Gophenberg in folder, that of release unless it is empty.
func coreIn(folder, release string) (core, error) {
	goMod, err := readGoMod(folder)
	isGophenberg := err == nil && goMod.Go != nil && goMod.Module.Mod.Path == corePath
	if !isGophenberg {
		return core{}, fmt.Errorf("%s does not hold the source of Gophenberg", folder)
	}
	return core{folder: folder, goMod: goMod, release: release}, nil
}

// downloadCore returns the source of release, which the go command of tools downloads once and keeps.
func downloadCore(ctx context.Context, tools toolchain, folder, release string) (core, error) {
	answer, err := tools.command(ctx, folder, "mod", "download", "-json", corePath+"@v"+release).Output()
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		err = fmt.Errorf("%w\n%s", err, bytes.TrimSpace(exitError.Stderr))
	}
	var download struct{ Dir, Error string }
	if jsonErr := json.Unmarshal(answer, &download); jsonErr == nil && download.Error != "" {
		err = errors.New(download.Error)
	}
	if err != nil {
		return core{}, fmt.Errorf("downloading the source of Gophenberg %s: %w", release, err)
	}
	return coreIn(download.Dir, release)
}

// checkVersion returns an error when c is too old for the database this program gives a new site.
func (c core) checkVersion() error {
	text, err := os.ReadFile(filepath.Join(c.folder, filepath.FromSlash(versionFile)))
	if err != nil {
		return err
	}
	if coreVersion := strings.TrimSpace(string(text)); version.Before(coreVersion, version.Minimum()) {
		return fmt.Errorf("%s holds Gophenberg %s, and this program makes sites for %s or newer, so get a newer source",
			c.folder, coreVersion, version.Minimum())
	}
	return nil
}

// requiredVersion returns the version of the module at path that goMod requires, empty when it requires none.
func requiredVersion(goMod *modfile.File, path string) string {
	for _, require := range goMod.Require {
		if require.Mod.Path == path {
			return require.Mod.Version
		}
	}
	return ""
}

// checkSDK returns an error when p needs a newer SDK than the release c is.
func (c core) checkSDK(p plugin) error {
	pluginSDK, coreSDK := requiredVersion(p.goMod, sdkPath), requiredVersion(c.goMod, sdkPath)
	if c.release == "" || semver.Compare(pluginSDK, coreSDK) <= 0 {
		return nil
	}
	return fmt.Errorf("the plugin needs the SDK %s, and Gophenberg %s holds %s. Get a newer Gophenberg, or run "+
		"go get %s@%s", pluginSDK, c.release, coreSDK, sdkPath, coreSDK)
}
