// SPDX-License-Identifier: Apache-2.0

package pluginbuild_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/pluginbuild"
	"github.com/gopherium/gophenberg/internal/pluginbuild/pluginbuildtest"
	"github.com/gopherium/gophenberg/internal/version"
)

// archiveBytes returns how many bytes the archives of the store and of plugins hold packed and unpacked.
func (f *siteFixture) archiveBytes(withStore bool, plugins ...pluginbuildtest.Plugin) int64 {
	var archives []catalog.Archive
	if withStore {
		archives = append(archives, f.repository.List.Stores[0].Archive)
	}
	for _, plugin := range plugins {
		archives = append(archives, f.repository.ListEntry(plugin.ID).Versions[0].Builds[0].Archive)
	}
	var size int64
	for _, archive := range archives {
		size += archive.Size + archive.UnpackedSize
	}
	return size
}

// programSize returns how many bytes the program that runs has.
func (f *siteFixture) programSize() int64 {
	f.t.Helper()
	info, err := os.Stat(f.layout.Binary(f.runningBuild))
	if err != nil {
		f.t.Fatal(err)
	}
	return info.Size()
}

// installChange returns the change that installs id, failing the test when the site rejects it.
func (f *siteFixture) installChange(id string) pluginbuild.Change {
	f.t.Helper()
	change, err := f.site().Install(f.t.Context(), id)
	if err != nil {
		f.t.Fatalf("Install() error = %v, want a change", err)
	}
	return change
}

// linkInputFiles returns the names of what the install root has in its store and its plugins folder.
func (f *siteFixture) linkInputFiles() []string {
	f.t.Helper()
	var names []string
	for _, folder := range []string{"store", "plugins"} {
		entries, err := os.ReadDir(filepath.Join(f.layout.Root, folder))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			f.t.Fatal(err)
		}
		for _, entry := range entries {
			names = append(names, folder+"/"+entry.Name())
		}
	}
	return names
}

func TestABuildAsksForTheDiskSpaceOfWhatTheSiteLacks(t *testing.T) {
	t.Parallel()

	officialSite, linkedSite := newSiteFixture(t), newSiteFixture(t, events)

	first, second := officialSite.installChange("events"), linkedSite.installChange("forms")

	if want := officialSite.archiveBytes(true, events) + officialSite.programSize(); first.SiteBuild.DiskBytes != want {
		t.Errorf("the first link asks for %d bytes, want %d", first.SiteBuild.DiskBytes, want)
	}
	if want := linkedSite.archiveBytes(false, forms) + linkedSite.programSize(); second.SiteBuild.DiskBytes != want {
		t.Errorf("the next link asks for %d bytes, want %d", second.SiteBuild.DiskBytes, want)
	}
}

func TestABuildTheSiteHoldsNeedsNoDiskSpaceAndNoMemory(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	f.repository.LinkBuild(f.layout, events)
	f.env["GOPHENBERG_PLUGIN_LINK_MEMORY_MB"] = "1073741824"

	if got := f.installChange("events").SiteBuild.DiskBytes; got != 0 {
		t.Errorf("the build asks for %d bytes, want none", got)
	}
}

func TestABuildThatCannotRunAsksForTheDiskSpaceOfANewProgram(t *testing.T) {
	t.Parallel()

	for name, damage := range programDamages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newSiteFixture(t)
			if err := damage(f.layout.Binary(f.repository.LinkBuild(f.layout, events))); err != nil {
				t.Fatal(err)
			}

			if got, want := f.installChange("events").SiteBuild.DiskBytes, f.programSize(); got != want {
				t.Errorf("the build asks for %d bytes, want %d", got, want)
			}
		})
	}
}

func TestABuildAsksForTheDiskSpaceOfWhatIsDamaged(t *testing.T) {
	t.Parallel()

	siteWithChangedStore, siteWithChangedPlugin := newSiteFixture(t, events, forms), newSiteFixture(t, events, forms)
	err := errors.Join(
		inputDamages["a changed store"](siteWithChangedStore), inputDamages["a changed plugin"](siteWithChangedPlugin),
	)
	if err != nil {
		t.Fatal(err)
	}

	storeChange, storeErr := siteWithChangedStore.site().Remove(t.Context(), "events")
	pluginChange, pluginErr := siteWithChangedPlugin.site().Remove(t.Context(), "events")

	if err := errors.Join(storeErr, pluginErr); err != nil {
		t.Fatalf("Remove() error = %v, want a change", err)
	}
	wantBytes := siteWithChangedStore.archiveBytes(true) + siteWithChangedStore.programSize()
	if got := storeChange.SiteBuild.DiskBytes; got != wantBytes {
		t.Errorf("with a changed store the link asks for %d bytes, want %d", got, wantBytes)
	}
	wantBytes = siteWithChangedPlugin.archiveBytes(false, forms) + siteWithChangedPlugin.programSize()
	if got := pluginChange.SiteBuild.DiskBytes; got != wantBytes {
		t.Errorf("with a changed plugin the link asks for %d bytes, want %d", got, wantBytes)
	}
}

func TestABuildNeedsTheRunningProgram(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	if err := os.Remove(f.layout.Binary(release)); err != nil {
		t.Fatal(err)
	}

	_, err := f.site().Install(t.Context(), "events")

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Install() error = %v, want the missing program", err)
	}
}

func TestALinkKeepsWhatItReadForTheNextOne(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	change := f.installChange("events")
	f.wantProgram(change, events)
	program, err := f.writeProgram(change)
	if err != nil {
		t.Fatalf("the second WriteProgram() error = %v, want a program", err)
	}

	want := []string{"store-0.21.0.tar.gz", "events-1.0.0.tar.gz"}
	if got := f.repository.DownloadedArchives(); !slices.Equal(got, want) {
		t.Errorf("the site downloaded %q, want each archive once", got)
	}
	linkedPlugin := f.repository.LinkedPlugin(events)
	want = []string{
		"store/0.21.0-" + f.repository.StoreChecksum()[:12], "plugins/events-1.0.0-" + linkedPlugin.Checksum[:12],
	}
	if got := f.linkInputFiles(); !slices.Equal(got, want) {
		t.Errorf("the install root keeps %q, want %q", got, want)
	}
	record, err := link.ReadRecord(program)
	if err != nil || !slices.Equal(record.Plugins, []link.LinkedPlugin{linkedPlugin}) {
		t.Fatalf("the record of the program names %v, %v, want %v", record.Plugins, err, linkedPlugin)
	}
	wantVariables := []link.Variable{
		{Name: version.StampVariable, Value: "linked"}, {Name: version.CommitVariable, Value: record.Commit},
		{Name: version.BuildNameVariable, Value: change.SiteBuild.Name},
	}
	if !slices.Equal(record.Variables, wantVariables) {
		t.Errorf("the program has the variables %v, want %v", record.Variables, wantVariables)
	}
}

func TestALinkSaysWhatItDownloadsAndLinks(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events)

	f.wantProgram(f.installChange("forms"), events, forms)

	want := "downloading the plugin forms 2.0.0, 1 MB at most\n" +
		"linking Gophenberg 0.21.0 with events 1.0.0, forms 2.0.0\n"
	if got := f.stderr.String(); got != want {
		t.Errorf("the link says %q, want %q", got, want)
	}
}

// programDamages are what can be wrong with the program of a build a site holds, by name.
var programDamages = map[string]func(program string) error{
	"no program":           os.Remove,
	"an empty program":     func(program string) error { return os.Truncate(program, 0) },
	"a program that fails": func(program string) error { return pluginbuildtest.WriteScript(program, failingScript) },
}

// inputDamages are what can be wrong with the files a site keeps for its links, by name.
var inputDamages = map[string]func(f *siteFixture) error{
	"no store": func(f *siteFixture) error { return os.RemoveAll(filepath.Join(f.layout.Root, "store")) },
	"no plugin": func(f *siteFixture) error {
		return os.RemoveAll(f.layout.Plugin(f.repository.LinkedPlugin(forms)))
	},
	"a changed store": func(f *siteFixture) error {
		return os.Truncate(filepath.Join(f.layout.Store(release, f.repository.StoreChecksum()), "tools", "link"), 0)
	},
	"a changed plugin": func(f *siteFixture) error {
		return os.Truncate(filepath.Join(f.layout.Plugin(f.repository.LinkedPlugin(forms)), "plugin.json"), 0)
	},
	"the files of another plugin": func(f *siteFixture) error {
		folder := f.layout.Plugin(f.repository.LinkedPlugin(forms))
		return errors.Join(os.RemoveAll(folder), os.Rename(f.layout.Plugin(f.repository.LinkedPlugin(events)), folder))
	},
}

func TestARemovalDownloadsWhatTheSiteLacks(t *testing.T) {
	t.Parallel()

	for name, damage := range inputDamages {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newSiteFixture(t, events, forms)
			f.repository.Offer(newerForms)
			f.repository.ClosePlugin("forms", "it deletes files")
			if err := damage(f); err != nil {
				t.Fatal(err)
			}

			change, err := f.site().Remove(t.Context(), "events")

			if err != nil {
				t.Fatalf("Remove() error = %v, want a change", err)
			}
			f.wantProgram(change, forms)
			if got := f.repository.DownloadedArchives(); len(got) != 1 {
				t.Errorf("the site downloaded %q, want one archive", got)
			}
		})
	}
}

func TestARemovalStopsWhenNobodyHasWhatTheSiteLacks(t *testing.T) {
	t.Parallel()

	siteWithoutRepository, siteWithShortList := newSiteFixture(t, events, forms), newSiteFixture(t, events, forms)
	err := errors.Join(
		inputDamages["a changed plugin"](siteWithoutRepository), inputDamages["no plugin"](siteWithShortList),
	)
	if err != nil {
		t.Fatal(err)
	}
	siteWithoutRepository.repository.Stop()
	repository := siteWithShortList.repository
	repository.List.Plugins = repository.List.Plugins[:1]
	repository.Publish()

	_, noRepositoryErr := siteWithoutRepository.site().Remove(t.Context(), "events")
	_, shortListErr := siteWithShortList.site().Remove(t.Context(), "events")

	wantError(t, noRepositoryErr, "this site has no usable copy of the plugin forms 2.0.0")
	wantError(t, noRepositoryErr, `v1/keys.json": EOF`)
	wantError(t, shortListErr, "the list has no build of the plugin forms 2.0.0 that this site was linked with")
}

func TestALinkStopsAtAFileDamagedMeanwhileWhenTheRepositoryIsDown(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t, events, forms)
	f.repository.Stop()
	change, err := f.site().Remove(t.Context(), "events")
	if err != nil {
		t.Fatalf("Remove() error = %v, want a change", err)
	}
	if err := inputDamages["a changed store"](f); err != nil {
		t.Fatal(err)
	}

	_, err = f.writeProgram(change)

	wantError(t, err, "this site has no usable copy of the store of Gophenberg 0.21.0")
}

func TestARemovalRejectsAListWithoutTheStoreItNeeds(t *testing.T) {
	t.Parallel()

	for text, edit := range map[string]func(store *catalog.Store){
		"the list has another store of Gophenberg 0.21.0 than the one this site was linked from": func(store *catalog.Store) {
			store.Checksum = strings.Repeat("a", 64)
		},
		"the list has no store for this program: 0.21.0": func(store *catalog.Store) { store.Version = "0.20.0" },
	} {
		f := newSiteFixture(t, events, forms)
		if err := inputDamages["no store"](f); err != nil {
			t.Fatal(err)
		}
		edit(&f.repository.List.Stores[0])
		f.repository.Publish()

		_, err := f.site().Remove(t.Context(), "events")

		wantError(t, err, text)
	}
}

// linkFailure is one link that fails: what the repository offers as shop, what else is wrong and the text.
type linkFailure struct {
	shop  pluginbuildtest.Plugin
	setUp func(f *siteFixture, shop pluginbuildtest.Plugin)
	text  string
}

// shopWithRequires returns a plugin shop that says it needs each plugin or program of requires.
func shopWithRequires(requires ...string) pluginbuildtest.Plugin {
	shop := pluginbuildtest.Plugin{ID: "shop", Version: "1.0.0", Requires: map[string]string{}}
	for _, id := range requires {
		shop.Requires[id] = ">=1.0.0"
	}
	return shop
}

// linkFailures are the links that fail, by name.
var linkFailures = map[string]linkFailure{
	"a plugin that needs another one": {
		shop: shopWithRequires("gophenberg", "events", "account"), text: "shop needs the plugin account",
	},
	"a plugin for SQLite alone": {
		shop: pluginbuildtest.Plugin{ID: "shop", Version: "1.0.0", Engines: []string{"sqlite"}},
		text: "shop does not run on PostgreSQL",
	},
	"two plugins with one package": {
		shop: pluginbuildtest.Plugin{
			ID: "shop", Version: "1.0.0", Backend: "example.com/plugins/events", CheckScript: "exit 0",
		},
		text: "events and shop bring different copies of example.com/plugins/events",
	},
	"an archive changed after its list": {
		shop: shopWithRequires(),
		setUp: func(f *siteFixture, shop pluginbuildtest.Plugin) {
			f.repository.PutArchive(shop, []byte("another archive"))
		},
		text: "its checksum is ",
	},
	"an archive larger than its list says": {
		shop: shopWithRequires(),
		setUp: func(f *siteFixture, _ pluginbuildtest.Plugin) {
			f.repository.ListEntry("shop").Versions[0].Builds[0].Archive.Size--
			f.repository.Publish()
		},
		text: "rejected the archive, larger than",
	},
	"an archive with more in it than its list says": {
		shop: shopWithRequires(),
		setUp: func(f *siteFixture, _ pluginbuildtest.Plugin) {
			f.repository.ListEntry("shop").Versions[0].Builds[0].Archive.UnpackedSize--
			f.repository.Publish()
		},
		text: "more than the",
	},
	"an archive of another plugin": {
		shop: shopWithRequires(),
		setUp: func(f *siteFixture, _ pluginbuildtest.Plugin) {
			formsArchive := f.repository.ListEntry("forms").Versions[0].Builds[0].Archive
			f.repository.ListEntry("shop").Versions[0].Builds[0].Archive = formsArchive
			f.repository.Publish()
		},
		text: "holds forms 2.0.0",
	},
	"a plugins folder that is a file": {
		shop: shopWithRequires(),
		setUp: func(f *siteFixture, _ pluginbuildtest.Plugin) {
			folder := filepath.Join(f.layout.Root, "plugins")
			if err := errors.Join(os.RemoveAll(folder), os.WriteFile(folder, nil, 0o644)); err != nil {
				f.t.Fatal(err)
			}
		},
		text: "not a directory",
	},
}

func TestALinkFailsAndLeavesNoArchive(t *testing.T) {
	t.Parallel()

	for name, tc := range linkFailures {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newSiteFixture(t, events)
			f.repository.Offer(tc.shop)
			if tc.setUp != nil {
				tc.setUp(f, tc.shop)
			}

			program, err := f.writeProgram(f.installChange("shop"))

			wantError(t, err, tc.text)
			if _, err := os.Stat(program); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the failed link left a program (%v), want none", err)
			}
			hiddenFiles, err := filepath.Glob(filepath.Join(f.layout.Root, "*", ".*"))
			if err != nil || len(hiddenFiles) > 0 {
				t.Errorf("the failed link left %q (%v), want no half download", hiddenFiles, err)
			}
		})
	}
}

func TestALinkFailsWhenTheStoreIsNotTheListedOne(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	otherChecksum := strings.Repeat("a", 64)
	f.repository.List.Stores[0].Checksum = otherChecksum
	f.repository.List.Plugins[0].Versions[0].Builds[0].StoreChecksum = otherChecksum
	f.repository.Publish()

	_, err := f.writeProgram(f.installChange("events"))

	wantError(t, err, "holds the store "+f.repository.StoreChecksum()[:12])
}

func TestALinkFailsInAFolderItCannotWriteTo(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)

	err := f.installChange("events").SiteBuild.WriteProgram(t.Context(), filepath.Join(t.TempDir(), "missing"))

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("WriteProgram() error = %v, want the missing folder", err)
	}
}

func TestAStoppedLinkEndsWithWhyItStopped(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	change := f.installChange("events")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := change.SiteBuild.WriteProgram(ctx, t.TempDir())

	if !errors.Is(err, context.Canceled) {
		t.Errorf("WriteProgram() error = %v, want %v", err, context.Canceled)
	}
}

func TestTheCheckTakesAProgramThatPassesItsOwnCheck(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	change := f.installChange("events")
	program, err := f.writeProgram(change)
	if err != nil {
		t.Fatal(err)
	}

	if err := change.SiteBuild.Check(t.Context(), program); err != nil {
		t.Errorf("Check() error = %v, want the program taken", err)
	}
}

func TestTheCheckRejectsAProgramThatFailsWhatTheRunningOnePasses(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	f.repository.Offer(pluginbuildtest.Plugin{
		ID: "shop", Version: "1.0.0", CheckScript: "echo 'shop needs SHOP_SECRET' >&2; exit 1",
	})
	change := f.installChange("shop")
	program, err := f.writeProgram(change)
	if err != nil {
		t.Fatal(err)
	}

	err = change.SiteBuild.Check(t.Context(), program)

	wantError(t, err, "the new program fails its check, which the running one passes: shop needs SHOP_SECRET")
	if _, isExit := errors.AsType[*exec.ExitError](err); !isExit {
		t.Errorf("Check() error = %v, want it to carry how the program ended", err)
	}
}

func TestTheCheckSaysNothingOfThePluginsWhenTheRunningProgramFailsToo(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	change := f.installChange("events")
	f.placeOfficialProgram("#!/bin/sh\necho 'no database'\nexit 1\n")
	program := filepath.Join(t.TempDir(), "gophenberg")
	writeScript(t, program, "#!/bin/sh\necho 'no database either'\nexit 1\n")

	err := change.SiteBuild.Check(t.Context(), program)

	if err != nil {
		t.Errorf("Check() error = %v, want the program taken", err)
	}
	want := "the new program fails its check, and so does the running one, so the plugins may be fine: " +
		"no database either\n"
	if got := f.stderr.String(); got != want {
		t.Errorf("the check says %q, want %q", got, want)
	}
}

const (
	// failingScript is a program that fails its check.
	failingScript = "#!/bin/sh\nexit 1\n"
	// endlessScript is a program that runs longer than a check may take.
	endlessScript = "#!/bin/sh\nexec sleep 30\n"
)

func TestTheCheckRejectsAProgramWhenACheckDoesNotEndInTime(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ newScript, runningScript string }{
		"the new program beside one that passes": {newScript: endlessScript, runningScript: "#!/bin/sh\n"},
		"the new program beside one that fails":  {newScript: endlessScript, runningScript: failingScript},
		"the running program":                    {newScript: failingScript, runningScript: endlessScript},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newSiteFixture(t)
			f.env["GOPHENBERG_UPDATE_VERIFY_TIMEOUT"] = "3s"
			change := f.installChange("events")
			f.placeOfficialProgram(tc.runningScript)
			program := filepath.Join(t.TempDir(), "gophenberg")
			writeScript(t, program, tc.newScript)

			err := change.SiteBuild.Check(t.Context(), program)

			wantError(t, err, "did not finish")
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("Check() error = %v, want %v", err, context.DeadlineExceeded)
			}
		})
	}
}

// cancelOnceThere calls cancel once there is a file at path, and gives up when ctx ends.
func cancelOnceThere(ctx context.Context, cancel context.CancelFunc, path string) {
	for ctx.Err() == nil {
		if _, err := os.Stat(path); err == nil {
			cancel()
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestACheckStoppedAtTheRunningProgramEndsWithWhyItStopped(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	change := f.installChange("events")
	startFile, program := filepath.Join(t.TempDir(), "start"), filepath.Join(t.TempDir(), "gophenberg")
	f.placeOfficialProgram("#!/bin/sh\n: > '" + startFile + "'\nexec sleep 30\n")
	writeScript(t, program, failingScript)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go cancelOnceThere(ctx, cancel, startFile)

	err := change.SiteBuild.Check(ctx, program)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Check() error = %v, want %v", err, context.Canceled)
	}
}

func TestAStoppedCheckEndsWithWhyItStopped(t *testing.T) {
	t.Parallel()

	f := newSiteFixture(t)
	change := f.installChange("events")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := change.SiteBuild.Check(ctx, f.layout.Binary(release))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Check() error = %v, want %v", err, context.Canceled)
	}
}
