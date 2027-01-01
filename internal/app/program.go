// SPDX-License-Identifier: Apache-2.0

// Package app runs the gophenberg command line and the site it serves over the plugins it is handed.
package app

import (
	"context"
	"log/slog"
	"slices"

	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/gonsole"
	accounts "github.com/gopherium/framework/gonsole/auth"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/internal/installer"
	"github.com/gopherium/gophenberg/internal/pluginbuild"
	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/sdk"
)

// Main runs the gophenberg command line of the compiled plugins and their manifest index, answering its exit code.
func Main(getenv func(string) string, plugins []pluginkit.Registration[sdk.Deps, sdk.Plugin], index []byte) int {
	exits := &exitCodes{}
	return exits.of(gonsole.Main(commandLine(getenv, binaryOf(plugins, index), exits)))
}

// Program returns the gophenberg command line over getenv and the compiled plugins, with no manifest index.
func Program(getenv func(string) string, plugins []pluginkit.Registration[sdk.Deps, sdk.Plugin]) gonsole.Program {
	return ProgramWithIndex(getenv, plugins, nil)
}

// ProgramWithIndex returns the gophenberg command line over getenv, the compiled plugins and their manifest index.
func ProgramWithIndex(
	getenv func(string) string, plugins []pluginkit.Registration[sdk.Deps, sdk.Plugin], index []byte,
) gonsole.Program {
	return commandLine(getenv, binaryOf(plugins, index), &exitCodes{})
}

// binaryOf returns this binary: the compiled plugins, their manifest index, and the stamp and name of its build.
func binaryOf(plugins registrations, index []byte) binary {
	return binary{plugins: plugins, index: index, stamp: version.Stamp(), buildName: version.BuildName()}
}

// commandLine returns the command line of thisBinary, keeping in exits the code a run asks for.
func commandLine(getenv func(string) string, thisBinary binary, exits *exitCodes) gonsole.Program {
	roles := goncierge.New()
	accountCommandsConfig := accountConfig(roles, getenv)
	siteHolder := &siteStoresHolder{}
	operatorCommands := slices.Concat(
		updateCommands(getenv, exits, thisBinary), pluginCommands(getenv, exits, thisBinary),
		serverCommands(installer.RealMachine()),
		[]gonsole.Command{
			databaseBackupCommand(), databaseOwnerCommand(getenv), devCommand(thisBinary), pluginCreateCommand(thisBinary),
		},
	)
	return gonsole.Program{
		Name:       "gophenberg",
		Title:      "Gophenberg",
		Version:    version.Version(),
		Footer:     "Every command is described at https://docs.gophenberg.org/self-hosting/commands/",
		Env:        settingsEnv(getenv),
		Database:   "DATABASE_URL",
		Open:       handleOpener(getenv),
		Serve:      exits.keep(serveCommand(thisBinary)),
		Validate:   validate(accountCommandsConfig),
		Migrations: migrations(getenv),
		Seed:       siteHolder.seed,
		Commands:   coreCommands(accountCommandsConfig, thisBinary, operatorCommands...),
		Plugins:    pluginLoaderOf(thisBinary, roles, siteHolder),
		Authorize:  accounts.Authorize(accountCommandsConfig),
		Record:     accounts.Record(accountCommandsConfig),
	}
}

// coreCommands returns the core's own commands: the account ones, about for thisBinary, then operatorCommands.
func coreCommands(cfg accounts.Config, thisBinary binary, operatorCommands ...gonsole.Command) []gonsole.Command {
	return append(append(accounts.Commands(cfg), accounts.Records(cfg), aboutCommand(thisBinary)), operatorCommands...)
}

// serveCommand returns the command that serves the site of thisBinary on the run's one handle.
func serveCommand(thisBinary binary) func(context.Context, gonsole.Call) error {
	return func(ctx context.Context, call gonsole.Call) error {
		return serveSite(ctx, call.Env.Getenv, call.Stderr, thisBinary, call.DB)
	}
}

// validate returns the check of every setting the site serves under, the SQLite ones on SQLite, and cfg's hooks.
func validate(cfg accounts.Config) func(context.Context, gonsole.Call) error {
	return func(_ context.Context, call gonsole.Call) error {
		settings, err := loadRunConfig(call.Env.Getenv)
		if err != nil {
			return err
		}
		if _, err := inviteSenderFrom(settings, slog.New(slog.DiscardHandler)); err != nil {
			return err
		}
		if _, err := pluginbuild.SettingsFrom(call.Env); err != nil {
			return err
		}
		if onSQLite(settings.databaseURL) {
			if err := checkSQLite(call.Env, settings.databaseURL); err != nil {
				return err
			}
		}
		return cfg.Validate(call.Env)
	}
}

// siteStoresHolder holds the stores of the site the run's plugin loader opened, none while describing.
type siteStoresHolder struct {
	stores demoStores
}

// seed stores the demo data through the stores of the site the run opened.
func (h *siteStoresHolder) seed(ctx context.Context, call gonsole.Call) error {
	return seedDemoData(ctx, h.stores, call.Env.Getenv, call.Stdout)
}
