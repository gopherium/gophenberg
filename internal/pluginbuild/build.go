// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gopherium/framework/pluginkit/catalog"
	"github.com/gopherium/framework/pluginkit/link"

	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// linkedStamp is the build stamp of a program a site linked with its plugins.
const linkedStamp = "linked"

// buildInputs are what a build is linked from: a store, plugins and, once it was read, the list that names them.
type buildInputs struct {
	storeChecksum string
	plugins       []link.LinkedPlugin
	list          *catalog.List
}

// linker links the build called name for site.
type linker struct {
	buildInputs
	site Site
	name string
}

// siteBuild returns the build of the running version with the plugins of inputs, the official one for none.
func (s Site) siteBuild(ctx context.Context, inputs buildInputs) (*updater.SiteBuild, error) {
	if len(inputs.plugins) == 0 {
		return &updater.SiteBuild{Name: s.version(), Check: s.checkProgram}, nil
	}
	l := &linker{buildInputs: inputs, site: s}
	l.name = version.LinkedBuildName(s.version(),
		link.InputsChecksum(s.version(), platform(), inputs.storeChecksum, inputs.plugins...))
	siteBuild := &updater.SiteBuild{Name: l.name, WriteProgram: l.writeProgram, Check: s.checkProgram}
	if pathExists(s.layout().Build(l.name)) {
		return siteBuild, nil
	}
	err := checkFreeMemory(memoryFile, s.Settings.MinFreeMemory, s.Settings.names.Key("PLUGIN_LINK_MEMORY_MB"))
	if err != nil {
		return nil, err
	}
	siteBuild.DiskBytes, err = l.diskBytes(ctx)
	return siteBuild, err
}

// pathExists reports whether there is a file or folder at path.
func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// diskBytes returns how many bytes the link may write: a program like the running one, and each folder the site lacks.
func (l *linker) diskBytes(ctx context.Context) (int64, error) {
	info, err := os.Stat(l.site.layout().Binary(l.site.Job.RunningBuild))
	if err != nil {
		return 0, fmt.Errorf("pluginbuild: read the size of the running program: %w", err)
	}
	size := info.Size()
	inputs := []linkInput{l.storeInput()}
	for _, plugin := range l.plugins {
		inputs = append(inputs, l.pluginInput(plugin))
	}
	for _, input := range inputs {
		if pathExists(input.folder) {
			continue
		}
		archive, err := l.archiveOf(ctx, input)
		if err != nil {
			return 0, err
		}
		size += archive.Size + archive.UnpackedSize
	}
	return size, nil
}

// writeProgram links the program into folder, downloading each store or plugin the site has no usable copy of.
func (l *linker) writeProgram(ctx context.Context, folder string) error {
	store, err := l.readStore(ctx)
	if err != nil {
		return err
	}
	var plugins []*link.Plugin
	var names []string
	for _, linkedPlugin := range l.plugins {
		plugin, err := l.readPlugin(ctx, linkedPlugin)
		if err != nil {
			return err
		}
		plugins, names = append(plugins, plugin), append(names, nameOf(linkedPlugin))
	}
	inputs, err := link.NewInputs(store, plugins...)
	if err != nil {
		return err
	}
	l.site.report("linking Gophenberg %s with %s", l.site.version(), strings.Join(names, ", "))
	programFile := filepath.Join(folder, filepath.Base(l.site.layout().Binary(l.name)))
	_, err = link.WriteProgram(ctx, inputs, programFile, link.Options{
		MaxProcs: runtime.GOMAXPROCS(0),
		Variables: []link.Variable{
			{Name: version.StampVariable, Value: linkedStamp}, {Name: version.CommitVariable, Value: store.Commit},
			{Name: version.BuildNameVariable, Value: l.name},
		},
	})
	return err
}

// report writes one line for people on the error stream of the site.
func (s Site) report(format string, args ...any) {
	_, _ = fmt.Fprintf(s.Stderr, format+"\n", args...)
}
