// SPDX-License-Identifier: Apache-2.0

package updater_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/updater"
)

const (
	// storeChecksum is the checksum of the store every linked build of a test comes from.
	storeChecksum = "aaaaaaaaaaaa1111"
	// otherStoreChecksum is the checksum of the store of another version.
	otherStoreChecksum = "bbbbbbbbbbbb2222"
)

// eventsPlugin is the plugin a linked build of a test holds.
var eventsPlugin = link.LinkedPlugin{ID: "events", Version: "1.0.0", Checksum: "cccccccccccc3333"}

// formsPlugin is another plugin.
var formsPlugin = link.LinkedPlugin{ID: "forms", Version: "2.0.0", Checksum: "dddddddddddd4444"}

// placeLinkedBuildIn writes the linked build called name into layout with the record of a link with plugins.
func placeLinkedBuildIn(t *testing.T, layout updater.Layout, name string, plugins ...link.LinkedPlugin) {
	t.Helper()
	placeBuildIn(t, layout, name)
	release, _, _ := strings.Cut(name, "-plugins-")
	record := marshalled(t, link.Record{Format: 1, Version: release, StoreChecksum: storeChecksum, Plugins: plugins})
	if err := os.WriteFile(layout.Binary(name)+".link-record.json", record, 0o644); err != nil {
		t.Fatal(err)
	}
}

// makeFolders makes each folder with a file in it.
func makeFolders(t *testing.T, folders ...string) {
	t.Helper()
	for _, folder := range folders {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "file"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// linkInputFolders returns the paths in the store and plugins folders of layout, below the install root.
func linkInputFolders(t *testing.T, layout updater.Layout) []string {
	t.Helper()
	folders := []string{}
	for _, pattern := range []string{"store/*", "store/.*", "plugins/*", "plugins/.*"} {
		paths, err := filepath.Glob(filepath.Join(layout.Root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			folders = append(folders, strings.TrimPrefix(path, layout.Root+"/"))
		}
	}
	slices.Sort(folders)
	return slices.Compact(folders)
}

func TestLayoutNamesTheFoldersALinkReads(t *testing.T) {
	t.Parallel()

	layout := updater.Layout{Root: "/opt/gophenberg", Data: "/srv/gophenberg-data"}
	shortChecksum := link.LinkedPlugin{ID: "events", Version: "1.0.0", Checksum: "cc"}

	for got, want := range map[string]string{
		layout.Store("0.21.0", storeChecksum): "/opt/gophenberg/store/0.21.0-aaaaaaaaaaaa",
		layout.Plugin(eventsPlugin):           "/opt/gophenberg/plugins/events-1.0.0-cccccccccccc",
		layout.Plugin(shortChecksum):          "/opt/gophenberg/plugins/events-1.0.0-cc",
	} {
		if got != want {
			t.Errorf("the layout names %s, want %s", got, want)
		}
	}
}

// linkedSwitch returns a guard test whose install root switched from 0.21.0 to a build of it linked with events.
func linkedSwitch(t *testing.T) (f *guardFixture, build string) {
	t.Helper()
	build = offered + "-plugins-3fa9c1d2e4b7"
	f = newGuardFixture(t, updater.State{Step: updater.StepSwitched, From: offered, To: build})
	placeLinkedBuildIn(t, f.layout, build, eventsPlugin)
	pointLink(t, f.layout, updater.Previous, offered)
	pointLink(t, f.layout, updater.Current, build)
	return f, build
}

// keepUpdate starts the build called name and serves until the guard keeps the update, failing t when it does not.
func (f *guardFixture) keepUpdate(name string) {
	f.t.Helper()
	if err := keptServing(f.t, f, f.startedAs(name), newTestSite(nil)); err != nil {
		f.t.Fatalf("Serve() = %v, want the update kept", err)
	}
}

func TestAKeptUpdateDeletesTheLinkInputsNoBuildNeeds(t *testing.T) {
	t.Parallel()

	f, build := linkedSwitch(t)
	olderBuild := running + "-plugins-b81d04c65e2f"
	placeLinkedBuildIn(t, f.layout, olderBuild, formsPlugin)
	archiveFile, partialFolder := updater.LinkInputDownload(f.layout.Plugin(formsPlugin))
	makeFolders(t, f.layout.Store(offered, storeChecksum), f.layout.Plugin(eventsPlugin), f.layout.Plugin(formsPlugin),
		f.layout.Store(running, otherStoreChecksum), partialFolder)
	if err := os.WriteFile(archiveFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	f.keepUpdate(build)

	want := []string{"plugins/events-1.0.0-cccccccccccc", "store/0.21.0-aaaaaaaaaaaa"}
	if got := linkInputFolders(t, f.layout); !slices.Equal(got, want) {
		t.Errorf("the install root holds %q, want %q", got, want)
	}
}

func TestAKeptUpdateDeletesNothingButLinkInputs(t *testing.T) {
	t.Parallel()

	f, build := linkedSwitch(t)
	uploads := []string{"plugins/2026", "plugins/photo-5c0ffee", "store/.trash", "store/2026", "store/holiday.partial"}
	for _, path := range uploads {
		makeFolders(t, filepath.Join(f.layout.Root, path))
	}

	f.keepUpdate(build)

	if got := linkInputFolders(t, f.layout); !slices.Equal(got, uploads) {
		t.Errorf("the install root holds %q, want %q", got, uploads)
	}
}

func TestAKeptUpdateDeletesNoLinkInputWhileItCannotTellWhatTheBuildsNeed(t *testing.T) {
	t.Parallel()

	for name, hide := range map[string]func(t *testing.T, layout updater.Layout, build string){
		"a build with no record": func(t *testing.T, layout updater.Layout, build string) {
			if err := os.Remove(layout.Binary(build) + ".link-record.json"); err != nil {
				t.Fatal(err)
			}
		},
		"a folder of builds it cannot list": func(t *testing.T, layout updater.Layout, build string) {
			denied(t, filepath.Dir(layout.Build(build)), 0o300)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, build := linkedSwitch(t)
			makeFolders(t, f.layout.Store(offered, storeChecksum), f.layout.Plugin(formsPlugin))
			hide(t, f.layout, build)

			f.keepUpdate(build)

			if got := linkInputFolders(t, f.layout); len(got) != 2 {
				t.Errorf("the install root holds %q, want both folders kept", got)
			}
		})
	}
}

func TestIsLinkInputKnowsWhatALinkKeepsFromOtherFiles(t *testing.T) {
	t.Parallel()

	layout := updater.Layout{Root: "/opt/gophenberg"}
	for _, folder := range []string{layout.Store("0.21.0-rc.1", storeChecksum), layout.Plugin(eventsPlugin)} {
		archiveFile, partialFolder := updater.LinkInputDownload(folder)
		for _, path := range []string{folder, archiveFile, partialFolder} {
			if name := filepath.Base(path); !updater.IsLinkInput(name) {
				t.Errorf("IsLinkInput(%q) = false, want true", name)
			}
			if got, want := filepath.Dir(path), filepath.Dir(folder); got != want {
				t.Errorf("%s is in %s, want %s", path, got, want)
			}
		}
	}
	for _, name := range []string{
		"2026", "photo.jpg", "-aaaaaaaaaaaa", "events-1.0.0-aaaaaaaaaaa", "events-1.0.0-aaaaaaaaaaaaa",
		"events-1.0.0-AAAAAAAAAAAA", "events-1.0.0-aaaaaaaaaaaa.jpg", "events-1.0.0-aaaaaaaaaaaa.partial",
		".events-1.0.0-aaaaaaaaaaaa", ".events-1.0.0-aaaaaaaaaaaa.tar", ".events-1.0.0-aaaaaaaaaaaa.tar.gz.jpg",
	} {
		if updater.IsLinkInput(name) {
			t.Errorf("IsLinkInput(%q) = true, want false", name)
		}
	}
}

func TestAKeptUpdateKeepsTheLinkInputsOfTheBuildBeforeIt(t *testing.T) {
	t.Parallel()

	build := offered + "-plugins-3fa9c1d2e4b7"
	f := newGuardFixture(t, updater.State{Step: updater.StepSwitched, From: build, To: offered})
	placeLinkedBuildIn(t, f.layout, build, eventsPlugin)
	pointLink(t, f.layout, updater.Previous, build)
	makeFolders(t, f.layout.Store(offered, storeChecksum), f.layout.Plugin(eventsPlugin))

	f.keepUpdate(offered)

	if got := linkInputFolders(t, f.layout); len(got) != 2 {
		t.Errorf("the install root holds %q, want the folders the previous build needs", got)
	}
}

func TestApplyRejectsAStoreFolderItCannotWrite(t *testing.T) {
	t.Parallel()

	for _, folder := range []string{"store", "plugins"} {
		t.Run(folder, func(t *testing.T) {
			t.Parallel()

			f := newJobFixture(t)
			path := filepath.Join(f.layout.Root, folder)
			makeFolders(t, path)
			denied(t, path, 0o500)

			_, err := f.linkedBuildJob(&programWriter{program: linkedProgram(linkedBuild)}).Apply(t.Context())

			wantRefused(t, err, fmt.Sprintf("updater: cannot write to %s", path))
		})
	}
}
