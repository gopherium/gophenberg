// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/gonsole"
)

// pluginLoaderOf returns the loader of the binary's plugins, declaring roles and keeping the stores in siteHolder.
func pluginLoaderOf(
	thisBinary binary, roles *goncierge.Registry, siteHolder *siteStoresHolder,
) func(context.Context, gonsole.Call) (gonsole.Loaded, error) {
	return func(ctx context.Context, call gonsole.Call) (gonsole.Loaded, error) {
		shutdownStopGrace, err := call.Env.Duration("SHUTDOWN_STOP_GRACE", timeoutDefaults.StopGrace)
		if err != nil {
			return gonsole.Loaded{}, err
		}
		fieldDepth, err := fieldDepthFrom(call.Env.Getenv)
		if err != nil {
			return gonsole.Loaded{}, err
		}
		index, err := indexOf(thisBinary.index)
		if err != nil {
			return gonsole.Loaded{}, err
		}
		databaseURL, handle, err := databaseOf(ctx, call)
		if err != nil {
			return gonsole.Loaded{}, err
		}
		siteCfg := siteConfig{
			databaseURL: databaseURL, handle: handle, describe: call.Describe, fieldDepth: fieldDepth,
			mediaDir: mediaDirFrom(call.Env), getenv: call.Env.Getenv, roles: roles,
			settings: index.settings, pluginEngines: index.engines,
			logger: slog.New(slog.NewTextHandler(call.Stderr, nil)),
		}
		siteStores, err := openSiteWithPlugins(siteCfg, thisBinary.plugins)
		if err != nil {
			return gonsole.Loaded{}, err
		}
		host, err := hostOf(siteStores.registered, siteStores.pluginMigrationOptions(siteCfg.logger))
		if err != nil {
			siteStores.close()
			return gonsole.Loaded{}, err
		}
		siteHolder.stores = demoStoresOf(siteStores)
		return gonsole.Hosted(
			offerings(siteStores.registered), host, siteStores.failed, shutdownStopGrace, siteStores.close,
		), nil
	}
}

// databaseOf returns the database address the call's settings name and the run's handle on SQLite outside describing.
func databaseOf(ctx context.Context, call gonsole.Call) (string, *sql.DB, error) {
	address, err := addressOf(call)
	if err != nil {
		return "", nil, err
	}
	if call.Describe || !onSQLite(address) {
		return address, nil, nil
	}
	handle, err := call.DB(ctx)
	return address, handle, err
}

// addressOf returns the database address the call's settings name, which a describing call may leave out.
func addressOf(call gonsole.Call) (string, error) {
	if call.Describe {
		return call.Env.Value("DATABASE_URL"), nil
	}
	return call.Env.Required("DATABASE_URL")
}
