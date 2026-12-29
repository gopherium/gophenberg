// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/devsite"
	"github.com/gopherium/gophenberg/internal/sqlite"
	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/internal/webui"
)

// devCommandName is the name of the command that runs a plugin on its author's computer.
const devCommandName = "dev"

// devCommand returns the command that runs the plugin in the current folder on a site of thisBinary's release.
func devCommand(thisBinary binary) gonsole.Command {
	return gonsole.Command{
		Name:    devCommandName,
		Summary: "run the plugin in this folder on a site of its own, on your own computer",
		Flags:   devFlags,
		Run:     runDev(thisBinary),
	}
}

// devFlags declares the flags of dev.
func devFlags(fs *flag.FlagSet) {
	fs.String("core", "", "the `folder` with the source of Gophenberg to build the site from, needed when this "+
		"program is no release")
	fs.Bool("reset", false, "delete the content of the site and start with a new one")
}

// runDev returns the run of dev, which ends with its context or a closed terminal.
func runDev(thisBinary binary) func(context.Context, gonsole.Call) error {
	return func(ctx context.Context, call gonsole.Call) error {
		ctx, stop := signal.NotifyContext(ctx, syscall.SIGHUP)
		defer stop()
		signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
		program, _ := os.Executable()
		return devsite.Run(ctx, devsite.Config{
			Folder: ".", CoreFolder: call.Flags["core"], Release: thisBinary.release(), Program: program,
			RecordedVersion: recordedPluginVersion, Admin: webui.FS(),
			Reset: call.Flags["reset"] == "true", Environ: os.Environ(),
			Stdout: call.Stdout, Stderr: call.Stderr,
		})
	}
}

// recordedPluginVersion returns the version of a plugin's migration files that the SQLite file at databaseURL records.
func recordedPluginVersion(ctx context.Context, databaseURL, pluginID string) (string, error) {
	siteSettings := map[string]string{settingsPrefix + "DATABASE_URL": databaseURL}
	handle, err := handleOpener(func(name string) string { return siteSettings[name] })(ctx, databaseURL)
	if err != nil {
		return "", err
	}
	versions, err := sqlite.NewPluginStore(handle).Versions(ctx)
	return versions[pluginID], errors.Join(err, handle.Close())
}

// release returns the version b is a release of, empty for a custom build.
func (b binary) release() string {
	if b.stamp == "" {
		return ""
	}
	return version.Version()
}
