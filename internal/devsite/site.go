// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	// programName is the program of the site.
	programName = "gophenberg"
	// moduleFolderName is the folder of the Go module the program is built from.
	moduleFolderName = "module"
	// adminFolderName is the folder that holds the admin.
	adminFolderName = "admin"
	// dataFolderName is the folder that holds the uploaded files.
	dataFolderName = "data"
	// temporaryFolderName is the folder the go command works in.
	temporaryFolderName = "tmp"
	// lockName is the file one run of the command locks, which holds the address of its site.
	lockName = "lock"
	// seededMarkerName is the file that says the database holds the demo content.
	seededMarkerName = "seeded"
)

// site is the folder that holds all a site is made of.
type site struct {
	folder string
}

// siteOf returns the site of authorPlugin, whose folder is inside sitesFolder.
func siteOf(authorPlugin plugin, sitesFolder string) site {
	digits := fmt.Sprintf("%x", sha256.Sum256([]byte(authorPlugin.folder)))
	return site{folder: filepath.Join(sitesFolder, authorPlugin.manifest.ID+"-"+digits[:8])}
}

// path returns the path of the file below the site's folder that names lead to.
func (s site) path(names ...string) string {
	return filepath.Join(append([]string{s.folder}, names...)...)
}

// lock locks the site for this run alone, noting its address, and returns the unlock.
func (s site) lock(address string, flock func(fd, how int) error) (func(), error) {
	if err := os.MkdirAll(s.folder, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(s.path(lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		runningAddress, _ := io.ReadAll(file)
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("a site of this plugin runs at http://%s already, so stop that command first",
				runningAddress)
		}
		return nil, fmt.Errorf("locking %s: %w", s.path(lockName), err)
	}
	_ = file.Truncate(0)
	_, _ = file.WriteString(address)
	return func() { _ = errors.Join(flock(int(file.Fd()), syscall.LOCK_UN), file.Close()) }, nil
}

// prepareFolders writes the files of admin into the site and empties the folder the go command works in.
func (s site) prepareFolders(admin fs.FS) error {
	return errors.Join(
		os.RemoveAll(s.path(temporaryFolderName)), os.MkdirAll(s.path(temporaryFolderName), 0o700),
		os.RemoveAll(s.path(adminFolderName)), os.CopyFS(s.path(adminFolderName), admin),
	)
}

// isBuilt reports whether an earlier run built the program of the site.
func (s site) isBuilt() bool {
	_, err := os.Stat(s.path(programName))
	return err == nil
}

// reset removes the content of the site.
func (s site) reset() error {
	databaseFiles, _ := fs.Glob(os.DirFS(s.folder), databaseFilesPattern)
	var errs []error
	for _, name := range append([]string{seededMarkerName, dataFolderName}, databaseFiles...) {
		errs = append(errs, os.RemoveAll(s.path(name)))
	}
	return errors.Join(errs...)
}

// databaseURL returns the address of the site's database.
func (s site) databaseURL() string {
	return "sqlite:" + s.path(databaseName)
}

// isSeeded reports whether the site got its demo content.
func (s site) isSeeded() bool {
	_, err := os.Stat(s.path(seededMarkerName))
	return err == nil
}

// seed replaces all content of the site with the demo content of program, unless ctx ended.
func (s site) seed(ctx context.Context, program string, environ []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := errors.Join(s.reset(), os.WriteFile(s.path(databaseName), nil, 0o600)); err != nil {
		return err
	}
	if output, err := s.command(ctx, environ, program, "seed", "-yes").CombinedOutput(); err != nil {
		return fmt.Errorf("filling the new site: %w\n%s", err, bytes.TrimSpace(output))
	}
	return os.WriteFile(s.path(seededMarkerName), nil, 0o600)
}

// command returns the command that runs program with args in the site's folder, in a process group of its own.
func (s site) command(ctx context.Context, environ []string, program string, args ...string) *exec.Cmd {
	command := groupCommand(ctx, program, args...)
	command.Dir, command.Env = s.folder, environ
	return command
}

// settings returns the settings the site is started with under o.
func (s site) settings(o options) map[string]string {
	stopGrace := o.stopGrace.String()
	return map[string]string{
		"GOPHENBERG_DATABASE_URL":           s.databaseURL(),
		"GOPHENBERG_DATA_DIR":               s.path(dataFolderName),
		"GOPHENBERG_WEB_DIR":                s.path(adminFolderName),
		"GOPHENBERG_ADDR":                   o.address,
		"GOPHENBERG_UPDATE_CHECKS":          "false",
		"GOPHENBERG_SQLITE_BACKUP_INTERVAL": "0",
		"GOPHENBERG_SHUTDOWN_GRACE":         stopGrace,
		"GOPHENBERG_SHUTDOWN_CANCEL_GRACE":  stopGrace,
		"GOPHENBERG_SHUTDOWN_STOP_GRACE":    stopGrace,
		"GOPHENBERG_CRON_STOP_GRACE":        stopGrace,
		"GOPHENBERG_DEV_STOP_LIMIT":         o.stopLimit().String(),
	}
}

// toolchain returns the go command with environ, working inside the site's folder.
func (s site) toolchain(environ []string) toolchain {
	return toolchain{environ: environ, tempFolder: s.path(temporaryFolderName)}
}

// outputOfBuild returns a writer that passes lines on to output, authorPlugin's files named as in their own folder.
func (s site) outputOfBuild(authorPlugin plugin, output io.Writer) *lineWriter {
	relativeFolder, _ := filepath.Rel(s.path(moduleFolderName), authorPlugin.folder)
	pathReplacer := strings.NewReplacer(relativeFolder+"/", "", authorPlugin.folder+"/", "")
	return &lineWriter{handle: func(line string) { _, _ = fmt.Fprintln(output, pathReplacer.Replace(line)) }}
}

// build builds the program of the site with tools, passing what they say on to output.
func (s site) build(ctx context.Context, tools toolchain, output io.Writer) error {
	command := tools.command(ctx, s.path(moduleFolderName), "build", "-mod=mod", "-buildvcs=false",
		"-o", s.path(programName), ".")
	command.Stdout, command.Stderr = output, output
	if err := command.Run(); err != nil {
		return fmt.Errorf("building the site: %w", err)
	}
	return nil
}

// checkProgram returns an error when the site's program, only asked for its version, fails or does not end under o.
func (s site) checkProgram(ctx context.Context, environ []string, o options, output io.Writer) error {
	trialCtx, cancel := context.WithTimeout(ctx, o.startNotice)
	defer cancel()
	command := s.command(trialCtx, environ, s.path(programName), "version")
	command.WaitDelay = o.stopLimit()
	text, err := command.CombinedOutput()
	_ = killGroup(command)
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		return nil
	case errors.Is(trialCtx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("the new program of the site does not end within %s. Does a package variable or an init "+
			"function of the plugin wait for something?", o.startNotice)
	}
	_, _ = output.Write(text)
	return fmt.Errorf("the new program of the site ends at once: %w", err)
}
