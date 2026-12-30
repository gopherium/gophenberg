// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/version"
)

// serialsKey is the site setting that holds the serial of the last list read from each plugin repository.
const serialsKey = "plugin_list_serials"

var (
	// idPattern matches the id of a plugin.
	idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	// checksumPattern matches a SHA-256 in hex.
	checksumPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// fittingList is a signed list, and the checksum of the store the plugins of the site must fit.
type fittingList struct {
	list          *catalog.List
	storeChecksum string
}

// fetchFittingList returns the newest list, once it names the store the running build was linked from, if any.
func (s Site) fetchFittingList(ctx context.Context, record link.Record) (fittingList, error) {
	list, err := s.fetchList(ctx)
	if err != nil {
		return fittingList{}, err
	}
	store, err := list.Store(s.version(), platform())
	switch {
	case err != nil:
		return fittingList{}, fmt.Errorf("pluginbuild: %w", err)
	case !checksumPattern.MatchString(store.Checksum):
		return fittingList{}, fmt.Errorf("pluginbuild: the list names a store by %q, which is no checksum", store.Checksum)
	case len(record.Plugins) > 0 && store.Checksum != record.StoreChecksum:
		return fittingList{}, fmt.Errorf("pluginbuild: the plugin repository has another store of Gophenberg %s now than "+
			"the one this site was linked from, so remove the plugins with plugin:remove and install them again", s.version())
	}
	return fittingList{list: list, storeChecksum: store.Checksum}, nil
}

// fetchList returns the newest list of the plugin repository, rejecting one older than before and keeping its serial.
func (s Site) fetchList(ctx context.Context) (*catalog.List, error) {
	if s.Settings.Repository == nil {
		return nil, fmt.Errorf("pluginbuild: %s is empty, so set it to the address of a plugin repository",
			s.Settings.names.Key("PLUGIN_REPOSITORY_URL"))
	}
	keyList, err := update.FetchKeyList(ctx, s.Job.Check, s.Job.Store)
	if err != nil {
		return nil, err
	}
	keys, err := keyList.PluginKeys()
	if err != nil {
		return nil, err
	}
	list, err := s.fetchNewerList(ctx, keys)
	if errors.Is(err, catalog.ErrOlderList) {
		return nil, fmt.Errorf("%w, as a web cache can answer for a while, so try again in ten minutes", err)
	}
	return list, err
}

// fetchNewerList returns the newest list signed under keys, rejecting one older than the last one the site read.
func (s Site) fetchNewerList(ctx context.Context, keys update.PluginKeys) (*catalog.List, error) {
	address := s.Settings.Repository.String()
	value, _, err := s.Job.Store.Lookup(ctx, serialsKey)
	if err != nil {
		return nil, fmt.Errorf("pluginbuild: read the serial of the last list: %w", err)
	}
	client := s.Job.Check.Client
	defer client.CloseIdleConnections()
	list, err := catalog.Repository{
		Address: s.Settings.Repository, Client: client, ListKeys: keys.List, TimestampKeys: keys.Timestamp,
		MaxListSize: s.Settings.MaxListSize,
	}.FetchList(ctx, serialsFrom(value)[address], s.Job.Check.Now())
	if err != nil {
		return nil, err
	}
	return list, s.keepSerial(ctx, address, list.Serial)
}

// keepSerial keeps serial as that of the last list read from the repository at address, rejecting an older one.
func (s Site) keepSerial(ctx context.Context, address string, serial int64) error {
	err := s.Job.Store.Update(ctx, []string{serialsKey}, func(values map[string]string) (map[string]string, error) {
		serials := serialsFrom(values[serialsKey])
		if lastSerial := serials[address]; serial < lastSerial {
			return nil, fmt.Errorf("%s: %w: the list %d after the list %d", address, catalog.ErrOlderList, serial, lastSerial)
		}
		serials[address] = serial
		body, _ := json.Marshal(serials)
		return map[string]string{serialsKey: string(body)}, nil
	})
	if err != nil {
		return fmt.Errorf("pluginbuild: keep the serial of the list: %w", err)
	}
	return nil
}

// serialsFrom returns the serials by repository address value holds, none for a value it cannot read.
func serialsFrom(value string) map[string]int64 {
	var serials map[string]int64
	_ = json.Unmarshal([]byte(value), &serials)
	if serials == nil {
		return map[string]int64{}
	}
	return serials
}

// newestPlugin returns the newest version of the plugin id that fits the store, once its names are safe in a path.
func (l fittingList) newestPlugin(id string) (link.LinkedPlugin, error) {
	newestVersion, build, err := l.list.NewestBuild(id, l.storeChecksum)
	if err != nil {
		return link.LinkedPlugin{}, fmt.Errorf("pluginbuild: %w", err)
	}
	switch {
	case !idPattern.MatchString(id):
		return link.LinkedPlugin{}, fmt.Errorf("pluginbuild: the list names a plugin %q, which is no id", id)
	case !version.Valid(newestVersion):
		return link.LinkedPlugin{}, fmt.Errorf("pluginbuild: the list names %s %q, which is no version", id, newestVersion)
	case !checksumPattern.MatchString(build.Checksum):
		return link.LinkedPlugin{}, fmt.Errorf("pluginbuild: the list names %s %s by %q, which is no checksum", id,
			newestVersion, build.Checksum)
	}
	return link.LinkedPlugin{ID: id, Version: newestVersion, Checksum: build.Checksum}, nil
}

// inputs returns what the build of plugins is linked from, with the list its files are downloaded by.
func (l fittingList) inputs(plugins ...link.LinkedPlugin) buildInputs {
	return buildInputs{storeChecksum: l.storeChecksum, plugins: plugins, list: l.list}
}

// buildsOf returns every build list has of the plugin id.
func buildsOf(list *catalog.List, id string) []catalog.Build {
	var builds []catalog.Build
	for _, plugin := range list.Plugins {
		if plugin.ID != id {
			continue
		}
		for _, pluginVersion := range plugin.Versions {
			builds = append(builds, pluginVersion.Builds...)
		}
	}
	return builds
}

// pluginArchive returns where to download the very build of plugin, one that is closed or older than the newest too.
func pluginArchive(list *catalog.List, plugin link.LinkedPlugin) (catalog.Archive, error) {
	builds := buildsOf(list, plugin.ID)
	i := slices.IndexFunc(builds, func(build catalog.Build) bool { return build.Checksum == plugin.Checksum })
	if i < 0 {
		return catalog.Archive{}, fmt.Errorf("pluginbuild: the list has no build of the plugin %s that this site was "+
			"linked with", nameOf(plugin))
	}
	return builds[i].Archive, nil
}

// storeArchive returns where to download the store of release whose list of files has checksum.
func storeArchive(list *catalog.List, release, checksum string) (catalog.Archive, error) {
	store, err := list.Store(release, platform())
	if err != nil {
		return catalog.Archive{}, fmt.Errorf("pluginbuild: %w", err)
	}
	if store.Checksum != checksum {
		return catalog.Archive{}, fmt.Errorf("pluginbuild: the list has another store of Gophenberg %s than the one this "+
			"site was linked from", release)
	}
	return store.Archive, nil
}
