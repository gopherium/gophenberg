// SPDX-License-Identifier: Apache-2.0

// Package pluginbuildtest offers tests a plugin repository whose compiler and linker are shell scripts.
package pluginbuildtest

import (
	"archive/tar"
	"cmp"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/link"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/signature"
	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

const (
	// packagePrefix starts the import path of every test plugin.
	packagePrefix = "example.com/plugins/"
	// pluginListFile is the list of the files of a compiled plugin.
	pluginListFile = "compiled-plugin.json"
)

// Plugin is one version of a plugin a test repository offers.
type Plugin struct {
	ID, Version string
	// Requires, Engines and Backend are those of its manifest, Backend empty for a package named after ID.
	Requires map[string]string
	Engines  []string
	Backend  string
	// CheckScript is the line of shell its programs run when they check themselves, empty to pass.
	CheckScript string
}

// Repository is a plugin repository on loopback that offers a store of one release and plugins compiled for it.
type Repository struct {
	// Address is where the repository is.
	Address string
	// List is the list the next Publish signs, under the serial after the one before.
	List catalog.List

	t                     testing.TB
	release               string
	storeFiles            folderFiles
	server                *httptest.Server
	listKey, timestampKey ed25519.PrivateKey
	mu                    sync.Mutex
	files                 map[string][]byte
	downloadedFiles       []string
	isStopped             bool
}

// NewRepository starts a repository of plugins for release on this platform, closed when t ends.
func NewRepository(t testing.TB, release string, plugins ...Plugin) *Repository {
	t.Helper()
	r := &Repository{
		t: t, release: release, storeFiles: storeFiles(t, release), files: map[string][]byte{},
		listKey: newKey(t), timestampKey: newKey(t),
	}
	r.server = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.server.Close)
	r.Address = r.server.URL
	archiveBody, archive := r.storeFiles.pack(t)
	r.List.Stores = []catalog.Store{{
		Version: release, Platform: runtime.GOOS + "/" + runtime.GOARCH, Checksum: r.StoreChecksum(),
		Archive: r.putArchive("store-"+release+".tar.gz", archiveBody, archive),
	}}
	r.Offer(plugins...)
	return r
}

// newKey returns a new key that signs files.
func newKey(t testing.TB) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("making a key: %v", err)
	}
	return key
}

// ListedKeys returns the entries of a key list that name the two keys of the repository.
func (r *Repository) ListedKeys() []update.ListedKey {
	r.t.Helper()
	listName, listErr := signature.Multikey(r.listKey.Public())
	timestampName, timestampErr := signature.Multikey(r.timestampKey.Public())
	if listErr != nil || timestampErr != nil {
		r.t.Fatalf("writing the keys of the repository: %v, %v", listErr, timestampErr)
	}
	return []update.ListedKey{
		{Role: update.RolePluginList, Multikey: listName},
		{Role: update.RolePluginTimestamp, Multikey: timestampName},
	}
}

// StoreChecksum returns the checksum of the list of the store's files.
func (r *Repository) StoreChecksum() string {
	return checksumOf([]byte(r.storeFiles["store.json"]))
}

// Offer adds plugins to the list as the newest version of each and publishes it.
func (r *Repository) Offer(plugins ...Plugin) {
	r.t.Helper()
	for _, plugin := range plugins {
		archiveBody, archive := r.filesOf(plugin).pack(r.t)
		r.offerArchive(plugin, archiveBody, archive)
	}
	r.Publish()
}

// OfferLink adds plugin to the list with an archive that holds a symbolic link and publishes it.
func (r *Repository) OfferLink(plugin Plugin) {
	r.t.Helper()
	archiveBody, archive := r.filesOf(plugin).packAs(r.t,
		tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd", Mode: 0o777})
	r.offerArchive(plugin, archiveBody, archive)
	r.Publish()
}

// offerArchive adds plugin to the list as its newest version and serves archiveBody as its archive.
func (r *Repository) offerArchive(plugin Plugin, archiveBody []byte, archive catalog.Archive) {
	build := catalog.Build{
		StoreChecksum: r.StoreChecksum(), Checksum: r.LinkedPlugin(plugin).Checksum,
		Archive: r.putArchive(plugin.archiveName(), archiveBody, archive),
	}
	entry := r.ListEntry(plugin.ID)
	entry.Versions = slices.Insert(entry.Versions, 0,
		catalog.PluginVersion{Version: plugin.Version, Builds: []catalog.Build{build}})
}

// ListEntry returns the entry of the plugin id in the list, which it adds when there is none.
func (r *Repository) ListEntry(id string) *catalog.Plugin {
	i := slices.IndexFunc(r.List.Plugins, func(plugin catalog.Plugin) bool { return plugin.ID == id })
	if i < 0 {
		i = len(r.List.Plugins)
		r.List.Plugins = append(r.List.Plugins, catalog.Plugin{ID: id, Name: id})
	}
	return &r.List.Plugins[i]
}

// ClosePlugin closes the plugin id for reason and publishes the list.
func (r *Repository) ClosePlugin(id, reason string) {
	r.t.Helper()
	r.ListEntry(id).ClosedReason = reason
	r.Publish()
}

// Publish signs the list under the next serial and serves it.
func (r *Repository) Publish() {
	r.t.Helper()
	r.PublishAs(r.List.Serial + 1)
}

// PublishAs signs the list under serial and serves it.
func (r *Repository) PublishAs(serial int64) {
	r.t.Helper()
	r.List.Serial, r.List.Expires = serial, time.Now().AddDate(0, 0, 30)
	listFile, err := catalog.SignList(r.List, r.listKey)
	if err != nil {
		r.t.Fatalf("signing the list: %v", err)
	}
	timestampFile, err := catalog.SignTimestamp(listFile, time.Now().AddDate(0, 0, 7), r.timestampKey)
	if err != nil {
		r.t.Fatalf("signing the timestamp file: %v", err)
	}
	r.Put(catalog.ListPath(serial), listFile)
	r.Put(catalog.TimestampPath, timestampFile)
}

// Stop makes the repository end every connection with no answer, on a port that no other server can take.
func (r *Repository) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.isStopped = true
}

// Put serves body at path.
func (r *Repository) Put(path string, body []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[path] = body
}

// PutArchive serves body in place of the archive of plugin, whose entry in the list stays as it is.
func (r *Repository) PutArchive(plugin Plugin, body []byte) {
	r.Put(plugin.archiveName(), body)
}

// putArchive serves body as the archive called name and returns its entry in the list with its address.
func (r *Repository) putArchive(name string, body []byte, archive catalog.Archive) catalog.Archive {
	r.Put(name, body)
	archive.URL = r.Address + "/" + name
	return archive
}

// DownloadedArchives returns the names of the archives somebody downloaded, in order.
func (r *Repository) DownloadedArchives() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	isArchive := func(name string) bool { return strings.HasSuffix(name, ".tar.gz") }
	return slices.DeleteFunc(slices.Clone(r.downloadedFiles), func(name string) bool { return !isArchive(name) })
}

// serve answers the file the request names, or 404, and nothing at all once the repository stopped.
func (r *Repository) serve(w http.ResponseWriter, request *http.Request) {
	name := strings.TrimPrefix(request.URL.Path, "/")
	r.mu.Lock()
	isStopped := r.isStopped
	if !isStopped {
		r.downloadedFiles = append(r.downloadedFiles, name)
	}
	body, isServed := r.files[name]
	r.mu.Unlock()
	if isStopped {
		panic(http.ErrAbortHandler)
	}
	if !isServed {
		http.NotFound(w, request)
		return
	}
	_, _ = w.Write(body)
}

// archiveName returns the name of the archive of the plugin.
func (p Plugin) archiveName() string {
	return p.ID + "-" + p.Version + ".tar.gz"
}

// filesOf returns the files of plugin compiled against the store of the repository.
func (r *Repository) filesOf(plugin Plugin) folderFiles {
	r.t.Helper()
	backend := cmp.Or(plugin.Backend, packagePrefix+plugin.ID)
	files := folderFiles{
		"plugin.json": marshal(r.t, wire.Manifest{
			ID: plugin.ID, Name: plugin.ID, Version: plugin.Version, Backend: backend, Requires: plugin.Requires,
			Engines: plugin.Engines,
		}),
		"packages/" + backend + ".a": plugin.CheckScript + "\n",
	}
	files[pluginListFile] = marshal(r.t, map[string]any{
		"format": 1, "program_version": r.release, "store_checksum": r.StoreChecksum(), "files": files.checksums(),
	})
	return files
}

// LinkedPlugin returns what the record of a program names plugin as.
func (r *Repository) LinkedPlugin(plugin Plugin) link.LinkedPlugin {
	r.t.Helper()
	checksum := checksumOf([]byte(r.filesOf(plugin)[pluginListFile]))
	return link.LinkedPlugin{ID: plugin.ID, Version: plugin.Version, Checksum: checksum}
}

// BuildName returns the name of the build of the release linked with plugins.
func (r *Repository) BuildName(plugins ...Plugin) string {
	r.t.Helper()
	var linkedPlugins []link.LinkedPlugin
	for _, plugin := range plugins {
		linkedPlugins = append(linkedPlugins, r.LinkedPlugin(plugin))
	}
	return version.LinkedBuildName(r.release,
		link.InputsChecksum(r.release, runtime.GOOS+"/"+runtime.GOARCH, r.StoreChecksum(), linkedPlugins...))
}

// LinkBuild unpacks the store and plugins into the install root of layout, links them and returns the build's name.
func (r *Repository) LinkBuild(layout updater.Layout, plugins ...Plugin) string {
	r.t.Helper()
	storeFolder := layout.Store(r.release, r.StoreChecksum())
	r.storeFiles.write(r.t, storeFolder)
	store, err := link.ReadStore(storeFolder)
	if err != nil {
		r.t.Fatalf("reading the store: %v", err)
	}
	var compiledPlugins []*link.Plugin
	for _, plugin := range plugins {
		folder := layout.Plugin(r.LinkedPlugin(plugin))
		r.filesOf(plugin).write(r.t, folder)
		compiledPlugin, err := link.ReadPlugin(folder)
		if err != nil {
			r.t.Fatalf("reading the plugin %s: %v", plugin.ID, err)
		}
		compiledPlugins = append(compiledPlugins, compiledPlugin)
	}
	name := r.BuildName(plugins...)
	r.linkProgram(layout.Binary(name), name, store, compiledPlugins)
	return name
}

// linkProgram links store and plugins into programFile as the build called name.
func (r *Repository) linkProgram(programFile, name string, store *link.Store, plugins []*link.Plugin) {
	r.t.Helper()
	inputs, err := link.NewInputs(store, plugins...)
	if err != nil {
		r.t.Fatalf("combining the plugins: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(programFile), 0o755); err != nil {
		r.t.Fatal(err)
	}
	_, err = link.WriteProgram(r.t.Context(), inputs, programFile, link.Options{MaxProcs: 1, Variables: []link.Variable{
		{Name: version.StampVariable, Value: "linked"}, {Name: version.CommitVariable, Value: store.Commit},
		{Name: version.BuildNameVariable, Value: name},
	}})
	if err != nil {
		r.t.Fatalf("linking %s: %v", name, err)
	}
}
