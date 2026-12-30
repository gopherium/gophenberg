// SPDX-License-Identifier: Apache-2.0

package pluginbuild_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/pluginbuild"
	"github.com/gopherium/gophenberg/internal/pluginbuild/pluginbuildtest"
)

var (
	// newerEvents is the version of events that comes after the one the test repository offers first.
	newerEvents = pluginbuildtest.Plugin{ID: "events", Version: "1.1.0"}
	// newerForms is the version of forms that comes after the one the test repository offers first.
	newerForms = pluginbuildtest.Plugin{ID: "forms", Version: "2.1.0"}
)

// wantSummary fails the test unless change says summary, one line for each plugin, and nothing else.
func wantSummary(t *testing.T, change pluginbuild.Change, summary ...string) {
	t.Helper()
	if !slices.Equal(change.Summary, summary) || len(change.Warnings) > 0 {
		t.Errorf("the change says %q with the warnings %v, want %q alone", change.Summary, change.Warnings, summary)
	}
}

func TestInstallAddsTheNewestVersionThatFits(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	f.repository.Offer(newerEvents)

	change, err := f.site().Install(t.Context(), "events")

	if err != nil {
		t.Fatalf("Install() error = %v, want a change", err)
	}
	wantSummary(t, change, "installed the plugin events 1.1.0")
	f.wantProgram(change, newerEvents)
	record, err := link.ReadRecord(f.layout.Binary(release))
	if err == nil {
		t.Errorf("the official build has the record %+v now, want it left alone", record)
	}
}

func TestInstallKeepsTheVersionsOfTheOtherPlugins(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events)
	f.repository.Offer(newerEvents)
	f.repository.ClosePlugin("events", "it deletes files")

	change, err := f.site().Install(t.Context(), "forms")

	if err != nil {
		t.Fatalf("Install() error = %v, want a change", err)
	}
	wantSummary(t, change, "installed the plugin forms 2.0.0")
	f.wantProgram(change, events, forms)
	if got, want := f.repository.DownloadedArchives(), []string{"forms-2.0.0.tar.gz"}; !slices.Equal(got, want) {
		t.Errorf("the site downloaded %q, want %q", got, want)
	}
}

func TestInstallOfAPluginTheSiteHasChangesNothing(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events)
	f.repository.Stop()

	change, err := f.site().Install(t.Context(), "events")

	if err != nil || change.SiteBuild != nil {
		t.Fatalf("Install() = %+v, %v, want no build and no error", change, err)
	}
	wantSummary(t, change,
		"events 1.0.0 is installed already, and plugin:update events takes a newer version when there is one")
}

func TestRemoveNeedsNoRepository(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events, forms)
	f.repository.Stop()
	for _, tc := range []struct {
		id, name   string
		pluginLeft pluginbuildtest.Plugin
	}{
		{id: "events", name: "events 1.0.0", pluginLeft: forms}, {id: "forms", name: "forms 2.0.0", pluginLeft: events},
	} {
		change, err := f.site().Remove(t.Context(), tc.id)

		if err != nil {
			t.Fatalf("Remove() of %s: error = %v, want a change", tc.id, err)
		}
		wantSummary(t, change,
			"removed the plugin "+tc.name+", and its tables, settings and content stay in the database")
		f.wantProgram(change, tc.pluginLeft)
	}
}

func TestRemoveOfTheLastPluginGoesBackToTheOfficialBuild(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events)
	f.repository.Stop()

	change, err := f.site().Remove(t.Context(), "events")

	if err != nil {
		t.Fatalf("Remove() error = %v, want a change", err)
	}
	if build := change.SiteBuild; build.Name != release || build.WriteProgram != nil || build.DiskBytes != 0 {
		t.Errorf("Remove() has the build %+v, want the official one, which the site holds", build)
	}
	f.placeOfficialProgram("#!/bin/sh\necho 'no database'\nexit 1\n")
	checkErr := change.SiteBuild.Check(t.Context(), f.layout.Binary(release))
	wantError(t, checkErr, "the new program fails its check, which the running one passes: no database")
}

func TestUpdateTakesTheNewestVersionOfOnePlugin(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events, forms)
	f.repository.Offer(newerEvents, newerForms)

	change, err := f.site().Update(t.Context(), "forms")

	if err != nil {
		t.Fatalf("Update() error = %v, want a change", err)
	}
	wantSummary(t, change, "updated the plugin forms from 2.0.0 to 2.1.0")
	f.wantProgram(change, events, newerForms)
}

func TestUpdateAllTakesEveryNewerVersionInOneBuild(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events, forms)
	f.repository.Offer(newerEvents, newerForms)

	change, err := f.site().UpdateAll(t.Context())

	if err != nil {
		t.Fatalf("UpdateAll() error = %v, want a change", err)
	}
	wantSummary(t, change, "updated the plugin events from 1.0.0 to 1.1.0", "updated the plugin forms from 2.0.0 to 2.1.0")
	f.wantProgram(change, newerEvents, newerForms)
}

func TestAnUpdateWithNothingNewerChangesNothing(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events)
	f.repository.Offer(pluginbuildtest.Plugin{ID: "events", Version: "0.9.0"})

	one, oneErr := f.site().Update(t.Context(), "events")
	all, allErr := f.site().UpdateAll(t.Context())

	if err := errors.Join(oneErr, allErr); err != nil || one.SiteBuild != nil || all.SiteBuild != nil {
		t.Fatalf("Update() = %+v and UpdateAll() = %+v, %v, want no build and no error", one, all, err)
	}
	wantSummary(t, one, "events 1.0.0 is up to date")
	wantSummary(t, all, "every plugin is up to date")
}

func TestUpdateAllOfASiteWithNoPluginAsksNoRepository(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	f.repository.Stop()

	change, err := f.site().UpdateAll(t.Context())

	if err != nil || change.SiteBuild != nil {
		t.Fatalf("UpdateAll() = %+v, %v, want no build and no error", change, err)
	}
	wantSummary(t, change, "this site has no plugin from a repository, so there is nothing to update")
}

func TestUpdateAllKeepsAPluginItCannotUpdateAndSaysWhy(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events, forms)
	f.repository.ClosePlugin("events", "it deletes files")

	changeWithNothingNewer, err := f.site().UpdateAll(t.Context())
	if err != nil || changeWithNothingNewer.SiteBuild != nil {
		t.Fatalf("UpdateAll() = %+v, %v, want no build and no error", changeWithNothingNewer, err)
	}
	f.repository.Offer(newerForms)
	change, err := f.site().UpdateAll(t.Context())
	if err != nil {
		t.Fatalf("UpdateAll() error = %v, want a change", err)
	}

	if want := []string{"no other plugin has an update"}; !slices.Equal(changeWithNothingNewer.Summary, want) {
		t.Errorf("with nothing newer the change says %q, want %q", changeWithNothingNewer.Summary, want)
	}
	if want := []string{"updated the plugin forms from 2.0.0 to 2.1.0"}; !slices.Equal(change.Summary, want) {
		t.Errorf("the change says %q, want %q", change.Summary, want)
	}
	for _, warnings := range [][]error{changeWithNothingNewer.Warnings, change.Warnings} {
		if len(warnings) != 1 || !errors.Is(warnings[0], catalog.ErrPluginClosed) {
			t.Fatalf("the warnings are %v, want one that says the plugin was closed", warnings)
		}
		wantError(t, warnings[0], "it deletes files, so this site keeps events 1.0.0")
	}
	f.wantProgram(change, events, newerForms)
}

// changeRejection is one change a site rejects: what is different, the change and the text of the error.
type changeRejection struct {
	installedPlugins []pluginbuildtest.Plugin
	setUp            func(f *siteFixture)
	change           func(ctx context.Context, site pluginbuild.Site) (pluginbuild.Change, error)
	text             string
}

// installOf returns the change that installs id.
func installOf(id string) func(context.Context, pluginbuild.Site) (pluginbuild.Change, error) {
	return func(ctx context.Context, site pluginbuild.Site) (pluginbuild.Change, error) {
		return site.Install(ctx, id)
	}
}

// removalOf returns the change that removes id.
func removalOf(id string) func(context.Context, pluginbuild.Site) (pluginbuild.Change, error) {
	return func(ctx context.Context, site pluginbuild.Site) (pluginbuild.Change, error) {
		return site.Remove(ctx, id)
	}
}

// updateOf returns the change that updates id.
func updateOf(id string) func(context.Context, pluginbuild.Site) (pluginbuild.Change, error) {
	return func(ctx context.Context, site pluginbuild.Site) (pluginbuild.Change, error) {
		return site.Update(ctx, id)
	}
}

// setValue returns a set-up that sets the setting called name to value.
func setValue(name, value string) func(*siteFixture) {
	return func(f *siteFixture) { f.env[name] = value }
}

// editList returns a set-up that publishes the list changed by edit.
func editList(edit func(list *catalog.List)) func(*siteFixture) {
	return func(f *siteFixture) {
		edit(&f.repository.List)
		f.repository.Publish()
	}
}

// renameEvents returns a set-up whose list offers under id, at pluginVersion, the build of events.
func renameEvents(id, pluginVersion string) func(*siteFixture) {
	return editList(func(list *catalog.List) {
		list.Plugins[0].ID, list.Plugins[0].Versions[0].Version = id, pluginVersion
	})
}

// changeRejections are the changes a site rejects before it writes anything, by name.
var changeRejections = map[string]changeRejection{
	"an install of a built-in plugin": {change: installOf("feed"), text: "feed is built into Gophenberg"},
	"a removal of a built-in plugin":  {change: removalOf("feed"), text: "feed is built into Gophenberg"},
	"an update of a built-in plugin":  {change: updateOf("feed"), text: "feed is built into Gophenberg"},
	"an install of a reserved id":     {change: installOf("plugin"), text: "no plugin can have the id plugin"},
	"an install of a plugin the list does not name": {
		change: installOf("poll"), text: "the list has no such plugin: poll",
	},
	"an install of a closed plugin": {
		setUp:  func(f *siteFixture) { f.repository.ClosePlugin("events", "it deletes files") },
		change: installOf("events"), text: "the plugin was closed: events: it deletes files",
	},
	"an update of a closed plugin": {
		installedPlugins: []pluginbuildtest.Plugin{events},
		setUp:            func(f *siteFixture) { f.repository.ClosePlugin("events", "it deletes files") },
		change:           updateOf("events"), text: "the plugin was closed: events: it deletes files",
	},
	"an install of a plugin that fits another store alone": {
		setUp: editList(func(list *catalog.List) {
			list.Plugins[0].Versions[0].Builds[0].StoreChecksum = strings.Repeat("a", 64)
		}),
		change: installOf("events"), text: "no version of the plugin fits this program",
	},
	"a listed id that is no id": {
		setUp: renameEvents("../events", "1.0.0"), change: installOf("../events"), text: `"../events"`,
	},
	"a listed version that is no version": {
		setUp: renameEvents("events", "1/0"), change: installOf("events"), text: `"1/0"`,
	},
	"a listed checksum that is no checksum": {
		setUp:  editList(func(list *catalog.List) { list.Plugins[0].Versions[0].Builds[0].Checksum = "../../events" }),
		change: installOf("events"), text: `"../../events"`,
	},
	"a removal of a plugin the site has not": {
		installedPlugins: []pluginbuildtest.Plugin{events, forms}, change: removalOf("event"),
		text: "event is not installed, this site has events, forms",
	},
	"an update of a plugin the site has not": {
		change: updateOf("events"), text: "events is not installed, this site has no plugin from a repository",
	},
	"a site that names no repository": {
		setUp: setValue("GOPHENBERG_PLUGIN_REPOSITORY_URL", ""), change: installOf("events"),
		text: "GOPHENBERG_PLUGIN_REPOSITORY_URL is empty, so set it to the address of a plugin repository",
	},
	"an update site that names no keys for plugins": {
		setUp: func(f *siteFixture) { f.publishKeyList() }, change: installOf("events"),
		text: "names no keys for plugins yet",
	},
	"an update site that is down": {
		setUp: func(f *siteFixture) { f.repository.Stop() }, change: installOf("events"), text: `v1/keys.json": EOF`,
	},
	"an update of one plugin with the repository down": {
		installedPlugins: []pluginbuildtest.Plugin{events},
		setUp:            func(f *siteFixture) { f.repository.Stop() },
		change:           updateOf("events"), text: `v1/keys.json": EOF`,
	},
	"an update of every plugin with the repository down": {
		installedPlugins: []pluginbuildtest.Plugin{events},
		setUp:            func(f *siteFixture) { f.repository.Stop() }, text: `v1/keys.json": EOF`,
		change: func(ctx context.Context, site pluginbuild.Site) (pluginbuild.Change, error) {
			return site.UpdateAll(ctx)
		},
	},
	"a list signed by another key": {
		setUp:  func(f *siteFixture) { f.publishKeyList(pluginbuildtest.NewRepository(f.t, release).ListedKeys()...) },
		change: installOf("events"), text: "no signature",
	},
	"a list larger than the setting allows": {
		setUp: func(f *siteFixture) {
			f.env["GOPHENBERG_PLUGIN_LIST_CAP_MB"] = "1"
			f.repository.List.Plugins[1].Name = strings.Repeat("a", 1<<20)
			f.repository.Publish()
		},
		change: installOf("events"), text: "this program reads at most 1048576 bytes",
	},
	"a list with no store for the version": {
		setUp:  editList(func(list *catalog.List) { list.Stores[0].Version = "0.20.0" }),
		change: installOf("events"), text: "the list has no store for this program: 0.21.0",
	},
	"a listed store with no checksum": {
		setUp:  editList(func(list *catalog.List) { list.Stores[0].Checksum = "../store" }),
		change: installOf("events"), text: `"../store"`,
	},
	"a list with another store for the version": {
		installedPlugins: []pluginbuildtest.Plugin{events},
		setUp:            editList(func(list *catalog.List) { list.Stores[0].Checksum = strings.Repeat("a", 64) }),
		change:           installOf("forms"), text: "so remove the plugins with plugin:remove and install them again",
	},
	"settings that cannot be read": {
		setUp: func(f *siteFixture) {
			f.store.lookupErrs = map[string]error{"plugin_list_serials": errors.New("no connection")}
		},
		change: installOf("events"), text: "no connection",
	},
	"settings that cannot be written": {
		setUp: func(f *siteFixture) {
			f.store.updateErrs = map[string]error{"plugin_list_serials": errors.New("no connection")}
		},
		change: installOf("events"), text: "no connection",
	},
}

func TestASiteRejectsAChange(t *testing.T) {
	t.Parallel()

	for name, tc := range changeRejections {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newSiteFixture(t, tc.installedPlugins...)
			if tc.setUp != nil {
				tc.setUp(f)
			}

			change, err := tc.change(t.Context(), f.site())

			wantError(t, err, tc.text)
			if change.SiteBuild != nil {
				t.Errorf("the rejected change has the build %+v, want none", change.SiteBuild)
			}
			if downloads := f.repository.DownloadedArchives(); len(downloads) > 0 {
				t.Errorf("the site downloaded %q, want nothing", downloads)
			}
		})
	}
}

func TestEveryChangeRejectsARecordItCannotRead(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events)
	if err := os.Truncate(f.layout.Binary(f.runningBuild)+".link-record.json", 0); err != nil {
		t.Fatal(err)
	}
	site := f.site()

	_, installedErr := site.InstalledPlugins()
	_, installErr := site.Install(t.Context(), "forms")
	_, removeErr := site.Remove(t.Context(), "events")
	_, updateErr := site.Update(t.Context(), "events")
	_, updateAllErr := site.UpdateAll(t.Context())

	for _, err := range []error{installedErr, installErr, removeErr, updateErr, updateAllErr} {
		wantError(t, err, "link-record.json is empty")
	}
}

func TestInstalledPluginsAreThoseOfTheRunningBuild(t *testing.T) {
	t.Parallel()

	officialSite, linkedSite := newSiteFixture(t), newSiteFixture(t, forms, events)

	officialPlugins, officialErr := officialSite.site().InstalledPlugins()
	linkedPlugins, linkedErr := linkedSite.site().InstalledPlugins()

	if officialErr != nil || len(officialPlugins) != 0 {
		t.Errorf("InstalledPlugins() of the official build = %v, %v, want none", officialPlugins, officialErr)
	}
	want := []link.LinkedPlugin{linkedSite.repository.LinkedPlugin(events), linkedSite.repository.LinkedPlugin(forms)}
	if linkedErr != nil || !slices.Equal(linkedPlugins, want) {
		t.Errorf("InstalledPlugins() = %v, %v, want %v", linkedPlugins, linkedErr, want)
	}
}

func TestASiteRejectsAListOlderThanTheLastOneItRead(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	f.store.values["plugin_list_serials"] = `{"https://example.com":70}`
	if _, err := f.site().Install(t.Context(), "events"); err != nil {
		t.Fatalf("Install() error = %v, want the first list taken", err)
	}
	f.repository.PublishAs(0)

	_, err := f.site().Install(t.Context(), "events")

	if !errors.Is(err, catalog.ErrOlderList) {
		t.Errorf("Install() error = %v, want %v", err, catalog.ErrOlderList)
	}
	wantError(t, err, "try again in ten minutes")
	want := `{"` + f.repository.Address + `":1,"https://example.com":70}`
	if got := f.store.values["plugin_list_serials"]; got != want {
		t.Errorf("the site keeps the serials %s, want %s", got, want)
	}
}

// concurrentStore is a site setting store in which another command keeps otherSerials right before this one does.
type concurrentStore struct {
	*memoryStore
	otherSerials string
}

// Update stores what change returns for the values of keys, the serials of the other command among them.
func (c concurrentStore) Update(
	ctx context.Context, keys []string, change func(map[string]string) (map[string]string, error),
) error {
	if slices.Contains(keys, "plugin_list_serials") {
		c.values["plugin_list_serials"] = c.otherSerials
	}
	return c.memoryStore.Update(ctx, keys, change)
}

func TestASiteRejectsAListOlderThanTheOneAnotherCommandReadMeanwhile(t *testing.T) {
	t.Parallel()

	for otherSerial, wantErr := range map[int64]error{1: nil, 2: catalog.ErrOlderList} {
		f := newSiteFixture(t)
		otherSerials := fmt.Sprintf(`{%q:%d}`, f.repository.Address, otherSerial)
		site := f.site()
		site.Job.Store = concurrentStore{memoryStore: f.store, otherSerials: otherSerials}

		_, err := site.Install(t.Context(), "events")

		if !errors.Is(err, wantErr) {
			t.Errorf("Install() of the list 1 beside the list %d: error = %v, want %v", otherSerial, err, wantErr)
		}
		if got := f.store.values["plugin_list_serials"]; got != otherSerials {
			t.Errorf("the site keeps the serials %s, want %s", got, otherSerials)
		}
	}
}

func TestASiteStartsAgainFromSerialsItCannotRead(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"null", "[7]"} {
		f := newSiteFixture(t)
		f.store.values["plugin_list_serials"] = value

		if _, err := f.site().Install(t.Context(), "events"); err != nil {
			t.Errorf("Install() with the serials %s: error = %v, want a change", value, err)
		}
	}
}
