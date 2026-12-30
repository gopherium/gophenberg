// SPDX-License-Identifier: Apache-2.0

// Package pluginbuild links the plugins a site takes from a plugin repository into a new build of the running version.
package pluginbuild

import (
	"errors"
	"io"
	"net/url"
	"runtime"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/updater"
)

// maxMegabytes is the largest size setting in megabytes, a pebibyte.
const maxMegabytes = 1 << 30

// Settings are the plugin repository a site reads and what reading and linking may use, sizes in bytes.
type Settings struct {
	// Repository is the address of the plugin repository, nil for a site that names none.
	Repository *url.URL
	// MaxListSize is the most bytes a list of the repository can have.
	MaxListSize int64
	// MinFreeMemory is how much memory and swap must be free before a link.
	MinFreeMemory int64
	names         gonsole.Env
}

// SettingsFrom reads the settings of the plugin commands env holds.
func SettingsFrom(env gonsole.Env) (Settings, error) {
	repository, repositoryErr := gonsole.Parse(env, "PLUGIN_REPOSITORY_URL", nil, update.ParseAddress)
	listMB, listErr := env.Count("PLUGIN_LIST_CAP_MB", 32, gonsole.AtMost(maxMegabytes))
	memoryMB, memoryErr := env.Count("PLUGIN_LINK_MEMORY_MB", 320, gonsole.AllowZero(), gonsole.AtMost(maxMegabytes))
	if err := errors.Join(repositoryErr, listErr, memoryErr); err != nil {
		return Settings{}, err
	}
	return Settings{
		Repository: repository, MaxListSize: int64(listMB) << 20, MinFreeMemory: int64(memoryMB) << 20, names: env,
	}, nil
}

// Site is a server install whose plugins change.
type Site struct {
	// Job is the job that switches the site to another build, whose settings and stores every change reads.
	Job      updater.Job
	Settings Settings
	// CompiledIDs are the ids of all plugins in the running program, the built-in ones among them.
	CompiledIDs []string
	// Stderr is where a change says what it downloads and links.
	Stderr io.Writer
}

// Change is what a command does to the plugins of a site.
type Change struct {
	// SiteBuild is the build to switch to, nil when nothing changes.
	SiteBuild *updater.SiteBuild
	// Summary says what the change did once the site switched, or why nothing changes, one line for each plugin.
	Summary []string
	// Warnings say why an update of every plugin leaves some of them as they are.
	Warnings []error
}

// version returns the version of Gophenberg that runs.
func (s Site) version() string {
	return s.Job.Check.Site.Running
}

// layout returns the install root of the site.
func (s Site) layout() updater.Layout {
	return s.Job.Settings.Layout()
}

// platform returns the platform of this machine as a store names it, such as linux/amd64.
func platform() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}
