// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/gouncer/avatar"

	"github.com/gopherium/gophenberg/internal/accountbridge"
	"github.com/gopherium/gophenberg/internal/contentbridge"
	"github.com/gopherium/gophenberg/internal/pluginsettings"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/sdk"
)

// errNamesSentOut reports the Gravatar default image that would send letters of each name to Gravatar.
var errNamesSentOut = errors.New("this default sends names to Gravatar, the initials mode draws them on the site")

// openSiteWithPlugins builds the stores the address picks, every compiled plugin, their roles and share, starting none.
func openSiteWithPlugins(cfg siteConfig, plugins registrations) (site, error) {
	siteStores, err := openSite(cfg)
	if err != nil {
		return site{}, err
	}
	outcome := pluginkit.RegisterEach(siteStores.checked(plugins), siteStores.depsFor)
	siteStores.registered, siteStores.failed = outcome.Registered, failuresOf(outcome.Failed)
	if err := siteStores.ready(); err != nil {
		siteStores.close()
		return site{}, errors.Join(siteStores.failed, err)
	}
	siteStores.accounts.Open()
	return siteStores, nil
}

// openSite builds the stores the address picks, the account reader and what each plugin is lent, registering none.
func openSite(cfg siteConfig) (site, error) {
	pluginShareSettings, err := shareSettingsFrom(cfg.getenv)
	if err != nil {
		return site{}, err
	}
	pluginMigrationTimeout, err := pluginMigrationTimeoutFrom(cfg.getenv)
	if err != nil {
		return site{}, err
	}
	avatarOptions, err := avatarsFrom(cfg.getenv)
	if err != nil {
		return site{}, err
	}
	siteStores, err := openStores(cfg)
	if err != nil {
		return site{}, err
	}
	siteStores.pluginShare = &pluginShare{isSQLite: onSQLite(cfg.databaseURL)}
	siteStores.shareSettings, siteStores.avatars = pluginShareSettings, avatarOptions
	siteStores.pluginMigrationTimeout, siteStores.pluginEngines = pluginMigrationTimeout, cfg.pluginEngines
	siteStores.roles = cmp.Or(cfg.roles, goncierge.New())
	siteStores.defaultRole = valueOr(settingsEnv(cfg.getenv), defaultRoleSetting, role.Member)
	siteStores.accounts = accountbridge.New(siteStores.users, accountbridge.Options{
		Avatar: avatarOf(avatarOptions), Timeout: pluginShareSettings.queryTimeout,
	})
	siteStores.deps = pluginDeps(cfg, siteStores, siteStores.accounts)
	siteStores.pluginSettings = pluginsettings.New(cfg.settings, environmentOf(cfg.getenv), cfg.logger)
	return siteStores, nil
}

// environmentOf returns getenv, or a reader of an empty environment when getenv is nil.
func environmentOf(getenv func(string) string) func(string) string {
	if getenv == nil {
		return func(string) string { return "" }
	}
	return getenv
}

// failuresOf returns one error naming each failure, nil for none.
func failuresOf(failures []pluginkit.Failure) error {
	errs := make([]error, 0, len(failures))
	for _, failure := range failures {
		errs = append(errs, failure.Err)
	}
	return errors.Join(errs...)
}

// avatarsFrom reads how the site draws avatars, each setting with its WordPress default.
func avatarsFrom(getenv func(string) string) (avatar.Options, error) {
	env := settingsEnv(getenv)
	mode, err := gonsole.Parse(env, "AVATARS", avatar.ModeInitials, avatar.ParseMode)
	if err != nil {
		return avatar.Options{}, err
	}
	fallback, err := gonsole.Parse(env, "AVATAR_DEFAULT", avatar.DefaultMystery, parseAvatarDefault)
	if err != nil {
		return avatar.Options{}, err
	}
	rating, err := gonsole.Parse(env, "AVATAR_RATING", avatar.RatingG, avatar.ParseRating)
	if err != nil {
		return avatar.Options{}, err
	}
	return avatar.Options{Mode: mode, Default: fallback, Rating: rating}, nil
}

// parseAvatarDefault returns the Gravatar default image value names, refusing the one that sends names out.
func parseAvatarDefault(value string) (avatar.Default, error) {
	fallback, err := avatar.ParseDefault(value)
	if err != nil {
		return "", err
	}
	if fallback == avatar.DefaultInitials {
		return "", fmt.Errorf("%w, got %q", errNamesSentOut, value)
	}
	return fallback, nil
}

// avatarOf returns the avatar builder the account reader draws with, under the site's avatar options.
func avatarOf(options avatar.Options) func(name, email string, size int) string {
	return func(name, email string, size int) string {
		return avatar.Address(name, email, size, options)
	}
}

// ready declares the core's and the registered plugins' roles, checks the default role, then opens the plugins' share.
func (s site) ready() error {
	if err := declareRoles(s.roles, role.Core(), s.registered); err != nil {
		return err
	}
	if err := checkDefaultRole(s.roles, s.defaultRole, nil); err != nil {
		return err
	}
	return s.openShare(len(s.registered))
}

// openShare opens the plugins' share of the site's database for count plugins, nothing while describing.
func (s site) openShare(count int) error {
	switch {
	case s.pgHandle != nil:
		return s.pluginShare.open(s.pgHandle.DB, int(s.pgHandle.Pool.Config().MaxConns), count, s.shareSettings)
	case s.sqliteDB != nil:
		return s.pluginShare.open(s.sqliteDB, s.sqliteDB.Stats().MaxOpenConnections, count, s.shareSettings)
	}
	return nil
}

// depsFor returns what the site lends the plugin id: what every plugin shares and a reader of its own settings.
func (s site) depsFor(id string) sdk.Deps {
	deps := s.deps
	deps.Settings = s.pluginSettings.For(id)
	return deps
}

// checked returns a copy of plugins in which the Register of each plugin whose settings were rejected answers why.
func (s site) checked(plugins registrations) registrations {
	held := slices.Clone(plugins)
	for i, plugin := range held {
		if rejected := s.pluginSettings.Rejection(plugin.ID); rejected != nil {
			held[i].Register = func(sdk.Deps) (sdk.Plugin, error) { return nil, rejected }
		}
	}
	return held
}

// close releases the PostgreSQL handle and with it the plugins' share, nothing on SQLite or while describing.
func (s site) close() {
	s.release()
}

// pluginDeps returns what the site lends every plugin alike, no address on SQLite.
func pluginDeps(cfg siteConfig, siteStores site, accounts sdk.AccountReader) sdk.Deps {
	databaseURL := cfg.databaseURL
	if onSQLite(databaseURL) {
		databaseURL = ""
	}
	return sdk.Deps{
		DatabaseURL: databaseURL,
		DB:          siteStores.pluginShare,
		Content:     contentbridge.New(siteStores.content, siteStores.registry, siteStores.library, siteStores.settings),
		Accounts:    accounts,
	}
}
