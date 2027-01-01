// SPDX-License-Identifier: Apache-2.0

package devsite_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"

	"github.com/gopherium/gophenberg/internal/seed"
)

// pluginDevelopmentFeature is the feature that describes gophenberg dev.
const pluginDevelopmentFeature = "../features/features/plugin-development.feature"

// programSetting is the variable that names the gophenberg program the scenarios run.
const programSetting = "GOPHENBERG_TEST_PROGRAM"

// developmentScenario is the state of one scenario: the author's plugin, where its site is and the commands that run.
type developmentScenario struct {
	t             *testing.T
	program       string
	coreFolder    string
	settings      []string
	address       string
	plugin        notesPlugin
	filesAtStart  []string
	command       *devCommand
	secondCommand *devCommand
}

// stepsBinder binds the steps of one scenario, which run program.
type stepsBinder func(t *testing.T, program string, sc *godog.ScenarioContext)

func TestPluginDevelopment(t *testing.T) {
	runProgramFeature(t, pluginDevelopmentFeature, bindPluginDevelopment)
}

// runProgramFeature runs the feature at path with the program the environment names, its steps bound by bindSteps.
func runProgramFeature(t *testing.T, path string, bindSteps stepsBinder) {
	t.Helper()
	program := os.Getenv(programSetting)
	if program == "" {
		t.Skipf("%s does not name the program to run, such as the one make build-release builds", programSetting)
	}
	suite := godog.TestSuite{
		ScenarioInitializer: func(sc *godog.ScenarioContext) { bindSteps(t, program, sc) },
		Options: &godog.Options{
			Format: "pretty", Paths: []string{path}, Tags: "~@wip", Strict: true, TestingT: t,
		},
	}
	if suite.Run() != 0 {
		t.Error("the feature did not pass")
	}
}

// newDevelopmentScenario returns the state of a scenario of sc that runs program, stopping its command at the end.
func newDevelopmentScenario(t *testing.T, program string, sc *godog.ScenarioContext) *developmentScenario {
	s := &developmentScenario{t: t, program: program}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		return ctx, s.prepare()
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		return ctx, s.stopCommand()
	})
	return s
}

// bindPluginDevelopment binds the steps of a scenario about gophenberg dev, with a plugin of its own.
func bindPluginDevelopment(t *testing.T, program string, sc *godog.ScenarioContext) {
	s := newDevelopmentScenario(t, program, sc)
	sc.Step(`^a plugin "([^"]*)" in a folder of its own, whose route "([^"]*)" answers "([^"]*)"$`, s.writePlugin)
	sc.Step(`^the route "([^"]*)" of the plugin answers its setting "([^"]*)"$`, s.addSettingRoute)
	sc.Step(`^the plugin keeps its notes in a table of its own$`, s.addTable)
	initializeCommandSteps(sc, s)
	initializeChangeSteps(sc, s)
	initializeSiteSteps(sc, s)
}

// initializeCommandSteps binds the steps that run and stop the command and read what it says.
func initializeCommandSteps(sc *godog.ScenarioContext, s *developmentScenario) {
	sc.Step(`^the author runs gophenberg dev$`, s.runCommand)
	sc.Step(`^the author runs gophenberg dev in a second terminal$`, s.runSecondCommand)
	sc.Step(`^the author stops the command and runs it again$`, s.runCommandAgain)
	sc.Step(`^the author stops the command and runs it again with -reset$`, s.runCommandAgainWithReset)
	sc.Step(`^the command is killed$`, s.killCommand)
	sc.Step(`^the command says that the plugin "([^"]*)" is active$`, s.saysActive)
	sc.Step(`^the command says that the plugin "([^"]*)" is paused at the step "([^"]*)", with "([^"]*)"$`, s.saysPaused)
	sc.Step(`^the command names the file and the line of the error$`, s.saysErrorPlace)
	sc.Step(`^the command says that the site goes back to the database from before the second file ran$`,
		s.saysOlderDatabase)
	sc.Step(`^the second command fails, naming the address of the site that runs$`, s.secondCommandFails)
}

// initializeChangeSteps binds the steps that change the plugin's files.
func initializeChangeSteps(sc *godog.ScenarioContext, s *developmentScenario) {
	sc.Step(`^the route "/greeting" is changed to answer "([^"]*)"$`, s.changeGreeting)
	sc.Step(`^the plugin is changed so that it does not build$`, s.breakBuild)
	sc.Step(`^the plugin is changed so that it fails to register with "([^"]*)"$`, s.breakRegister)
	sc.Step(`^the author writes "([^"]*)" into the \.env of the plugin$`, s.writeEnvFile)
	sc.Step(`^a second migration file is saved with only its first line$`, s.startSecondMigration)
	sc.Step(`^the second migration file is finished, adding the column "([^"]*)"$`, s.finishSecondMigration)
}

// initializeSiteSteps binds the steps that visit the site and look at the plugin's folder.
func initializeSiteSteps(sc *godog.ScenarioContext, s *developmentScenario) {
	sc.Step(`^the route "([^"]*)" of the plugin answers "([^"]*)"$`, s.routeAnswers)
	sc.Step(`^the demo administrator can sign in$`, s.administratorSignsIn)
	sc.Step(`^the folder of the plugin holds no new file$`, s.folderIsUnchanged)
	sc.Step(`^the site answers its public pages$`, s.siteAnswersPublicPages)
	sc.Step(`^a note "([^"]*)" is saved$`, s.saveNote)
	sc.Step(`^the plugin holds the note "([^"]*)"$`, s.holdsNote)
	sc.Step(`^the plugin holds no note$`, s.holdsNoNote)
	sc.Step(`^nothing answers at the address of the site$`, s.nothingAnswers)
}

// prepare gives the author a folder for the plugin, one for its site and an address nothing listens at.
func (s *developmentScenario) prepare() error {
	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		return err
	}
	s.address = listener.Addr().String()
	if err := listener.Close(); err != nil {
		return err
	}
	s.coreFolder, err = filepath.Abs(filepath.Join("..", ".."))
	s.plugin.folder = s.t.TempDir()
	s.settings = []string{
		"GOPHENBERG_DEV_DIR=" + s.t.TempDir(), "GOPHENBERG_ADDR=" + s.address, "GOPHENBERG_DEV_WATCH_INTERVAL=50ms",
	}
	return err
}

// stopCommand ends the command that still runs, if any does.
func (s *developmentScenario) stopCommand() error {
	if s.command == nil {
		return nil
	}
	select {
	case <-s.command.done:
		return nil
	default:
		return s.command.interrupt()
	}
}

// writePlugin writes the plugin id, whose route answers answer.
func (s *developmentScenario) writePlugin(id, route, answer string) error {
	s.plugin.id, s.plugin.route = id, route
	for name, text := range map[string]string{"go.mod": notesGoMod, "plugin.json": notesManifest} {
		if err := s.plugin.write(name, strings.ReplaceAll(text, "PLUGIN", id)); err != nil {
			return err
		}
	}
	return s.plugin.writeSource(strconv.Quote(answer), "")
}

// addSettingRoute adds the route that answers the setting called key.
func (s *developmentScenario) addSettingRoute(route, key string) error {
	return s.plugin.write("setting.go", strings.NewReplacer("ROUTE", route, "SETTING", key).Replace(settingRouteSource))
}

// addTable adds the table of notes and the route that stores and answers them.
func (s *developmentScenario) addTable() error {
	if err := s.plugin.write(firstMigration, migrationStart+createNotes); err != nil {
		return err
	}
	return s.plugin.write("table.go", tableSource)
}

// start runs the command with flags and waits until it said all about the first start of the site.
func (s *developmentScenario) start(flags ...string) error {
	s.filesAtStart = s.plugin.files()
	command, err := startDevCommand(s.program, s.plugin.folder, s.settings, append(flags, "-core", s.coreFolder)...)
	if err != nil {
		return err
	}
	s.command = command
	if err := command.awaitOutput(`Press Ctrl\+C to stop\.|No site runs\.|The site ended by itself`); err != nil {
		return err
	}
	if output := command.output.textSinceChange(); !strings.Contains(output, "Press Ctrl+C to stop.") {
		return fmt.Errorf("the site does not start:\n%s", output)
	}
	return nil
}

// runCommand runs the command.
func (s *developmentScenario) runCommand() error {
	return s.start()
}

// runCommandAgain stops the command and runs it a second time.
func (s *developmentScenario) runCommandAgain() error {
	if err := s.command.interrupt(); err != nil {
		return err
	}
	return s.start()
}

// runCommandAgainWithReset stops the command and runs it a second time with -reset.
func (s *developmentScenario) runCommandAgainWithReset() error {
	if err := s.command.interrupt(); err != nil {
		return err
	}
	return s.start("-reset")
}

// runSecondCommand runs the command a second time while the first still runs.
func (s *developmentScenario) runSecondCommand() error {
	command, err := startDevCommand(s.program, s.plugin.folder, s.settings, "-core", s.coreFolder)
	s.secondCommand = command
	return err
}

// secondCommandFails checks that the second command failed and named the first one's site.
func (s *developmentScenario) secondCommandFails() error {
	code, err := s.secondCommand.awaitEnd()
	if err != nil {
		return err
	}
	if got := s.secondCommand.output.textSinceChange(); code != 1 || !strings.Contains(got, "http://"+s.address) {
		return fmt.Errorf("the second command ended with code %d, printing %q, want 1 and the address %s", code, got,
			s.address)
	}
	return nil
}

// killCommand kills the command.
func (s *developmentScenario) killCommand() error {
	return s.command.kill()
}

// saysActive checks that the command reports the plugin id as active since the last change.
func (s *developmentScenario) saysActive(id string) error {
	return s.command.awaitOutput(regexp.QuoteMeta("The plugin " + id + " is active."))
}

// saysPaused checks that the command reports the plugin id as paused at step for a reason that holds reason.
func (s *developmentScenario) saysPaused(id, step, reason string) error {
	return s.command.awaitOutput(`The plugin ` + id + ` is paused at the step ` + step + `: .*` + regexp.QuoteMeta(reason))
}

// saysErrorPlace checks that the command names the file, the line and the column, and that the site still runs.
func (s *developmentScenario) saysErrorPlace() error {
	return s.command.awaitOutput(`(?s)\nnotes\.go:\d+:\d+: .*The site still runs as it was\.`)
}

// saysOlderDatabase checks that the command names the changed file, the older database and where the replaced one is.
func (s *developmentScenario) saysOlderDatabase() error {
	return s.command.awaitOutput(`(?s)` + regexp.QuoteMeta(secondMigration) + ` changed, so the site is built again\..*` +
		`goes back to the database from before that\. The replaced one is kept as site-replaced-[\d.-]+\.db\.`)
}

// changeGreeting makes the plugin's route answer answer.
func (s *developmentScenario) changeGreeting(answer string) error {
	s.command.output.markChange()
	return s.plugin.writeSource(strconv.Quote(answer), "")
}

// breakBuild makes the plugin's route answer a number, which does not build.
func (s *developmentScenario) breakBuild() error {
	s.command.output.markChange()
	return s.plugin.writeSource("7", "")
}

// breakRegister makes the plugin fail to register with reason.
func (s *developmentScenario) breakRegister(reason string) error {
	return s.plugin.writeSource(`"hello"`, reason)
}

// writeEnvFile writes line into the .env file of the plugin.
func (s *developmentScenario) writeEnvFile(line string) error {
	s.command.output.markChange()
	return s.plugin.write(".env", line+"\n")
}

// startSecondMigration saves the second migration file with its first line and waits until the site ran it.
func (s *developmentScenario) startSecondMigration() error {
	s.command.output.markChange()
	if err := s.plugin.write(secondMigration, migrationStart); err != nil {
		return err
	}
	return s.saysActive(s.plugin.id)
}

// finishSecondMigration makes the second migration file add column.
func (s *developmentScenario) finishSecondMigration(column string) error {
	s.command.output.markChange()
	return s.plugin.write(secondMigration, migrationStart+"ALTER TABLE plugin_notes__notes ADD COLUMN "+column+" TEXT;\n")
}

// pluginURL returns the address of the plugin's route.
func (s *developmentScenario) pluginURL(route string) string {
	return "http://" + s.address + "/api/plugins/" + s.plugin.id + route
}

// routeAnswers waits until the plugin's route answers want.
func (s *developmentScenario) routeAnswers(route, want string) error {
	var got string
	for deadline := time.Now().Add(answerLimit); time.Now().Before(deadline); time.Sleep(lookInterval) {
		response, err := http.Get(s.pluginURL(route))
		if err != nil {
			got = err.Error()
			continue
		}
		body, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		if got = fmt.Sprintf("%d %s", response.StatusCode, body); got == "200 "+want {
			return nil
		}
	}
	return fmt.Errorf("the route %s answers %q, want %q. The command says\n%s", route, got, want,
		s.command.output.textSinceChange())
}

// administratorSignsIn signs in with the demo administrator's email and password.
func (s *developmentScenario) administratorSignsIn() error {
	login := fmt.Sprintf(`{"email": %q, "password": %q}`, seed.AdminEmail, seed.AdminPassword)
	return s.post("http://"+s.address+"/api/auth/login", "application/json", login)
}

// post sends body to url and returns an error unless the answer is 200.
func (s *developmentScenario) post(url, contentType, body string) error {
	response, err := http.Post(url, contentType, strings.NewReader(body))
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		answer, _ := io.ReadAll(response.Body)
		return fmt.Errorf("%s answers %s, want 200: %s", url, response.Status, answer)
	}
	return nil
}

// folderIsUnchanged checks that the plugin's folder holds the files it held before the command started.
func (s *developmentScenario) folderIsUnchanged() error {
	if got := s.plugin.files(); !slices.Equal(got, s.filesAtStart) {
		return fmt.Errorf("the plugin's folder holds %q, want %q", got, s.filesAtStart)
	}
	return nil
}

// siteAnswersPublicPages checks that the home page of the site answers.
func (s *developmentScenario) siteAnswersPublicPages() error {
	response, err := http.Get("http://" + s.address + "/")
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the home page answers %s, want 200", response.Status)
	}
	return nil
}

// saveNote stores a note through the plugin.
func (s *developmentScenario) saveNote(text string) error {
	return s.post(s.pluginURL("/notes"), "text/plain", text)
}

// holdsNote waits until the plugin answers text as its only note.
func (s *developmentScenario) holdsNote(text string) error {
	return s.routeAnswers("/notes", text)
}

// holdsNoNote waits until the plugin answers that it has no note.
func (s *developmentScenario) holdsNoNote() error {
	return s.routeAnswers("/notes", "")
}

// nothingAnswers waits until nothing listens at the site's address.
func (s *developmentScenario) nothingAnswers() error {
	for deadline := time.Now().Add(answerLimit); time.Now().Before(deadline); time.Sleep(lookInterval) {
		connection, err := net.Dial("tcp", s.address)
		if err != nil {
			return nil
		}
		_ = connection.Close()
	}
	return fmt.Errorf("something still answers at %s", s.address)
}
