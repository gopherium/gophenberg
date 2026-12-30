// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/pluginbuild"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// pluginEntry is one plugin plugin:list shows, built in when it came with Gophenberg and not from a repository.
type pluginEntry struct {
	pluginkit.InstalledPlugin
	IsBuiltIn bool `json:"built_in"`
}

// pluginListRun returns the run of plugin:list, which reads the plugins of thisBinary and their records.
func pluginListRun(thisBinary binary) func(context.Context, gonsole.Call) error {
	return func(ctx context.Context, call gonsole.Call) error {
		settings, err := updater.SettingsFrom(call.Env)
		if err != nil {
			return err
		}
		entries, err := pluginEntriesOf(ctx, call, thisBinary, settings)
		if err != nil {
			return err
		}
		if call.JSON {
			return call.Encode(map[string][]pluginEntry{"plugins": entries})
		}
		status, err := updater.ReadStatus(settings)
		if err != nil {
			return err
		}
		_, err = io.WriteString(call.Stdout, pluginListText(entries, status.Update))
		return err
	}
}

// pluginEntriesOf returns an entry for each plugin of thisBinary in the state its record in the database holds.
func pluginEntriesOf(
	ctx context.Context, call gonsole.Call, thisBinary binary, settings updater.Settings,
) ([]pluginEntry, error) {
	index, indexErr := indexOf(thisBinary.index)
	site := pluginbuild.Site{Job: updater.Job{Settings: settings, RunningBuild: thisBinary.buildName}}
	linkedPlugins, linkedErr := site.InstalledPlugins()
	address, addressErr := call.DatabaseURL()
	if err := errors.Join(indexErr, linkedErr, addressErr); err != nil {
		return nil, err
	}
	handle, err := openPostgres(call.Env, address)
	if err != nil {
		return nil, err
	}
	defer func() { _ = handle.Close() }()
	records := postgres.NewPluginStore(handle.Pool)
	plugins, err := installedPlugins{manifests: index.manifests, records: records}.Installed(ctx)
	if err != nil {
		return nil, err
	}
	entries := make([]pluginEntry, 0, len(plugins))
	for _, plugin := range plugins {
		isLinked := slices.ContainsFunc(linkedPlugins, func(linked link.LinkedPlugin) bool {
			return linked.ID == plugin.ID
		})
		entries = append(entries, pluginEntry{InstalledPlugin: plugin, IsBuiltIn: !isLinked})
	}
	return entries, nil
}

// pluginListText returns what plugin:list prints for people: a line for each plugin and one for a switch not kept yet.
func pluginListText(entries []pluginEntry, lastUpdate updater.State) string {
	lines := make([]string, 0, len(entries)+1)
	for _, entry := range entries {
		lines = append(lines, entry.text())
	}
	if len(entries) == 0 {
		lines = append(lines, "this site has no plugins")
	}
	isPluginSwitch := version.IsLinkedBuildName(lastUpdate.From) || version.IsLinkedBuildName(lastUpdate.To)
	if isPluginSwitch && lastUpdate.Step != updater.StepCommitted {
		lines = append(lines, "last update: "+lastUpdateText(lastUpdate))
	}
	return strings.Join(lines, "\n") + "\n"
}

// text returns the line plugin:list prints of the plugin for people.
func (e pluginEntry) text() string {
	line := e.ID + " " + e.Version + " is " + string(e.State)
	if e.IsBuiltIn {
		line += ", built into Gophenberg"
	}
	if e.State == pluginkit.PluginPaused {
		line += ", it failed at the step " + string(e.PausedStep) + ": " + e.PausedReason
	}
	return line
}
