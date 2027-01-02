// SPDX-License-Identifier: Apache-2.0

package devsite_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"github.com/gopherium/gophenberg/internal/seed"
)

// pluginStarterFeature is the feature that describes gophenberg plugin:create.
const pluginStarterFeature = "../features/features/plugin-starter.feature"

// starterFiles are the files of a new plugin, go.sum written by go mod tidy among them.
var starterFiles = []string{
	".gitignore", "LICENSE", "README.md", "go.mod", "go.sum", "migrations/shared/00001_create_notices.sql",
	"plugin.go", "plugin.json", "plugin_test.go",
}

// starterScenario is the state of a scenario about a new plugin: the folder the author is in and what they ran last.
type starterScenario struct {
	*developmentScenario
	authorFolder string
	createOutput string
	createErr    error
	noticeStatus int
}

func TestPluginStarter(t *testing.T) {
	runProgramFeature(t, pluginStarterFeature, bindPluginStarter)
}

// bindPluginStarter binds the steps of a scenario about gophenberg plugin:create, with a folder of its own.
func bindPluginStarter(t *testing.T, program string, sc *godog.ScenarioContext) {
	s := &starterScenario{developmentScenario: newDevelopmentScenario(t, program, sc), authorFolder: t.TempDir()}
	sc.Step(`^a folder "([^"]*)" that holds only the file "([^"]*)"$`, s.makeFolder)
	sc.Step(`^the author runs gophenberg plugin:create "([^"]*)"$`, s.runCreate)
	sc.Step(`^the author ran gophenberg plugin:create "([^"]*)"$`, s.createPlugin)
	sc.Step(`^the author runs gophenberg dev in the folder "([^"]*)"$`, s.runDevIn)
	sc.Step(`^the folder "([^"]*)" holds the files of a plugin$`, s.holdsPluginFiles)
	sc.Step(`^the folder "([^"]*)" holds the text of Gophenberg's license$`, s.holdsLicense)
	sc.Step(`^the folder "([^"]*)" holds only the file "([^"]*)"$`, s.holdsOnlyFile)
	sc.Step(`^the folder the author is in holds nothing$`, s.holdsNothing)
	sc.Step(`^the tests of the plugin "([^"]*)" pass$`, s.pluginTestsPass)
	sc.Step(`^the command says that the plugin "([^"]*)" is active$`, s.saysActive)
	sc.Step(`^the command fails, saying "([^"]*)"$`, s.createFails)
	sc.Step(`^a visitor reads no notice$`, s.visitorReadsNoNotice)
	sc.Step(`^a visitor reads the notice "([^"]*)"$`, s.visitorReadsNotice)
	sc.Step(`^the editor writes the notice "([^"]*)"$`, s.editorWritesNotice)
	sc.Step(`^a member tries to write the notice "([^"]*)"$`, s.memberTriesNotice)
	sc.Step(`^the notice is rejected with the status (\d+)$`, s.noticeIsRejected)
}

// makeFolder makes the folder name with one file in it.
func (s *starterScenario) makeFolder(name, file string) error {
	folder := filepath.Join(s.authorFolder, name)
	return errors.Join(os.Mkdir(folder, 0o755), os.WriteFile(filepath.Join(folder, file), []byte("bread\n"), 0o644))
}

// runCreate runs gophenberg plugin:create for the plugin id in the author's folder and keeps what it printed.
func (s *starterScenario) runCreate(id string) error {
	cmd := exec.CommandContext(s.t.Context(), s.program, "plugin:create", id)
	cmd.Dir = s.authorFolder
	output, err := cmd.CombinedOutput()
	s.createOutput, s.createErr = string(output), err
	return nil
}

// createPlugin runs gophenberg plugin:create for the plugin id and fails unless it ends well.
func (s *starterScenario) createPlugin(id string) error {
	_ = s.runCreate(id)
	if s.createErr != nil {
		return fmt.Errorf("plugin:create %s: %w, printing\n%s", id, s.createErr, s.createOutput)
	}
	return nil
}

// runDevIn runs gophenberg dev in the folder of the plugin id.
func (s *starterScenario) runDevIn(id string) error {
	s.plugin.id, s.plugin.folder = id, filepath.Join(s.authorFolder, id)
	return s.start()
}

// filesIn returns the slash paths of the files below the author's folder name, in order.
func (s *starterScenario) filesIn(name string) ([]string, error) {
	var files []string
	folder := filepath.Join(s.authorFolder, name)
	err := filepath.WalkDir(folder, func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relativeFile, err := filepath.Rel(folder, file)
		files = append(files, filepath.ToSlash(relativeFile))
		return err
	})
	return files, err
}

// holdsFiles fails unless the author's folder name holds the files want and no other.
func (s *starterScenario) holdsFiles(name string, want []string) error {
	got, err := s.filesIn(name)
	if err != nil || !slices.Equal(got, want) {
		return fmt.Errorf("the folder %s holds %q (%v), want %q. The command printed\n%s", name, got, err, want,
			s.createOutput)
	}
	return nil
}

// holdsPluginFiles fails unless the folder of the plugin id holds the files of a new plugin.
func (s *starterScenario) holdsPluginFiles(id string) error {
	return s.holdsFiles(id, starterFiles)
}

// holdsLicense fails unless the folder of the plugin id holds the text of Gophenberg's license.
func (s *starterScenario) holdsLicense(id string) error {
	want, err := os.ReadFile("../../LICENSE")
	if err != nil {
		return err
	}
	got, err := os.ReadFile(filepath.Join(s.authorFolder, id, "LICENSE"))
	if err != nil || !bytes.Equal(got, want) {
		return fmt.Errorf("the license of %s is %q (%v), want the text of Gophenberg's. The command printed\n%s", id, got,
			err, s.createOutput)
	}
	return nil
}

// holdsOnlyFile fails unless the author's folder name holds file alone.
func (s *starterScenario) holdsOnlyFile(name, file string) error {
	return s.holdsFiles(name, []string{file})
}

// holdsNothing fails unless the folder the author is in is empty.
func (s *starterScenario) holdsNothing() error {
	entries, err := os.ReadDir(s.authorFolder)
	if err != nil || len(entries) != 0 {
		return fmt.Errorf("the author's folder holds %v (%v), want nothing", entries, err)
	}
	return nil
}

// createFails fails unless plugin:create ended with code 1 and an error that holds text.
func (s *starterScenario) createFails(text string) error {
	var exitErr *exec.ExitError
	if !errors.As(s.createErr, &exitErr) || exitErr.ExitCode() != 1 || !strings.Contains(s.createOutput, text) {
		return fmt.Errorf("plugin:create ended with %v, printing %q, want code 1 and %q", s.createErr, s.createOutput, text)
	}
	return nil
}

// pluginTestsPass runs the tests of the plugin id with the SDK and the test kit its go.mod names.
func (s *starterScenario) pluginTestsPass(id string) error {
	cmd := exec.CommandContext(s.t.Context(), "go", "test", "./...")
	cmd.Dir, cmd.Env = filepath.Join(s.authorFolder, id), append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the tests of %s: %w, printing\n%s", id, err, output)
	}
	return nil
}

// clientOf returns a client signed in to the site as the demo account email.
func (s *starterScenario) clientOf(email string) (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Jar: jar, Timeout: answerLimit}
	login := fmt.Sprintf(`{"email": %q, "password": %q}`, email, seed.AdminPassword)
	response, err := client.Post("http://"+s.address+"/api/auth/login", "application/json", strings.NewReader(login))
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("signing %s in answers %s, want 200", email, response.Status)
	}
	return client, nil
}

// writeNotice sends the notice message as the demo account email and keeps the status of the answer.
func (s *starterScenario) writeNotice(email, message string) error {
	client, err := s.clientOf(email)
	if err != nil {
		return err
	}
	body := fmt.Sprintf(`{"message": %q}`, message)
	response, err := client.Post(s.pluginURL("/notices/new"), "application/json", strings.NewReader(body))
	if err != nil {
		return err
	}
	s.noticeStatus = response.StatusCode
	return response.Body.Close()
}

// editorWritesNotice writes the notice message as the demo editor and fails unless the plugin stored it.
func (s *starterScenario) editorWritesNotice(message string) error {
	if err := s.writeNotice(seed.EditorEmail, message); err != nil {
		return err
	}
	return s.checkNoticeStatus(http.StatusCreated)
}

// memberTriesNotice sends the notice message as the demo member.
func (s *starterScenario) memberTriesNotice(message string) error {
	return s.writeNotice(seed.MemberEmail, message)
}

// noticeIsRejected fails unless the last notice was answered with status.
func (s *starterScenario) noticeIsRejected(status int) error {
	return s.checkNoticeStatus(status)
}

// checkNoticeStatus fails unless the last notice was answered with want.
func (s *starterScenario) checkNoticeStatus(want int) error {
	if s.noticeStatus != want {
		return fmt.Errorf("the notice was answered with the status %d, want %d", s.noticeStatus, want)
	}
	return nil
}

// visitorReadsNoNotice fails unless a visitor reads an empty list.
func (s *starterScenario) visitorReadsNoNotice() error {
	return s.visitorReads()
}

// visitorReadsNotice fails unless a visitor reads the notice message alone.
func (s *starterScenario) visitorReadsNotice(message string) error {
	return s.visitorReads(message)
}

// visitorReads fails unless the notices a visitor reads, with no login, are want.
func (s *starterScenario) visitorReads(want ...string) error {
	response, err := http.Get(s.pluginURL("/notices"))
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	var notices []struct{ Message string }
	if err := json.Unmarshal(body, &notices); err != nil {
		return fmt.Errorf("the notices answer %s and %q: %w", response.Status, body, err)
	}
	var messages []string
	for _, notice := range notices {
		messages = append(messages, notice.Message)
	}
	if !slices.Equal(messages, want) {
		return fmt.Errorf("a visitor reads the notices %q, want %q", messages, want)
	}
	return nil
}
