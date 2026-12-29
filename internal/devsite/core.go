// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

const (
	// corePath is the path of Gophenberg's Go module.
	corePath = "github.com/gopherium/gophenberg"
	// sdkPath is the path of the SDK's Go module.
	sdkPath = corePath + "/sdk"
	// sdkTestPath is the path of the Go module that holds the test kit.
	sdkTestPath = sdkPath + "/sdktest"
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
	if err != nil || goMod.Module.Mod.Path != corePath {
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
