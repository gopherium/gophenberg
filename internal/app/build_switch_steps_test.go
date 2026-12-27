// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/updater"
	"github.com/gopherium/gophenberg/internal/version"
)

// pluginBuildsFeature is the feature the switches between two builds of one version answer to.
const pluginBuildsFeature = "../../test/features/features/plugin-builds.feature"

// linkedStamp is the build stamp of a binary a site linked with its plugins.
const linkedStamp = "linked"

// brokenPrograms are the programs linked with events that a switch rejects, by what a scenario says of each.
var brokenPrograms = map[string]string{
	"names another version":                standInProgram("99.0.0", buildNameOf("events"), linkedStamp),
	"names the build of other plugins":     standInProgram(version.Version(), buildNameOf("forms"), linkedStamp),
	"carries the stamp of official builds": standInProgram(version.Version(), buildNameOf("events"), officialStamp),
	"does not answer in time":              "#!/bin/sh\nexec sleep 30\n",
}

// buildSwitchScenario is an operator scenario with the program a link writes, the error it ends with and its runs.
type buildSwitchScenario struct {
	*operatorScenario
	linkedProgram string
	linkErr       error
	linkCount     int
}

// initializeBuildSwitches binds the steps of the scenarios that switch between two builds of this version to operator.
func initializeBuildSwitches(sc *godog.ScenarioContext, operator *operatorScenario) {
	s := &buildSwitchScenario{operatorScenario: operator}
	sc.Given(`^an install root running the build linked with "([^"]*)"$`, s.runLinkedBuild)
	sc.Given(`^an install root where the site switched from (?:this version|the build linked with "([^"]*)") to the `+
		`build linked with "([^"]*)"$`, s.runSwitchedBuild)
	sc.Given(`^the install root holds the (older )?build linked with "([^"]*)"$`, s.placeLinkedBuild)
	sc.Given(`^the build linked with "([^"]*)" failed its start check after a switch and went back$`,
		s.recordFailedLinkedBuild)
	sc.Given(`^the official build of this version failed its start check after a switch and went back$`,
		s.recordFailedOfficialBuild)
	sc.Given(`^the update from "([^"]*)" to this version raised the minimum version and stays failed$`,
		s.recordUpdateThatStaysFailed)
	sc.Given(`^the link of the new program fails, saying "([^"]*)"$`, s.failLink)
	sc.Given(`^the linked program (names another version|names the build of other plugins|`+
		`carries the stamp of official builds|does not answer in time)$`, s.breakLinkedProgram)
	sc.Given(`^the database backup fails$`, s.failBackup)
	sc.Given(`^the settings keep (\d+) build of each kind$`, s.setBuildLimit)
	sc.When(`^the site switches to the build linked with "([^"]*)"$`, s.switchToLinkedBuild)
	sc.When(`^a person retries the switch to the build linked with "([^"]*)"$`, s.retryLinkedBuild)
	sc.When(`^the site switches back to the official build of this version$`, s.switchToOfficialBuild)
	sc.Then(`^the command asks for a restart to start the build linked with "([^"]*)"$`, s.asksForRestartToLinkedBuild)
	sc.Then(`^the (current|previous) build is (?:still )?the build linked with "([^"]*)"$`, s.linksToLinkedBuild)
	sc.Then(`^the install root keeps a database backup named after this version and the word plugins$`,
		s.keepsPluginBackup)
	sc.Then(`^the update status says the switch to the build linked with "([^"]*)" (waits for its first start|is kept)$`,
		s.statusNamesSwitch)
	sc.Then(`^the update status lists the build linked with "([^"]*)" as the only one refused$`,
		s.statusListsBuildAsOnlyRefused)
	sc.Then(`^the site linked no program$`, s.linksNoProgram)
	sc.Then(`^the install root holds no folder of the build linked with "([^"]*)"$`, s.holdsNoFolderOf)
	sc.Then(`^the install root still holds the (?:official build of this version|build linked with "([^"]*)")$`,
		s.holdsProgramOf)
	sc.Then(`^the answer names this version and the build linked with "([^"]*)"$`, s.namesVersionAndBuild)
}

// buildNameOf returns the name of the build of this version linked with plugins, the version itself for none.
func buildNameOf(plugins string) string {
	if plugins == "" {
		return version.Version()
	}
	return version.LinkedBuildName(version.Version(), sha256.Sum256([]byte(plugins)))
}

// standInProgram returns a stand-in gophenberg that says it is the build of release called name, carrying stamp.
func standInProgram(release, name, stamp string) string {
	return fmt.Sprintf("#!/bin/sh\necho '{\"version\":%q,\"build_name\":%q,\"stamp\":%q}'\n", release, name, stamp)
}

// runLinkedBuild runs the build linked with plugins from a new install root that holds the official build beside it.
func (s *buildSwitchScenario) runLinkedBuild(plugins string) error {
	if err := s.runOfficialBuild(); err != nil {
		return err
	}
	s.stamp, s.buildName = linkedStamp, buildNameOf(plugins)
	root := s.env[installRootSetting]
	return errors.Join(
		placeProgram(root, version.Version(), standInProgram(version.Version(), version.Version(), officialStamp)),
		s.placeLinkedBuild("", plugins),
		updater.Layout{Root: root}.Point(updater.Current, s.buildName),
	)
}

// runSwitchedBuild runs the build linked with newPlugins after a switch from the one linked with oldPlugins, if any.
func (s *buildSwitchScenario) runSwitchedBuild(oldPlugins, newPlugins string) error {
	if err := s.runLinkedBuild(newPlugins); err != nil {
		return err
	}
	return switchedInstall(s.env[installRootSetting], buildNameOf(oldPlugins), buildNameOf(newPlugins))
}

// placeLinkedBuild writes the build linked with plugins into the install root, dated a day ago for any ageWord.
func (s *buildSwitchScenario) placeLinkedBuild(ageWord, plugins string) error {
	root, name := s.env[installRootSetting], buildNameOf(plugins)
	err := placeProgram(root, name, standInProgram(version.Version(), name, linkedStamp))
	if err != nil || ageWord == "" {
		return err
	}
	dayAgo := time.Now().AddDate(0, 0, -1)
	return os.Chtimes(updater.Layout{Root: root}.Build(name), dayAgo, dayAgo)
}

// recordFailedLinkedBuild records that the build linked with plugins, which stays in the root, failed its start check.
func (s *buildSwitchScenario) recordFailedLinkedBuild(plugins string) error {
	return errors.Join(s.placeLinkedBuild("", plugins), s.recordFailedBuild(buildNameOf(plugins)))
}

// recordFailedOfficialBuild records that the official build of this version failed its start check after a switch back.
func (s *buildSwitchScenario) recordFailedOfficialBuild() error {
	return s.recordFailedBuild(version.Version())
}

// recordUpdateThatStaysFailed records that the update from oldVersion raised the minimum version and stays failed.
func (s *buildSwitchScenario) recordUpdateThatStaysFailed(oldVersion string) error {
	return editState(s.env[installRootSetting], func(state *updater.State) {
		*state = updater.State{
			Step: updater.StepFailed, From: oldVersion, To: version.Version(), Attempts: 1, DatabaseReached: true,
			LongJump: true, Backup: switchBackup, Refused: []string{version.Version()},
		}
	})
}

// failLink has every link end with an error saying text.
func (s *buildSwitchScenario) failLink(text string) {
	s.linkErr = errors.New(text)
}

// breakLinkedProgram has every link write the broken program called fault, with a 100 ms limit for a silent one.
func (s *buildSwitchScenario) breakLinkedProgram(fault string) {
	s.linkedProgram = brokenPrograms[fault]
	if fault == "does not answer in time" {
		s.env["GOPHENBERG_UPDATE_VERIFY_TIMEOUT"] = "100ms"
	}
}

// failBackup backs up with a pg_dump stand-in whose dump fails.
func (s *buildSwitchScenario) failBackup() {
	s.env["GOPHENBERG_PG_DUMP_BIN"] = standInDump(s.t, "exit 1")
}

// setBuildLimit sets how many builds of each kind the install root keeps.
func (s *buildSwitchScenario) setBuildLimit(limit int) {
	s.env["GOPHENBERG_UPDATE_VERSIONS_KEEP"] = strconv.Itoa(limit)
}

// switchToLinkedBuild switches the site to the build linked with plugins.
func (s *buildSwitchScenario) switchToLinkedBuild(plugins string) {
	s.switchTo(s.siteBuildOf(plugins), false)
}

// retryLinkedBuild switches the site to the build linked with plugins although it failed its start check before.
func (s *buildSwitchScenario) retryLinkedBuild(plugins string) {
	s.switchTo(s.siteBuildOf(plugins), true)
}

// switchToOfficialBuild switches the site to the official build of this version its install root holds.
func (s *buildSwitchScenario) switchToOfficialBuild() {
	s.switchTo(updater.SiteBuild{Name: version.Version()}, false)
}

// siteBuildOf returns the build linked with plugins, whose link writes its program and counts its runs.
func (s *buildSwitchScenario) siteBuildOf(plugins string) updater.SiteBuild {
	name := buildNameOf(plugins)
	program := cmp.Or(s.linkedProgram, standInProgram(version.Version(), name, linkedStamp))
	return updater.SiteBuild{Name: name, WriteProgram: func(_ context.Context, dir string) error {
		s.linkCount++
		return errors.Join(s.linkErr, os.WriteFile(filepath.Join(dir, "gophenberg"), []byte(program), 0o755))
	}}
}

// switchTo runs a command beside the core ones that switches the site to siteBuild, keeping what it answers.
func (s *buildSwitchScenario) switchTo(siteBuild updater.SiteBuild, isRetry bool) {
	exits := &exitCodes{}
	program := commandLine(testkit.Getenv(s.env), s.thisBinary(), exits)
	program.Commands = append(program.Commands, gonsole.Command{
		Name: "switch-build", Summary: "switch to another build of this version",
		Run: exits.keep(func(ctx context.Context, call gonsole.Call) error {
			job, release, err := applyJob(ctx, call, s.thisBinary())
			if err != nil {
				return err
			}
			defer release()
			job.SiteBuild, job.Retry = &siteBuild, isRetry
			state, err := job.Apply(ctx)
			if err != nil {
				return err
			}
			return restartError{buildName: state.To}
		}),
	})
	s.result = testkit.Run(s.t, program, "", "switch-build")
	s.result.Code = exits.of(s.result.Code)
}

// asksForRestartToLinkedBuild fails unless the command asked for a restart to start the build linked with plugins.
func (s *buildSwitchScenario) asksForRestartToLinkedBuild(plugins string) error {
	return s.asksForRestart(buildNameOf(plugins))
}

// linksToLinkedBuild fails unless the install root's link called link names the build linked with plugins.
func (s *buildSwitchScenario) linksToLinkedBuild(link, plugins string) error {
	return s.linksTo(link, buildNameOf(plugins))
}

// keepsPluginBackup fails unless the install root keeps one backup named after this version and the word plugins.
func (s *buildSwitchScenario) keepsPluginBackup() error {
	_, err := backupIn(s.env[installRootSetting], version.Version()+"-plugins")
	return err
}

// statusNamesSwitch fails unless update:status says the switch to the build linked with plugins got as far as progress.
func (s *buildSwitchScenario) statusNamesSwitch(plugins, progress string) error {
	step := map[string]updater.Step{
		"waits for its first start": updater.StepSwitched, "is kept": updater.StepCommitted,
	}[progress]
	status, err := s.updateStatus()
	if err != nil {
		return err
	}
	if status.Update.Step != step || status.Update.To != buildNameOf(plugins) {
		return fmt.Errorf("update:status says %+v, want the switch to %s at the step %s", status.Update,
			buildNameOf(plugins), step)
	}
	return nil
}

// statusListsBuildAsOnlyRefused fails unless update:status lists the build linked with plugins alone as refused.
func (s *buildSwitchScenario) statusListsBuildAsOnlyRefused(plugins string) error {
	status, err := s.updateStatus()
	if err != nil {
		return err
	}
	if want := []string{buildNameOf(plugins)}; !slices.Equal(status.Update.Refused, want) {
		return fmt.Errorf("update:status lists %q as refused, want %q", status.Update.Refused, want)
	}
	return nil
}

// linksNoProgram fails when a switch linked a program.
func (s *buildSwitchScenario) linksNoProgram() error {
	if s.linkCount != 0 {
		return fmt.Errorf("the site linked %d programs, want none", s.linkCount)
	}
	return nil
}

// holdsNoFolderOf fails when the install root holds a folder of the build linked with plugins, finished or not.
func (s *buildSwitchScenario) holdsNoFolderOf(plugins string) error {
	folders, err := filepath.Glob(filepath.Join(s.env[installRootSetting], "versions", "*"+buildNameOf(plugins)+"*"))
	if err != nil || len(folders) != 0 {
		return fmt.Errorf("the install root holds %q (%v), want no folder of that build", folders, err)
	}
	return nil
}

// holdsProgramOf fails unless the install root holds the program linked with plugins, the official one for none.
func (s *buildSwitchScenario) holdsProgramOf(plugins string) error {
	_, err := os.Stat(updater.Layout{Root: s.env[installRootSetting]}.Binary(buildNameOf(plugins)))
	return err
}

// namesVersionAndBuild fails unless the answer names this version and the build linked with plugins.
func (s *buildSwitchScenario) namesVersionAndBuild(plugins string) error {
	var facts struct {
		Version   string `json:"version"`
		BuildName string `json:"build_name"`
	}
	err := json.Unmarshal([]byte(s.result.Stdout), &facts)
	if err != nil || facts.Version != version.Version() || facts.BuildName != buildNameOf(plugins) {
		return fmt.Errorf("the answer %q (%v) does not name the version %s and the build %s", s.result.Stdout, err,
			version.Version(), buildNameOf(plugins))
	}
	return nil
}

func TestPluginBuilds(t *testing.T) {
	t.Parallel()

	runOperatorFeature(t, pluginBuildsFeature, postgresOperators())
}
