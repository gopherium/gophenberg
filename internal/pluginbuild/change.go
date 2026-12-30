// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// noPlugins says that a site runs the official build.
const noPlugins = "this site has no plugin from a repository"

// InstalledPlugins returns the plugins the running build was linked with by id, none for the official build.
func (s Site) InstalledPlugins() ([]link.LinkedPlugin, error) {
	record, err := s.record()
	return record.Plugins, err
}

// record returns what the running build was linked from, an empty record for the official build.
func (s Site) record() (link.Record, error) {
	name := s.Job.RunningBuild
	if !version.IsLinkedBuildName(name) {
		return link.Record{}, nil
	}
	return link.ReadRecord(s.layout().Binary(name))
}

// Install returns the change that adds the newest version of the plugin id that fits the running version.
func (s Site) Install(ctx context.Context, id string) (Change, error) {
	record, err := s.record()
	if err != nil {
		return Change{}, err
	}
	if i := pluginIndex(record.Plugins, id); i >= 0 {
		return Change{Summary: []string{fmt.Sprintf("%s is installed already, and plugin:update %s takes a newer version "+
			"when there is one", nameOf(record.Plugins[i]), id)}}, nil
	}
	if err := s.checkID(id); err != nil {
		return Change{}, err
	}
	list, err := s.fetchFittingList(ctx, record)
	if err != nil {
		return Change{}, err
	}
	plugin, err := list.newestPlugin(id)
	if err != nil {
		return Change{}, err
	}
	return s.changeTo(ctx, list.inputs(append(record.Plugins, plugin)...), "installed the plugin "+nameOf(plugin))
}

// Remove returns the change that takes the plugin id out of the build and leaves what it stored.
func (s Site) Remove(ctx context.Context, id string) (Change, error) {
	record, err := s.record()
	if err != nil {
		return Change{}, err
	}
	i, err := s.installedIndex(record.Plugins, id)
	if err != nil {
		return Change{}, err
	}
	inputs := buildInputs{
		storeChecksum: record.StoreChecksum, plugins: slices.Delete(slices.Clone(record.Plugins), i, i+1),
	}
	return s.changeTo(ctx, inputs, "removed the plugin "+nameOf(record.Plugins[i])+
		", and its tables, settings and content stay in the database")
}

// Update returns the change that takes the newest version of the plugin id that fits, no build when none is newer.
func (s Site) Update(ctx context.Context, id string) (Change, error) {
	record, err := s.record()
	if err != nil {
		return Change{}, err
	}
	i, err := s.installedIndex(record.Plugins, id)
	if err != nil {
		return Change{}, err
	}
	list, err := s.fetchFittingList(ctx, record)
	if err != nil {
		return Change{}, err
	}
	oldPlugin := record.Plugins[i]
	newPlugin, err := list.newestPlugin(id)
	if err != nil {
		return Change{}, err
	}
	if !version.Before(oldPlugin.Version, newPlugin.Version) {
		return Change{Summary: []string{nameOf(oldPlugin) + " is up to date"}}, nil
	}
	plugins := slices.Clone(record.Plugins)
	plugins[i] = newPlugin
	return s.changeTo(ctx, list.inputs(plugins...), updateSummary(oldPlugin, newPlugin))
}

// UpdateAll returns the change that takes every newer version in one build, a plugin that has none to take staying.
func (s Site) UpdateAll(ctx context.Context) (Change, error) {
	record, err := s.record()
	if err != nil {
		return Change{}, err
	}
	if len(record.Plugins) == 0 {
		return Change{Summary: []string{noPlugins + ", so there is nothing to update"}}, nil
	}
	list, err := s.fetchFittingList(ctx, record)
	if err != nil {
		return Change{}, err
	}
	plugins, summary, warnings := list.newerPlugins(record.Plugins)
	if len(summary) == 0 {
		return Change{Summary: []string{noUpdateSummary(warnings)}, Warnings: warnings}, nil
	}
	change, err := s.changeTo(ctx, list.inputs(plugins...), summary...)
	change.Warnings = warnings
	return change, err
}

// newerPlugins returns plugins with each newer version in the list, what changes and why a plugin has none to take.
func (l fittingList) newerPlugins(plugins []link.LinkedPlugin) ([]link.LinkedPlugin, []string, []error) {
	plugins = slices.Clone(plugins)
	var summary []string
	var warnings []error
	for i, oldPlugin := range plugins {
		newPlugin, err := l.newestPlugin(oldPlugin.ID)
		if err != nil {
			warnings = append(warnings, fmt.Errorf("%w, so this site keeps %s", err, nameOf(oldPlugin)))
		}
		if err == nil && version.Before(oldPlugin.Version, newPlugin.Version) {
			plugins[i], summary = newPlugin, append(summary, updateSummary(oldPlugin, newPlugin))
		}
	}
	return plugins, summary, warnings
}

// changeTo returns the change to the build of inputs, which did what summary says.
func (s Site) changeTo(ctx context.Context, inputs buildInputs, summary ...string) (Change, error) {
	siteBuild, err := s.siteBuild(ctx, inputs)
	if err != nil {
		return Change{}, err
	}
	return Change{SiteBuild: siteBuild, Summary: summary}, nil
}

// noUpdateSummary says that no plugin has a newer version, warnings naming those that cannot have one.
func noUpdateSummary(warnings []error) string {
	if len(warnings) > 0 {
		return "no other plugin has an update"
	}
	return "every plugin is up to date"
}

// updateSummary says that an update took newPlugin in place of oldPlugin.
func updateSummary(oldPlugin, newPlugin link.LinkedPlugin) string {
	return fmt.Sprintf("updated the plugin %s from %s to %s", oldPlugin.ID, oldPlugin.Version, newPlugin.Version)
}

// checkID rejects the id of a built-in plugin and one that Gophenberg keeps for itself.
func (s Site) checkID(id string) error {
	switch {
	case slices.Contains(s.CompiledIDs, id):
		return fmt.Errorf("pluginbuild: %s is built into Gophenberg, so no command installs, updates or removes it", id)
	case slices.Contains(rules.ReservedIDs(), id):
		return fmt.Errorf("pluginbuild: no plugin can have the id %s, which Gophenberg keeps for itself", id)
	}
	return nil
}

// installedIndex returns the index of the plugin id in plugins, or why the site has no such plugin to change.
func (s Site) installedIndex(plugins []link.LinkedPlugin, id string) (int, error) {
	i := pluginIndex(plugins, id)
	if i >= 0 {
		return i, nil
	}
	installedText := noPlugins
	if len(plugins) > 0 {
		var ids []string
		for _, plugin := range plugins {
			ids = append(ids, plugin.ID)
		}
		installedText = "this site has " + strings.Join(ids, ", ")
	}
	return i, cmp.Or(s.checkID(id), errors.New("pluginbuild: "+id+" is not installed, "+installedText))
}

// pluginIndex returns the index of the plugin id in plugins, -1 when it is not there.
func pluginIndex(plugins []link.LinkedPlugin, id string) int {
	return slices.IndexFunc(plugins, func(plugin link.LinkedPlugin) bool { return plugin.ID == id })
}

// nameOf returns the id and the version of plugin as people read them.
func nameOf(plugin link.LinkedPlugin) string {
	return plugin.ID + " " + plugin.Version
}
