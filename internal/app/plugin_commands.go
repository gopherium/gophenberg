// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/pluginbuild"
	"github.com/gopherium/gophenberg/internal/updater"
)

// pluginChangeCommand is a command that changes the plugins of a site by linking them into another build.
type pluginChangeCommand struct {
	gonsole.Command
	// changeOf works out what the command changes on site for the arguments of a line.
	changeOf func(ctx context.Context, site pluginbuild.Site, args []string) (pluginbuild.Change, error)
	binary   binary
}

// pluginCommands returns the commands that install, list, remove and update the plugins of a server install.
func pluginCommands(getenv func(string) string, exits *exitCodes, thisBinary binary) []gonsole.Command {
	commands := []gonsole.Command{{
		Name: "plugin:list", Summary: "list the plugins of this site and whether each one runs", JSON: true,
		Run: postgresOnly(getenv, "plugin:list", pluginListRun(thisBinary)),
	}}
	for _, command := range pluginChangeCommands() {
		command.binary = thisBinary
		command.Flags = retryFlag
		command.Run = postgresOnly(getenv, command.Name, exits.keep(command.run))
		commands = append(commands, command.Command)
	}
	return commands
}

// pluginChangeCommands returns the commands that change the plugins of a site, each with no run yet.
func pluginChangeCommands() []pluginChangeCommand {
	return []pluginChangeCommand{
		{
			Command: gonsole.Command{
				Name: "plugin:install", Summary: "install a plugin from the plugin repository, then ask for a restart",
				Args: []string{"id"},
			},
			changeOf: func(ctx context.Context, site pluginbuild.Site, args []string) (pluginbuild.Change, error) {
				return site.Install(ctx, args[0])
			},
		},
		{
			Command: gonsole.Command{
				Name: "plugin:remove", Summary: "remove a plugin and keep what it stored, then ask for a restart",
				Args: []string{"id"},
			},
			changeOf: func(ctx context.Context, site pluginbuild.Site, args []string) (pluginbuild.Change, error) {
				return site.Remove(ctx, args[0])
			},
		},
		{
			Command: gonsole.Command{
				Name: "plugin:update", Summary: "update one plugin, or all of them, then ask for a restart",
				OptionalArgs: []string{"id"},
			},
			changeOf: func(ctx context.Context, site pluginbuild.Site, args []string) (pluginbuild.Change, error) {
				if len(args) == 0 {
					return site.UpdateAll(ctx)
				}
				return site.Update(ctx, args[0])
			},
		},
	}
}

// retryFlag declares the flag of the commands that change the plugins of a site.
func retryFlag(fs *flag.FlagSet) {
	fs.Bool("retry", false, "switch to the new build although it failed its start check or was taken back before")
}

// run changes the plugins of the site, asking for a restart once current names a build with the changed plugins.
func (c pluginChangeCommand) run(ctx context.Context, call gonsole.Call) error {
	ctx, stop := untilHangup(ctx)
	defer stop()
	site, release, err := pluginSite(ctx, call, c.binary)
	if err != nil {
		return err
	}
	defer release()
	change, err := c.changeOf(ctx, site, call.Args)
	if err != nil {
		return c.errorWithHint(ctx, err, call.Args, 0)
	}
	for _, warning := range change.Warnings {
		_, _ = fmt.Fprintln(call.Stderr, warning)
	}
	summary := strings.Join(change.Summary, "\n")
	if change.SiteBuild == nil {
		_, err := fmt.Fprintln(call.Stdout, summary)
		return err
	}
	site.Job.SiteBuild = change.SiteBuild
	state, err := site.Job.Apply(ctx)
	if err != nil {
		return c.errorWithHint(ctx, err, call.Args, len(change.Summary))
	}
	_, printErr := fmt.Fprintln(call.Stdout, summary+"\n"+switchSummary(site.Job.Settings.Layout().Kept(), state))
	return errors.Join(printErr, restartError{buildName: state.To})
}

// untilHangup returns ctx, ended by a hangup of the terminal too unless this process ignores one, and what frees it.
func untilHangup(ctx context.Context) (context.Context, context.CancelFunc) {
	if signal.Ignored(syscall.SIGHUP) {
		return ctx, func() {}
	}
	return signal.NotifyContext(ctx, syscall.SIGHUP)
}

// pluginSite returns the site whose plugins thisBinary changes for call, once it can switch builds, and what closes it.
func pluginSite(ctx context.Context, call gonsole.Call, thisBinary binary) (pluginbuild.Site, func(), error) {
	settings, settingsErr := pluginbuild.SettingsFrom(call.Env)
	index, indexErr := indexOf(thisBinary.index)
	if err := errors.Join(settingsErr, indexErr); err != nil {
		return pluginbuild.Site{}, nil, err
	}
	job, release, err := applyJob(ctx, call, thisBinary)
	if err != nil {
		return pluginbuild.Site{}, nil, err
	}
	if err := job.CheckSiteBuildSupport(); err != nil {
		release()
		return pluginbuild.Site{}, nil, err
	}
	site := pluginbuild.Site{Job: job, Settings: settings, Stderr: call.Stderr}
	for _, manifest := range index.manifests {
		site.CompiledIDs = append(site.CompiledIDs, manifest.ID)
	}
	return site, release, nil
}

// errorWithHint returns err, which ended a change of pluginCount plugins, with what a person can run next, if anything.
func (c pluginChangeCommand) errorWithHint(ctx context.Context, err error, args []string, pluginCount int) error {
	switch {
	case errors.As(err, &updater.SwitchedError{}):
		return err
	case ctx.Err() != nil:
		return fmt.Errorf("this command was stopped before the switch, so the site runs as before and the same command "+
			"can run again: %w", err)
	case errors.Is(err, updater.ErrBuildBlocked):
		err = fmt.Errorf("%w, run %s -retry for that", err, strings.Join(append([]string{c.Name}, args...), " "))
	case errors.Is(err, updater.ErrRefused):
		return err
	}
	if pluginCount > 1 {
		err = fmt.Errorf("%w, and plugin:update <id> updates one plugin at a time", err)
	}
	return err
}
