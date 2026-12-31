// SPDX-License-Identifier: Apache-2.0

// Package devsite runs a plugin on its author's computer: a site built with it, started again when a file changes.
package devsite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Config says which plugin runs, on which Gophenberg, and where the command writes to.
type Config struct {
	// Folder is the folder of the plugin.
	Folder string
	// CoreFolder is the folder with the source of Gophenberg, empty to download that of Release.
	CoreFolder string
	// Release is the version of the running program, empty when it is no release.
	Release string
	// Program is the path of the running program, which fills a new site.
	Program string
	// RecordedVersion returns the version of the migration files of a plugin that a site's database records.
	RecordedVersion func(ctx context.Context, databaseURL, pluginID string) (string, error)
	// Admin holds the files of the admin.
	Admin fs.FS
	// Reset removes the content of the site first.
	Reset bool
	// Environ is the author's environment.
	Environ []string
	// Stdout takes what the command says about the site.
	Stdout io.Writer
	// Stderr takes the errors of a build and the log of the site.
	Stderr io.Writer
}

// Run runs a site with the plugin in cfg.Folder until ctx ends, building it again when a file of the plugin changes.
func Run(ctx context.Context, cfg Config) error {
	r, err := newRunner(cfg)
	if err != nil {
		return err
	}
	unlock, err := r.site.lock(r.options.address, syscall.Flock)
	if err != nil {
		return err
	}
	defer unlock()
	if err := r.prepare(ctx); err != nil && ctx.Err() == nil {
		return err
	}
	r.watch(ctx)
	return nil
}

// runner runs the site of one plugin, as the plugin and the author's variables were when the command started.
type runner struct {
	cfg               Config
	plugin            plugin
	authorEnvironment environment
	options           options
	site              site
	source            core
	database          database
	files             sourceFiles
	ignoredParts      []string
	process           *siteProcess
	lastStart         siteStart
	startNoticeTimer  <-chan time.Time
	hasStarted        bool
}

// newRunner returns the runner of the plugin and the settings cfg leads to.
func newRunner(cfg Config) (*runner, error) {
	folder, err := realFolder(cfg.Folder)
	if err != nil {
		return nil, err
	}
	authorPlugin, err := readPlugin(folder)
	if err != nil {
		return nil, err
	}
	authorEnvironment, err := environmentOf(cfg.Environ, folder)
	if err != nil {
		return nil, err
	}
	o, err := optionsOf(authorEnvironment)
	o.sitesFolder = realPath(o.sitesFolder)
	if err := errors.Join(err, o.checkSitesFolder(folder)); err != nil {
		return nil, err
	}
	s := siteOf(authorPlugin, o.sitesFolder)
	recordedVersion := func(ctx context.Context) (string, error) {
		return cfg.RecordedVersion(ctx, s.databaseURL(), authorPlugin.manifest.ID)
	}
	return &runner{
		cfg: cfg, plugin: authorPlugin, authorEnvironment: authorEnvironment, options: o, site: s,
		database: database{folder: s.folder, recordedVersion: recordedVersion}, process: &siteProcess{},
	}, nil
}

// realFolder returns the absolute path of folder without symbolic links.
func realFolder(folder string) (string, error) {
	folder, err := filepath.Abs(folder)
	if err == nil {
		folder, err = filepath.EvalSymlinks(folder)
	}
	return folder, err
}

// realPath returns path without the symbolic links in the part of it that is there.
func realPath(path string) string {
	parent := filepath.Dir(path)
	if resolvedPath, err := filepath.EvalSymlinks(path); err == nil || parent == path {
		return resolvedPath
	}
	return filepath.Join(realPath(parent), filepath.Base(path))
}

// prepare readies all a build needs: the folders, the source of Gophenberg and the content of a new site.
func (r *runner) prepare(ctx context.Context) error {
	err := errors.Join(r.checkCore(), checkGo(), checkAddress(r.options.address))
	if err != nil {
		return err
	}
	if err := r.site.prepareFolders(r.cfg.Admin); err != nil {
		return err
	}
	r.announceBuild()
	if r.source, err = r.findCore(ctx); err != nil {
		return err
	}
	if r.site.isSeeded() && !r.cfg.Reset {
		return nil
	}
	return r.site.seed(ctx, r.cfg.Program, r.siteEnviron(r.authorEnvironment))
}

// checkCore returns an error when nothing says which source of Gophenberg the site is built from.
func (r *runner) checkCore() error {
	if r.cfg.CoreFolder == "" && r.cfg.Release == "" {
		return errors.New("this program is no release, so name the folder with the source of Gophenberg: " +
			"gophenberg dev -core FOLDER")
	}
	return nil
}

// checkGo returns an error when this computer has no go command.
func checkGo() error {
	if _, err := exec.LookPath("go"); err != nil {
		return errors.New("this command builds the site with Go, and no go command is on the PATH. Get it from " +
			"https://go.dev/dl/")
	}
	return nil
}

// checkAddress returns an error when the site cannot listen at address.
func checkAddress(address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("%w. Name another one: GOPHENBERG_ADDR=localhost:8082 gophenberg dev", err)
	}
	return listener.Close()
}

// announceBuild says which site is built and what of the plugin it leaves out.
func (r *runner) announceBuild() {
	coreName := "Gophenberg " + r.cfg.Release
	if r.cfg.CoreFolder != "" {
		coreName = "the source of Gophenberg in " + r.cfg.CoreFolder
	}
	firstBuildNote := ""
	if !r.site.isBuilt() {
		firstBuildNote = " The first time takes a few minutes."
	}
	r.say("Building a site with the plugin %s and %s.%s", r.plugin.manifest.ID, coreName, firstBuildNote)
	r.reportIgnoredParts(r.plugin)
}

// say writes one line on the site to the author.
func (r *runner) say(format string, values ...any) {
	_, _ = fmt.Fprintf(r.cfg.Stdout, format+"\n", values...)
}

// warn writes one line on a problem to the author.
func (r *runner) warn(format string, values ...any) {
	_, _ = fmt.Fprintf(r.cfg.Stderr, format+"\n", values...)
}

// findCore returns the source of Gophenberg in the folder the author named, else that of the program's release.
func (r *runner) findCore(ctx context.Context) (core, error) {
	if r.cfg.CoreFolder == "" {
		tools := r.site.toolchain(r.siteEnviron(r.authorEnvironment))
		return downloadCore(ctx, tools, r.site.folder, r.cfg.Release)
	}
	folder, err := realFolder(r.cfg.CoreFolder)
	if err != nil {
		return core{}, err
	}
	source, err := coreIn(folder, "")
	if err != nil {
		return core{}, err
	}
	return source, source.checkVersion()
}

// siteEnviron returns the environment of the site with the variables of authorEnvironment.
func (r *runner) siteEnviron(authorEnvironment environment) []string {
	return authorEnvironment.siteEnviron(r.site.settings(r.options))
}
