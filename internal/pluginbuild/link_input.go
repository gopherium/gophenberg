// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/link"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/signature"
	"github.com/gopherium/gophenberg/internal/updater"
)

// linkInput is a store or a plugin a program is linked from.
type linkInput struct {
	// name is what people call it, and folder is where the site keeps it.
	name, folder string
	// check returns why the site has no usable copy of it, nil when it has one.
	check func() error
	// archiveIn returns where a list says to download it.
	archiveIn func(list *catalog.List) (catalog.Archive, error)
}

// storeInput returns the store of the link.
func (l *linker) storeInput() linkInput {
	release := l.site.version()
	return linkInput{
		name: "the store of Gophenberg " + release, folder: l.site.layout().Store(release, l.storeChecksum),
		check: func() error {
			_, err := l.readStoreFolder()
			return err
		},
		archiveIn: func(list *catalog.List) (catalog.Archive, error) {
			return storeArchive(list, release, l.storeChecksum)
		},
	}
}

// pluginInput returns plugin as an input of the link.
func (l *linker) pluginInput(plugin link.LinkedPlugin) linkInput {
	return linkInput{
		name: "the plugin " + nameOf(plugin), folder: l.site.layout().Plugin(plugin),
		check: func() error {
			_, err := l.readPluginFolder(plugin)
			return err
		},
		archiveIn: func(list *catalog.List) (catalog.Archive, error) { return pluginArchive(list, plugin) },
	}
}

// readStoreFolder returns the store of the link from the folder the site keeps it in.
func (l *linker) readStoreFolder() (*link.Store, error) {
	folder := l.site.layout().Store(l.site.version(), l.storeChecksum)
	store, err := link.ReadStore(folder)
	if err == nil && store.Checksum != l.storeChecksum {
		err = fmt.Errorf("pluginbuild: %s holds the store %.12s, not the one the list names", folder, store.Checksum)
	}
	return store, err
}

// readPluginFolder returns the compiled plugin from the folder the site keeps linkedPlugin in.
func (l *linker) readPluginFolder(linkedPlugin link.LinkedPlugin) (*link.Plugin, error) {
	folder := l.site.layout().Plugin(linkedPlugin)
	plugin, err := link.ReadPlugin(folder)
	if err != nil {
		return nil, err
	}
	pluginInFolder := link.LinkedPlugin{ID: plugin.ID, Version: plugin.Version, Checksum: plugin.Checksum}
	if pluginInFolder != linkedPlugin {
		return nil, fmt.Errorf("pluginbuild: %s holds %s in the build %.12s, not the one the list names", folder,
			nameOf(pluginInFolder), pluginInFolder.Checksum)
	}
	return plugin, nil
}

// readStore returns the store of the link, downloaded again when the site has no usable copy.
func (l *linker) readStore(ctx context.Context) (*link.Store, error) {
	return readInput(ctx, l, l.storeInput(), l.readStoreFolder)
}

// readPlugin returns the compiled plugin, downloaded again when the site has no usable copy, once the site can run it.
func (l *linker) readPlugin(ctx context.Context, linkedPlugin link.LinkedPlugin) (*link.Plugin, error) {
	input := l.pluginInput(linkedPlugin)
	plugin, err := readInput(ctx, l, input, func() (*link.Plugin, error) { return l.readPluginFolder(linkedPlugin) })
	if err != nil {
		return nil, err
	}
	manifest, err := wire.Read(os.DirFS(input.folder))
	return plugin, cmp.Or(err, checkManifest(manifest))
}

// readInput returns what readFolder reads of input, downloading its folder again when that fails the first time.
func readInput[T any](ctx context.Context, l *linker, input linkInput, readFolder func() (T, error)) (T, error) {
	content, err := readFolder()
	if err == nil {
		return content, nil
	}
	if err := l.download(ctx, input); err != nil {
		return content, err
	}
	return readFolder()
}

// archiveOf returns where to download input, reading the list of the repository when the link has none yet.
func (l *linker) archiveOf(ctx context.Context, input linkInput) (catalog.Archive, error) {
	if l.list == nil {
		list, err := l.site.fetchList(ctx)
		if err != nil {
			return catalog.Archive{}, fmt.Errorf("pluginbuild: this site has no usable copy of %s: %w", input.name, err)
		}
		l.list = list
	}
	return input.archiveIn(l.list)
}

// download puts a new copy of input in its folder, in place of any the site has.
func (l *linker) download(ctx context.Context, input linkInput) error {
	archive, err := l.archiveOf(ctx, input)
	if err != nil {
		return err
	}
	archiveFile, partialFolder := updater.LinkInputDownload(input.folder)
	if err := cmp.Or(os.MkdirAll(filepath.Dir(input.folder), 0o755), os.RemoveAll(partialFolder)); err != nil {
		return fmt.Errorf("pluginbuild: %w", err)
	}
	defer func() { _, _ = os.Remove(archiveFile), os.RemoveAll(partialFolder) }()
	l.site.report("downloading %s, %d MB at most", input.name, (archive.Size+1<<20-1)>>20)
	file, err := updater.FileDownload{
		Address: archive.URL, Check: checksumCheck(archive.Checksum), Partial: archiveFile, Cap: archive.Size,
		Client: updater.NewClient(l.site.Job.Settings.DownloadTimeout),
	}.Fetch(ctx)
	if err != nil {
		return fmt.Errorf("pluginbuild: download %s: %w", input.name, err)
	}
	defer func() { _ = file.Close() }()
	if err := unpack(ctx, file, partialFolder, archive.UnpackedSize); err != nil {
		return fmt.Errorf("pluginbuild: unpack %s: %w", input.name, err)
	}
	return cmp.Or(os.RemoveAll(input.folder), os.Rename(partialFolder, input.folder))
}

// checksumCheck returns the check that a downloaded file has the SHA-256 listedChecksum, in hex.
func checksumCheck(listedChecksum string) func(file io.ReadSeeker) error {
	listedChecksum = "sha256:" + listedChecksum
	return func(file io.ReadSeeker) error {
		if checksum, err := signature.Checksum(file); checksum != listedChecksum {
			return cmp.Or(err, fmt.Errorf("rejected the archive, its checksum is %s, not %s, the one the list names",
				checksum, listedChecksum))
		}
		return nil
	}
}
