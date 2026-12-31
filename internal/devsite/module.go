// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gopherium/framework/pluginkit/wire"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/gopherium/gophenberg/internal/wiring"
)

// sitePath is the path of the Go module a site is built from.
const sitePath = corePath + "/devsite"

// goSumName is the file that keeps the checksums of the downloaded modules.
const goSumName = "go.sum"

// pluginsFolderName is the folder of a module that holds one folder for each plugin.
const pluginsFolderName = "plugins"

// stopSource is the Go file that ends a site once the command that started it is gone.
const stopSource = `package main

import (
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

// init stops the site when its input ends, killing all that still runs in its process group after the stop limit.
func init() {
	if len(os.Args) < 2 || os.Args[1] != "serve" {
		return
	}
	stopLimit, err := time.ParseDuration(os.Getenv("GOPHENBERG_DEV_STOP_LIMIT"))
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		if err == nil {
			wholeSeconds := strconv.Itoa(int(stopLimit.Seconds()) + 1)
			_ = exec.Command("/bin/sh", "-c", "sleep "+wholeSeconds+" && kill -9 0").Start()
		}
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
	}()
}
`

// writeModule writes the Go module of authorPlugin's site from source into folder, where only go.sum stays.
func writeModule(folder string, source core, authorPlugin plugin) error {
	id := authorPlugin.manifest.ID
	if _, err := os.Stat(filepath.Join(source.folder, pluginsFolderName, id)); err == nil {
		return fmt.Errorf("%s: the id %q belongs to a plugin of Gophenberg, so take another one", manifestName, id)
	}
	if err := source.checkSDK(authorPlugin); err != nil {
		return err
	}
	if err := emptyModule(folder); err != nil {
		return err
	}
	mainText, err := os.ReadFile(filepath.Join(source.folder, "cmd", "gophenberg", "main.go"))
	manifestFolder := filepath.Join(folder, pluginsFolderName, id)
	manifestFile := filepath.Join(manifestFolder, manifestName)
	if err := errors.Join(
		err, os.MkdirAll(manifestFolder, 0o755), os.WriteFile(manifestFile, authorPlugin.manifestText, 0o644),
		os.WriteFile(filepath.Join(folder, "main.go"), mainText, 0o644),
		os.WriteFile(filepath.Join(folder, "stop.go"), []byte(stopSource), 0o644),
		os.WriteFile(filepath.Join(folder, goModName), siteGoMod(source, authorPlugin), 0o644),
	); err != nil {
		return err
	}
	if err := wire.Run(folder, wiringOf(folder, source)); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), manifestFile, manifestName))
	}
	return nil
}

// emptyModule makes folder and removes all it holds but its go.sum.
func emptyModule(folder string) error {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return os.MkdirAll(folder, 0o755)
	}
	for _, entry := range entries {
		if entry.Name() != goSumName {
			err = errors.Join(err, os.RemoveAll(filepath.Join(folder, entry.Name())))
		}
	}
	return err
}

// wiringOf returns how the plugins of the core and the author's are wired into the module in folder.
func wiringOf(folder string, source core) wire.Config {
	corePlugins, _ := filepath.Rel(folder, filepath.Join(source.folder, pluginsFolderName))
	cfg := wiring.Release
	cfg.GoWiringPath, cfg.ManifestIndexPath, cfg.TSWiringPath = "plugins_gen.go", "plugins_index.json", "plugins.ts"
	cfg.Roots = []string{corePlugins, pluginsFolderName}
	return cfg
}

// siteGoMod returns the go.mod of authorPlugin's site on source alone, with its SDK too when source is a folder.
func siteGoMod(source core, authorPlugin plugin) []byte {
	goMod := new(modfile.File)
	_ = goMod.AddModuleStmt(sitePath)
	_ = goMod.AddGoStmt(source.goMod.Go.Version)
	pluginPath := authorPlugin.goMod.Module.Mod.Path
	goMod.AddNewRequire(pluginPath, versionFor(pluginPath), false)
	_ = goMod.AddReplace(pluginPath, "", authorPlugin.folder, "")
	goMod.AddNewRequire(corePath, "v"+cmp.Or(source.release, "0.0.0"), false)
	if source.release == "" {
		_ = goMod.AddReplace(corePath, "", source.folder, "")
		_ = goMod.AddReplace(sdkPath, "", filepath.Join(source.folder, "sdk"), "")
		_ = goMod.AddReplace(sdkTestPath, "", filepath.Join(source.folder, "sdk", "sdktest"), "")
	} else {
		_ = goMod.AddReplace(corePath, "", corePath, "v"+source.release)
	}
	text, _ := goMod.Format()
	return text
}

// versionFor returns a version the module at path may have, whatever its major version is.
func versionFor(path string) string {
	_, pathMajor, _ := module.SplitPathVersion(path)
	return cmp.Or(module.PathMajorPrefix(pathMajor), "v0") + ".0.0"
}
