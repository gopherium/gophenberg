// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/wire"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/gopherium/gophenberg/internal/pluginbuild/pluginbuildtest"
	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/update"
	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
	"github.com/gopherium/gophenberg/sdk"
)

// pluginInstallFeature is the feature the commands that change the plugins of a site answer to.
const pluginInstallFeature = "../../test/features/features/plugin-install.feature"

// repositorySetting is the setting that names the plugin repository of a site.
const repositorySetting = "GOPHENBERG_PLUGIN_REPOSITORY_URL"

// pluginInstallScenario is an operator scenario with the plugin repository its site reads.
type pluginInstallScenario struct {
	*operatorScenario
	repository *pluginbuildtest.Repository
}

// initializePluginInstalls binds the steps of the scenarios that change the plugins of a site to operator.
func initializePluginInstalls(sc *godog.ScenarioContext, operator *operatorScenario) {
	s := &pluginInstallScenario{operatorScenario: operator}
	sc.Given(`^a plugin repository offering "([^"]*)" and "([^"]*)"$`, s.startRepository)
	sc.Given(`^an install root running the build with "([^"]*)"(?: and "([^"]*)")?$`, s.runBuildWith)
	sc.Given(`^the plugin repository offers "([^"]*)" now$`, s.offer)
	sc.Given(`^the plugin repository closed "([^"]*)" and said "([^"]*)"$`, s.close)
	sc.Given(`^the plugin repository offers "([^"]*)", which (.*)$`, s.offerFaulty)
	sc.Given(`^the plugin repository is down$`, s.stopRepository)
	sc.Given(`^the plugin repository went back to an older list$`, s.goBackAList)
	sc.Given(`^the settings name no plugin repository$`, s.nameNoRepository)
	sc.Given(`^the build with "([^"]*)" failed its start check and the site went back$`, s.failBuildWith)
	sc.Given(`^the plugin "([^"]*)" cannot register$`, s.failRegister)
	sc.Given(`^the plugin "([^"]*)" was paused at the step "([^"]*)" with the error "([^"]*)"$`, s.pause)
	sc.Given(`^the operator ran "([^"]*)" and the site restarted$`, s.runLineAndRestart)
	sc.When(`^a person stops "([^"]*)" while it links$`, s.stopWhileLinking)
	sc.Then(`^the answer says "([^"]*)"$`, s.answerSays)
	sc.Then(`^the command asks for a restart to start the build with "([^"]*)"$`, s.asksForRestartToBuildWith)
	sc.Then(`^the (current|previous) build is (?:still )?the build with "([^"]*)"(?: and "([^"]*)")?$`,
		s.linksToBuildWith)
	sc.Then(`^the site downloaded only "([^"]*)"$`, s.downloadedOnly)
	sc.Then(`^the site keeps the files of "([^"]*)" and "([^"]*)" alone$`, s.keepsFilesOf)
}

// pluginNamed returns the plugin a scenario calls text, its id and its version, such as events 1.0.0.
func pluginNamed(text string) pluginbuildtest.Plugin {
	id, release, _ := strings.Cut(text, " ")
	return pluginbuildtest.Plugin{ID: id, Version: release}
}

// pluginsNamed returns the plugins a scenario calls texts, leaving out the empty ones.
func pluginsNamed(texts ...string) []pluginbuildtest.Plugin {
	var plugins []pluginbuildtest.Plugin
	for _, text := range texts {
		if text != "" {
			plugins = append(plugins, pluginNamed(text))
		}
	}
	return plugins
}

// layout returns the install root of the scenario.
func (s *pluginInstallScenario) layout() updater.Layout {
	return updater.Layout{Root: s.env[installRootSetting]}
}

// startRepository starts a repository offering two plugins, whose keys an update site lists, for a program with feed.
func (s *pluginInstallScenario) startRepository(first, second string) {
	s.repository = pluginbuildtest.NewRepository(s.t, version.Version(), pluginsNamed(first, second)...)
	s.site = newUpdateSite(s.t)
	s.site.publishKeyList(func(list *update.KeyList) {
		list.Keys = append(list.Keys, s.repository.ListedKeys()...)
	}, bothRoots...)
	s.env["GOPHENBERG_UPDATE_URL"], s.env["GOPHENBERG_TRUSTED_KEYS"] = s.site.address, s.site.trustedRoots()
	s.env[repositorySetting], s.env["GOPHENBERG_PLUGIN_LINK_MEMORY_MB"] = s.repository.Address, "0"
	s.index = s.indexWith()
}

// indexWith returns the manifest index of a program that holds feed and plugins.
func (s *pluginInstallScenario) indexWith(plugins ...pluginbuildtest.Plugin) []byte {
	manifests := []wire.Manifest{{ID: "feed", Name: "Feed", Version: "0.0.1"}}
	for _, plugin := range plugins {
		manifests = append(manifests, wire.Manifest{ID: plugin.ID, Name: plugin.ID, Version: plugin.Version})
	}
	return indexOver(s.t, manifests...)
}

// runBuildWith runs the build linked with one or two plugins from a new install root that holds the official one too.
func (s *pluginInstallScenario) runBuildWith(first, second string) error {
	if err := s.runOfficialBuild(); err != nil {
		return err
	}
	plugins := pluginsNamed(first, second)
	s.stamp, s.buildName = linkedStamp, s.repository.LinkBuild(s.layout(), plugins...)
	s.index = s.indexWith(plugins...)
	return errors.Join(
		placeProgram(s.layout().Root, version.Version(),
			standInProgram(version.Version(), version.Version(), officialStamp)),
		s.layout().Point(updater.Current, s.buildName),
	)
}

// offer adds the plugin called text to the list of the repository.
func (s *pluginInstallScenario) offer(text string) {
	s.repository.Offer(pluginNamed(text))
}

// close closes the plugin id in the list of the repository for reason.
func (s *pluginInstallScenario) close(id, reason string) {
	s.repository.ClosePlugin(id, reason)
}

// offerFaulty adds the plugin called text to the list of the repository with fault.
func (s *pluginInstallScenario) offerFaulty(text, fault string) error {
	plugin := pluginNamed(text)
	switch fault {
	case "was closed":
		s.repository.Offer(plugin)
		s.repository.ClosePlugin(plugin.ID, "it is closed")
	case "fits no store":
		s.repository.Offer(plugin)
		s.repository.ListEntry(plugin.ID).Versions[0].Builds[0].StoreChecksum = strings.Repeat("0", 64)
		s.repository.Publish()
	case "needs another plugin":
		plugin.Requires = map[string]string{"events": ">=1.0.0"}
		s.repository.Offer(plugin)
	case "runs on SQLite alone":
		plugin.Engines = []string{string(sdk.SQLite)}
		s.repository.Offer(plugin)
	case "was changed after its list":
		s.repository.Offer(plugin)
		s.repository.PutArchive(plugin, []byte("other bytes"))
	case "holds a link in its archive":
		s.repository.OfferLink(plugin)
	case "makes the check fail":
		plugin.CheckScript = "echo 'shop needs SHOP_SECRET'; exit 1"
		s.repository.Offer(plugin)
	default:
		return fmt.Errorf("no plugin of the repository %s", fault)
	}
	return nil
}

// stopRepository ends the web server of the repository.
func (s *pluginInstallScenario) stopRepository() {
	s.repository.Stop()
}

// goBackAList has the site read the list of the repository, then serves one of a serial before it.
func (s *pluginInstallScenario) goBackAList() error {
	if err := s.ranLine("plugin:update"); err != nil {
		return err
	}
	s.repository.PublishAs(s.repository.List.Serial - 1)
	return nil
}

// nameNoRepository leaves the plugin repository out of the settings.
func (s *pluginInstallScenario) nameNoRepository() {
	delete(s.env, repositorySetting)
}

// failBuildWith records that the build linked with the plugin called text, which stays, failed its start check.
func (s *pluginInstallScenario) failBuildWith(text string) error {
	return s.recordFailedBuild(s.repository.LinkBuild(s.layout(), pluginNamed(text)))
}

// failRegister compiles in the plugin id with a registration that fails.
func (s *pluginInstallScenario) failRegister(id string) {
	s.compiled = registrations{{ID: id, Register: func(sdk.Deps) (sdk.Plugin, error) {
		return nil, errors.New(id + " cannot register")
	}}}
}

// pause records the plugin id as paused at step with the error text.
func (s *pluginInstallScenario) pause(ctx context.Context, id, step, text string) error {
	pool, err := pgxpool.New(ctx, s.env["GOPHENBERG_DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	return postgres.NewPluginStore(pool).Pause(ctx, id, pluginkit.Step(step), text)
}

// runLineAndRestart runs the command line, then starts the build it switched to until its start check passed.
func (s *pluginInstallScenario) runLineAndRestart(line string) error {
	s.runLine(line)
	if err := s.exitsWith(exitRestart); err != nil {
		return err
	}
	name, err := s.layout().Named(updater.Current)
	if err != nil {
		return err
	}
	s.stamp, s.buildName = linkedStamp, name
	s.startSite()
	return s.succeeds()
}

// linkStopper keeps what a command writes and calls cancel once the command says that it links a program.
type linkStopper struct {
	strings.Builder
	cancel context.CancelFunc
}

// Write keeps p and calls cancel when p says that the command links.
func (w *linkStopper) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "linking Gophenberg") {
		w.cancel()
	}
	return w.Builder.Write(p)
}

// stopWhileLinking runs the command line and stops it, as an interrupt does, once it links.
func (s *pluginInstallScenario) stopWhileLinking(line string) {
	ctx, cancel := context.WithCancel(s.t.Context())
	defer cancel()
	exits := &exitCodes{}
	stderr := &linkStopper{cancel: cancel}
	var stdout strings.Builder
	code := commandLine(testkit.Getenv(s.env), s.thisBinary(), exits).Run(
		ctx, strings.Fields(line), strings.NewReader(""), &stdout, stderr)
	s.result = testkit.Result{Code: exits.of(code), Stdout: stdout.String(), Stderr: stderr.String()}
}

// answerSays fails unless the answer carries text.
func (s *pluginInstallScenario) answerSays(text string) error {
	if !strings.Contains(s.result.Stdout, text) {
		return fmt.Errorf("stdout %q does not carry %q", s.result.Stdout, text)
	}
	return nil
}

// asksForRestartToBuildWith fails unless the command asked for a restart to start the build with the plugin text names.
func (s *pluginInstallScenario) asksForRestartToBuildWith(text string) error {
	return s.asksForRestart(s.repository.BuildName(pluginNamed(text)))
}

// linksToBuildWith fails unless the install root's link called link names the build with one or two plugins.
func (s *pluginInstallScenario) linksToBuildWith(link, first, second string) error {
	return s.linksTo(link, s.repository.BuildName(pluginsNamed(first, second)...))
}

// downloadedOnly fails unless the plugin called text is the one archive the site downloaded.
func (s *pluginInstallScenario) downloadedOnly(text string) error {
	want := []string{strings.ReplaceAll(text, " ", "-") + ".tar.gz"}
	if downloads := s.repository.DownloadedArchives(); !slices.Equal(downloads, want) {
		return fmt.Errorf("the site downloaded %q, want %q", downloads, want)
	}
	return nil
}

// keepsFilesOf fails unless the install root keeps the store and the folders of two plugins, and no other plugin's.
func (s *pluginInstallScenario) keepsFilesOf(first, second string) error {
	if _, err := os.Stat(s.layout().Store(version.Version(), s.repository.StoreChecksum())); err != nil {
		return err
	}
	var want []string
	for _, plugin := range pluginsNamed(first, second) {
		want = append(want, s.layout().Plugin(s.repository.LinkedPlugin(plugin)))
	}
	folders, err := filepath.Glob(filepath.Join(filepath.Dir(want[0]), "*"))
	if err != nil || !slices.Equal(folders, want) {
		return fmt.Errorf("the install root keeps the plugin folders %q (%v), want %q", folders, err, want)
	}
	return nil
}

func TestPluginInstall(t *testing.T) {
	t.Parallel()

	runOperatorFeature(t, pluginInstallFeature, postgresOperators())
}
