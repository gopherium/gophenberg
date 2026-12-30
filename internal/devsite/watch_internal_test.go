// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// failingNotesSource is the source of the plugin notes that does not register.
var failingNotesSource = strings.NewReplacer("import ", "import \"errors\"\nimport ", "return notes{deps: deps}, nil",
	`return nil, errors.New("the key is missing")`, "ANSWER", `"hello"`).Replace(notesSource)

// savingSource is a second file of the plugin notes, which saves notes.go with another answer while the site is built.
const savingSource = `package notes

import (
	"os"
	"strings"
)

func init() {
	text, _ := os.ReadFile("FILE")
	if os.Args[1] == "version" && !strings.Contains(string(text), "good morning") {
		_ = os.WriteFile("FILE", []byte(strings.Replace(string(text), "hello", "good morning", 1)), 0o644)
	}
}
`

// helperSource is a file of the plugin notes, whose startHelper starts a program with a process group if HASGROUP.
const helperSource = `package notes

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func startHelper() string {
	helper := exec.Command("sleep", "600")
	helper.Stdout, helper.SysProcAttr = os.Stdout, &syscall.SysProcAttr{Setpgid: HASGROUP}
	if err := helper.Start(); err != nil {
		return err.Error()
	}
	return fmt.Sprint("with helper ", helper.Process.Pid)
}
`

func TestAChangedFileIsBuiltAndStartedAgain(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	run := startRun(t, notesConfig(t, folder))
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"good morning"`)})

	run.awaitText(t, &run.stderr, "notes answers good morning\n", 1)
	run.awaitText(t, &run.stdout, "The plugin notes is active.", 2)
	if got := run.stdout.String(); !strings.Contains(got, "\nnotes.go changed, so the site is built again.\n"+
		"The site runs again at http://") || strings.Count(got, "Sign in as") != 1 {
		t.Errorf("the command says %q, want the change in two short lines", got)
	}
}

func TestAFileSavedDuringABuildIsBuiltBeforeTheSiteStarts(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"saving.go": strings.ReplaceAll(savingSource, "FILE", filepath.Join(folder, "notes.go")),
	})
	run := startRun(t, notesConfig(t, folder))

	run.awaitFirstStart(t)

	if got := run.stderr.String(); strings.Contains(got, "notes answers hello") ||
		!strings.Contains(got, "notes answers good morning") {
		t.Errorf("the log says %q, want a site of the saved file alone", got)
	}
}

func TestAChangeThatDoesNotBuildLeavesTheSiteRunning(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	run := startRun(t, notesConfig(t, folder))
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith("7")})

	run.awaitText(t, &run.stderr, "The site still runs as it was. Save a file of the plugin to try again.\n", 1)
	if got := run.stderr.String(); !strings.Contains(got, "\nnotes.go:18:9: ") ||
		strings.Contains(got, "building the site: signal") {
		t.Errorf("the errors are %q, want the line and the column in notes.go", got)
	}
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"good morning"`)})
	run.awaitText(t, &run.stderr, "notes answers good morning\n", 1)
}

func TestAPluginThatDoesNotBuildAtFirstWaitsForTheNextSave(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith("7")})
	run := startRun(t, notesConfig(t, folder))
	run.awaitText(t, &run.stderr, "No site runs. Save a file of the plugin to try again.\n", 1)

	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"hello"`)})

	run.awaitFirstStart(t)
}

func TestAManifestThatBecomesWrongLeavesTheSiteRunning(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	run := startRun(t, notesConfig(t, folder))
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{manifestName: `{"id": "notes", "backend": "example.com/notes"}`})

	run.awaitText(t, &run.stderr, "plugin.json: name is required\nThe site still runs as it was.", 1)
}

func TestAnSDKThatBecomesTooNewLeavesTheSiteRunning(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	run := startRun(t, releaseConfig(t, folder))
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{goModName: strings.Replace(notesGoMod, "sdk v0.7.0", "sdk v0.8.0", 1)})

	run.awaitText(t, &run.stderr, "the plugin needs the SDK v0.8.0, and Gophenberg 0.22.0 holds v0.7.0.", 1)
	run.awaitText(t, &run.stderr, "The site still runs as it was.", 1)
}

func TestAnIDThatChangedNeedsANewStart(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	run := startRun(t, notesConfig(t, folder))
	run.awaitFirstStart(t)

	writeFiles(t, folder, map[string]string{manifestName: strings.Replace(notesManifest, "notes", "memos", 1)})

	run.awaitText(t, &run.stderr,
		"plugin.json: the id changed from notes to memos, so stop the command and start it again\n", 1)
}

func TestAPartTheSiteLeavesOutIsNamedOnceWhenItAppears(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	run := startRun(t, notesConfig(t, folder))
	run.awaitFirstStart(t)
	writeFiles(t, folder, map[string]string{goModName: notesGoMod + "\nreplace example.com/lib => ../lib\n"})
	run.awaitText(t, &run.stdout, "The plugin notes is active.", 2)

	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"good morning"`)})

	run.awaitText(t, &run.stdout, "The plugin notes is active.", 3)
	if got := run.stdout.String(); strings.Count(got, "The replace lines of go.mod are not used") != 1 {
		t.Errorf("the command says %q, want one line on the replace lines", got)
	}
}

func TestAPausedPluginIsNamedWithTheStepAndTheReason(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{"notes.go": failingNotesSource})

	run := startRun(t, notesConfig(t, folder))

	run.awaitText(t, &run.stdout, "The plugin notes is paused at the step register: the key is missing\n", 1)
	if got := run.stdout.String(); strings.Contains(got, "is active") || strings.Contains(got, "-reset") {
		t.Errorf("the command says %q, want the pause alone", got)
	}
}

func TestASettingInTheEnvFileReachesThePluginAtTheNextStart(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"notes.go": notesSourceWith(`n.deps.Setting("GOPHENBERG_PLUGIN_NOTES__TITLE")`),
		".env":     "GOPHENBERG_PLUGIN_NOTES__TITLE=Notes\n",
	})
	run := startRun(t, notesConfig(t, folder))
	run.awaitText(t, &run.stderr, "notes answers Notes\n", 1)

	writeFiles(t, folder, map[string]string{".env": "GOPHENBERG_PLUGIN_NOTES__TITLE=My notes\n"})

	run.awaitText(t, &run.stderr, "notes answers My notes\n", 1)
	writeFiles(t, folder, map[string]string{".env": "GOPHENBERG_PLUGIN_NOTES__TITLE='My"})
	run.awaitText(t, &run.stderr, ".env: ", 1)
}

func TestASiteThatEndsByItselfWaitsForTheNextSave(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]string{"a": "exit status 0", "four": "exit status 3"} {
		folder := notesPlugin(t, notesGoMod).folder
		writeFiles(t, folder, map[string]string{".env": "GOPHENBERG_PLUGIN_NOTES__END=" + value + "\n"})
		run := startRun(t, notesConfig(t, folder))
		run.awaitText(t, &run.stderr, "The site ended by itself: "+want+". Save a file of the plugin to start it again.\n", 1)

		writeFiles(t, folder, map[string]string{".env": ""})

		run.awaitText(t, &run.stdout, "The plugin notes is active.", 1)
	}
}

func TestASiteThatDoesNotAnswerIsReported(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith("func() string { select {} }()")})
	cfg := notesConfig(t, folder)
	cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_START_NOTICE=2s")
	run := startRun(t, cfg)

	run.awaitText(t, &run.stderr,
		"The site does not answer yet. Does the plugin's Start return? Run a loop in a goroutine.\n", 1)

	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"hello"`)})
	run.awaitFirstStart(t)
}

func TestNoNoticeComesOnceASiteAnsweredOrStopped(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(r *runner){
		"it answered": func(r *runner) { r.handleStart(t.Context(), startReport{}) },
		"it stopped":  func(r *runner) { r.stopSite() },
	} {
		r := &runner{cfg: Config{Stdout: io.Discard}, process: &siteProcess{}, startNoticeTimer: time.After(time.Hour)}

		end(r)

		if r.startNoticeTimer != nil {
			t.Errorf("the notice that the site does not answer still comes after %s", name)
		}
	}
}

func TestOnlyAStartAfterTheMigrationsMakesTheCopyOutdated(t *testing.T) {
	t.Parallel()

	for step, want := range map[string]bool{
		"": true, "start": true, "register": false, "types": false, "routes": false, "migrate": false,
	} {
		report := startReport{pausedStep: step}
		for name, end := range map[string]func(r *runner){
			"a report that was read":            func(r *runner) { r.handleStart(t.Context(), report) },
			"a report that came during a build": func(r *runner) { r.stopSite() },
		} {
			r := &runner{cfg: Config{Stdout: io.Discard}, process: &siteProcess{startReports: make(chan startReport, 1)}}
			r.process.startReports <- report

			end(r)

			if got := r.database.isCopyOutdated; got != want {
				t.Errorf("isCopyOutdated after %s with a pause at the step %q = %t, want %t", name, step, got, want)
			}
		}
	}
}

func TestACopyStaysOutdatedWhenALaterStartIsPausedEarlier(t *testing.T) {
	t.Parallel()

	r := &runner{cfg: Config{Stdout: io.Discard}, process: &siteProcess{}}
	r.handleStart(t.Context(), startReport{})

	r.handleStart(t.Context(), startReport{pausedStep: "register"})

	if !r.database.isCopyOutdated {
		t.Error("isCopyOutdated after a good start and a pause at the step register = false, want true")
	}
}

func TestASiteThatHadToBeKilledIsReported(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{".env": "GOPHENBERG_PLUGIN_NOTES__HANG=yes\n"})
	cfg := notesConfig(t, folder)
	cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_STOP_GRACE=10ms")
	run := startRun(t, cfg)
	run.awaitFirstStart(t)

	run.stop(t)

	want := "The site did not stop within 50ms, so it was killed. Do Start and Stop of the plugin return? " +
		"GOPHENBERG_DEV_STOP_GRACE gives them more time.\n"
	if got := run.stderr.String(); !strings.HasSuffix(got, want) {
		t.Errorf("the errors are %q, want them to end with %q", got, want)
	}
}

// helperPID returns the number of the process that startHelper of helperSource started, ending it with the test.
func (r *commandRun) helperPID(t *testing.T) int {
	t.Helper()

	r.awaitText(t, &r.stderr, "notes answers with helper ", 1)
	_, text, _ := strings.Cut(r.stderr.String(), "notes answers with helper ")
	pid, err := strconv.Atoi(strings.Fields(text)[0])
	if err != nil {
		t.Fatalf("reading the number of the helper from %q: %v", text, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

func TestAHelperThatOutlivesTheSiteHoldsNothingUp(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"helper.go": strings.Replace(helperSource, "HASGROUP", "true", 1), "notes.go": notesSourceWith("startHelper()"),
	})
	cfg := notesConfig(t, folder)
	cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_STOP_GRACE=10ms")
	run := startRun(t, cfg)
	run.helperPID(t)
	run.awaitFirstStart(t)

	run.stop(t)
}

func TestASiteThatEndsByItselfLeavesNoHelperBehind(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"helper.go": strings.Replace(helperSource, "HASGROUP", "false", 1), "notes.go": notesSourceWith("startHelper()"),
		".env": "GOPHENBERG_PLUGIN_NOTES__END=four\n",
	})
	cfg := notesConfig(t, folder)
	cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_STOP_GRACE=10ms")
	run := startRun(t, cfg)
	pid := run.helperPID(t)

	run.awaitText(t, &run.stderr, "The site ended by itself: exit status 3.", 1)

	awaitGone(t, pid)
}

func TestAPackageThatWaitsWhenItIsLoadedIsReported(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"waiting.go": "package notes\n\nimport \"time\"\n\nfunc init() { time.Sleep(time.Hour) }\n",
	})
	cfg := notesConfig(t, folder)
	cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_START_NOTICE=2s")
	run := startRun(t, cfg)

	run.awaitText(t, &run.stderr, "the new program of the site does not end within 2s. Does a package variable or an "+
		"init function of the plugin wait for something?\nNo site runs. Save a file of the plugin to try again.\n", 1)

	removeFile(t, folder, "waiting.go")
	run.awaitFirstStart(t)
}

func TestARunThatIsStoppedWhileItBuildsSaysNothingMore(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith(`"good morning"`)})
	run.awaitText(t, &run.stdout, "so the site is built again.\n", 1)

	run.stop(t)

	if got := run.stderr.String(); strings.Contains(got, "try again") {
		t.Errorf("the errors are %q, want none about a build that was stopped", got)
	}
	unlock, err := site{folder: siteFolder(t, cfg)}.lock("localhost:8081", syscall.Flock)
	if err != nil {
		t.Fatalf("lock() after the command ended = %v, want the lock", err)
	}
	unlock()
}
