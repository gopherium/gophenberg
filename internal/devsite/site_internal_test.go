// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gopherium/framework/pluginkit/wire"
)

// notesPluginIn returns the plugin notes in folder, with its id alone.
func notesPluginIn(folder string) plugin {
	return plugin{folder: folder, manifest: wire.Manifest{ID: "notes"}}
}

// newSite returns a site in a new folder.
func newSite(t *testing.T) site {
	t.Helper()

	s := siteOf(notesPluginIn("/home/maria/notes"), realPath(t.TempDir()))
	if err := s.prepareFolders(adminFiles(t)); err != nil {
		t.Fatalf("preparing the folders of the site: %v", err)
	}
	return s
}

func TestTwoFoldersOfTheSamePluginHaveSitesOfTheirOwn(t *testing.T) {
	t.Parallel()

	firstSite := siteOf(notesPluginIn("/home/maria/notes"), "/sites")
	secondSite := siteOf(notesPluginIn("/home/maria/copy"), "/sites")

	if firstSite.folder == secondSite.folder {
		t.Errorf("both plugins have the site %s, want one each", firstSite.folder)
	}
	if !strings.HasPrefix(firstSite.folder, "/sites/notes-") || len(firstSite.folder) != len("/sites/notes-12345678") {
		t.Errorf("the site is in %s, want the id and eight digits in /sites", firstSite.folder)
	}
	if sameSite := siteOf(notesPluginIn("/home/maria/notes"), "/sites"); sameSite != firstSite {
		t.Errorf("the site of the same folder is in %s, want %s again", sameSite.folder, firstSite.folder)
	}
}

func TestPreparedFoldersHoldTheAdminOfTheProgramAlone(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	writeFiles(t, s.folder, map[string]string{"admin/assets/old.js": "", "tmp/go-build123/a.o": ""})

	if err := s.prepareFolders(adminFiles(t)); err != nil {
		t.Fatalf("prepareFolders() = %v, want the folders", err)
	}

	if text, err := os.ReadFile(s.path(adminFolderName, "assets", "admin.js")); string(text) != "script" {
		t.Errorf("the admin's script holds %q, %v, want that of the program", text, err)
	}
	for _, name := range []string{"admin/assets/old.js", "tmp/go-build123"} {
		if _, err := os.Stat(s.path(name)); err == nil {
			t.Errorf("%s of the last run is still there, want it gone", name)
		}
	}
}

func TestOneSiteRunsOnceAtATime(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	unlock, err := s.lock("localhost:8081", syscall.Flock)
	if err != nil {
		t.Fatalf("lock() = %v, want the lock", err)
	}

	_, err = s.lock("localhost:8082", syscall.Flock)

	want := "a site of this plugin runs at http://localhost:8081 already, so stop that command first"
	if err == nil || err.Error() != want {
		t.Errorf("a second lock() = %v, want %q", err, want)
	}
	unlock()
	unlockAgain, err := s.lock("localhost:9", syscall.Flock)
	if err != nil {
		t.Fatalf("lock() after the first run ended = %v, want the lock", err)
	}
	defer unlockAgain()
	if text, _ := os.ReadFile(s.path(lockName)); string(text) != "localhost:9" {
		t.Errorf("the lock holds %q, want the address of the last run alone", text)
	}
}

func TestAnUnlockedSiteIsFreeWhileACopyOfItsFileIsOpen(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	var fdCopy int
	unlock, err := s.lock("localhost:8081", func(fd, how int) error {
		if how&syscall.LOCK_EX != 0 {
			fdCopy, _ = syscall.Dup(fd)
		}
		return syscall.Flock(fd, how)
	})
	if err != nil {
		t.Fatalf("lock() = %v, want the lock", err)
	}
	defer func() { _ = syscall.Close(fdCopy) }()

	unlock()

	unlockAgain, err := s.lock("localhost:8081", syscall.Flock)
	if err != nil {
		t.Fatalf("lock() after the unlock = %v, want the lock", err)
	}
	unlockAgain()
}

func TestALockThatFailsForAnotherReasonSaysWhy(t *testing.T) {
	t.Parallel()

	_, err := newSite(t).lock("localhost:8081", func(int, int) error { return syscall.ENOLCK })
	if !errors.Is(err, syscall.ENOLCK) {
		t.Errorf("lock() = %v, want the reason", err)
	}
	siteWithLockFolder := newSite(t)
	writeFiles(t, siteWithLockFolder.folder, map[string]string{lockName + "/file": ""})
	if _, err := siteWithLockFolder.lock("localhost:8081", syscall.Flock); err == nil {
		t.Error("lock() with a folder in place of the file = nil, want an error")
	}
	sitesFolder := t.TempDir()
	writeFiles(t, sitesFolder, map[string]string{"sites": "a file"})
	siteInsideFile := siteOf(notesPluginIn("/home/maria/notes"), filepath.Join(sitesFolder, "sites"))
	if _, err := siteInsideFile.lock("localhost:8081", syscall.Flock); err == nil {
		t.Error("lock() of a site inside a file = nil, want an error")
	}
}

func TestASiteIsSeededByTheProgramOnAnEmptyDatabase(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	program := writeScript(t, `echo "$@" >> "$DATABASE"`)
	environ := []string{"DATABASE=" + s.path(databaseName)}

	for run := range 2 {
		if isSeeded := s.isSeeded(); isSeeded != (run > 0) {
			t.Errorf("isSeeded() before run %d = %t, want it only after the first", run, isSeeded)
		}
		if err := s.seed(t.Context(), program, environ); err != nil {
			t.Errorf("seed() in run %d = %v, want none", run, err)
		}
		if got := databaseText(t, s.folder, databaseName); got != "seed -yes\n" {
			t.Errorf("the database holds %q after run %d, want that of one seed -yes", got, run)
		}
	}
}

func TestASiteWhoseSeedFailedIsSeededFromTheStartTheNextTime(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	writeFiles(t, s.folder, map[string]string{seededMarkerName: "", "site.db-wal": "a post", "data/media/a.png": ""})
	environ := []string{"DATABASE=" + s.path(databaseName)}
	failingProgram := writeScript(t, `echo half >> "$DATABASE"`, "echo no room left", "exit 1")

	err := s.seed(t.Context(), failingProgram, environ)

	if err == nil || !strings.Contains(err.Error(), "filling the new site: exit status 1\nno room left") {
		t.Errorf("seed() = %v, want what the program said", err)
	}
	if s.isSeeded() {
		t.Error("isSeeded() after a seed that failed = true, want false")
	}
	for _, name := range []string{"site.db-wal", dataFolderName} {
		if _, err := os.Stat(s.path(name)); err == nil {
			t.Errorf("%s from before the seed is still there, want it gone", name)
		}
	}
	if err := s.seed(t.Context(), writeScript(t, `echo whole >> "$DATABASE"`), environ); err != nil {
		t.Errorf("the next seed() = %v, want none", err)
	}
	if got := databaseText(t, s.folder, databaseName); got != "whole\n" {
		t.Errorf("the database holds %q, want nothing of the run that failed", got)
	}
}

func TestASiteWithoutAFolderCannotBeSeeded(t *testing.T) {
	t.Parallel()

	s := siteOf(notesPluginIn("/home/maria/notes"), t.TempDir())

	if err := s.seed(t.Context(), writeScript(t, "exit 0"), nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("seed() = %v, want that the folder is missing", err)
	}
}

func TestTheProgramsOfASiteRunInItsFolderAwayFromThePluginsEnvFile(t *testing.T) {
	t.Parallel()

	s := newSite(t)

	if got := s.command(t.Context(), nil, "program", "serve").Dir; got != s.folder {
		t.Errorf("the program runs in %q, want %q", got, s.folder)
	}
}

func TestResetLeavesNothingTheAuthorTyped(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	writeFiles(t, s.folder, map[string]string{
		"site.db": "", "site.db-wal": "", "site-copy.db": "", "site-next.db": "", "site-replaced-20260304-100000.000.db": "",
		"data/media/a.png": "", "seeded": "", "gophenberg": "the program",
	})

	if err := s.reset(); err != nil {
		t.Fatalf("reset() = %v, want a new site", err)
	}

	entries, err := os.ReadDir(s.folder)
	if err != nil {
		t.Fatalf("reading the site's folder: %v", err)
	}
	for _, entry := range entries {
		if !slices.Contains([]string{"admin", "gophenberg", "tmp"}, entry.Name()) {
			t.Errorf("%s is still there after a reset", entry.Name())
		}
	}
}

func TestASiteReadsItsFoldersAndShortStopTimesFromItsSettings(t *testing.T) {
	t.Parallel()

	s := newSite(t)

	got := s.settings(options{address: "localhost:8082", stopGrace: 300 * time.Millisecond})

	for name, want := range map[string]string{
		"GOPHENBERG_DATABASE_URL": "sqlite:" + s.path("site.db"), "GOPHENBERG_DATA_DIR": s.path("data"),
		"GOPHENBERG_WEB_DIR": s.path("admin"), "GOPHENBERG_ADDR": "localhost:8082", "GOPHENBERG_UPDATE_CHECKS": "false",
		"GOPHENBERG_SQLITE_BACKUP_INTERVAL": "0", "GOPHENBERG_SHUTDOWN_GRACE": "300ms",
		"GOPHENBERG_SHUTDOWN_CANCEL_GRACE": "300ms", "GOPHENBERG_SHUTDOWN_STOP_GRACE": "300ms",
		"GOPHENBERG_CRON_STOP_GRACE": "300ms", "GOPHENBERG_DEV_STOP_LIMIT": "1.5s",
	} {
		if got[name] != want {
			t.Errorf("the site is started with %s=%q, want %q", name, got[name], want)
		}
	}
}

// runnerOf returns the runner of the site s that writes what a build says to output.
func runnerOf(s site, output io.Writer) *runner {
	o := options{startNotice: answerLimit, stopGrace: 20 * time.Millisecond}
	return &runner{cfg: Config{Stderr: output}, options: o, site: s}
}

// build builds the site of the plugin in folder on the stand-in core, returning its output and its error.
func build(ctx context.Context, t *testing.T, s site, folder string) (string, error) {
	t.Helper()

	source, err := coreIn(standInCore(t), "")
	if err != nil {
		t.Fatalf("reading the stand-in core: %v", err)
	}
	p, err := readPlugin(folder)
	if err != nil {
		t.Fatalf("reading the plugin: %v", err)
	}
	if err := writeModule(s.path(moduleFolderName), source, p); err != nil {
		t.Fatalf("writing the module of the site: %v", err)
	}
	var output outputBuffer
	err = runnerOf(s, &output).buildSite(ctx, p, offlineEnviron())
	return output.String(), err
}

func TestABuiltSiteHoldsThePlugin(t *testing.T) {
	t.Parallel()

	s := newSite(t)

	if output, err := build(t.Context(), t, s, notesPlugin(t, notesGoMod).folder); err != nil {
		t.Fatalf("build() = %v, saying %s", err, output)
	}

	command := groupCommand(t.Context(), s.path(programName), "serve")
	command.Env = []string{"GOPHENBERG_ADDR=localhost:8082"}
	var output outputBuffer
	process, err := startSite(command, "notes", options{address: "localhost:8082"}, &output)
	if err != nil {
		t.Fatalf("starting the site: %v", err)
	}
	nextValue(t, process.startReports, "report of the start")
	process.stop(answerLimit)
	for _, want := range []string{"feed answers the feed\n", "notes answers hello\n"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("the site says %q, want %q", output.String(), want)
		}
	}
}

func TestAFailedBuildNamesTheFileAsTheAuthorKnowsIt(t *testing.T) {
	t.Parallel()

	folder := realPath(notesPlugin(t, notesGoMod).folder)
	writeFiles(t, folder, map[string]string{"notes.go": notesSourceWith("7")})
	deepSite := site{folder: filepath.Join(realPath(t.TempDir()), strings.Repeat("d/", 60))}
	if err := deepSite.prepareFolders(adminFiles(t)); err != nil {
		t.Fatalf("preparing the folders of the deep site: %v", err)
	}

	for _, s := range []site{newSite(t), deepSite} {
		output, err := build(t.Context(), t, s, folder)

		if err == nil || !strings.Contains(output, "\nnotes.go:18:9: ") {
			t.Errorf("build() in %s = %v, saying %q, want the line and the column in notes.go", s.folder, err, output)
		}
	}
}

func TestASiteEndsAfterItsInputWithAllItStarted(t *testing.T) {
	t.Parallel()

	s, folder := newSite(t), notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"helper.go": strings.Replace(helperSource, "HASGROUP", "false", 1), "notes.go": notesSourceWith("startHelper()"),
	})
	if output, err := build(t.Context(), t, s, folder); err != nil {
		t.Fatalf("build() = %v, saying %s", err, output)
	}
	for _, hang := range []string{"", "yes"} {
		command := groupCommand(t.Context(), s.path(programName), "serve")
		command.Env = []string{
			"GOPHENBERG_ADDR=localhost:8082", "GOPHENBERG_PLUGIN_NOTES__HANG=" + hang, "GOPHENBERG_DEV_STOP_LIMIT=20ms",
			"PATH=" + os.Getenv("PATH"),
		}
		run := &commandRun{}
		process, err := startSite(command, "notes", options{address: "localhost:8082"}, &run.stderr)
		if err != nil {
			t.Fatalf("starting the site: %v", err)
		}
		t.Cleanup(func() { _ = killGroup(process.command) })
		nextValue(t, process.startReports, "report of the start")

		if err := process.input.Close(); err != nil {
			t.Fatalf("closing the input of the site: %v", err)
		}

		awaitGone(t, run.helperPID(t))
		nextValue(t, process.done, "end of the site")
	}
}

func TestASiteWhoseOutputNobodyReadsStopsInOrder(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	if output, err := build(t.Context(), t, s, notesPlugin(t, notesGoMod).folder); err != nil {
		t.Fatalf("build() = %v, saying %s", err, output)
	}
	ctx, cancel := context.WithTimeout(t.Context(), answerLimit)
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, s.path(programName), "serve")
	command.Env = []string{"GOPHENBERG_ADDR=localhost:8082"}
	input, inputErr := command.StdinPipe()
	output, outputErr := command.StdoutPipe()
	if err := errors.Join(inputErr, outputErr, command.Start()); err != nil {
		t.Fatalf("starting the site: %v", err)
	}
	lines := bufio.NewScanner(output)
	for lines.Scan() && !listeningPattern("localhost:8082").MatchString(lines.Text()) {
	}
	if err := errors.Join(lines.Err(), output.Close()); err != nil {
		t.Fatalf("closing the output of the site: %v", err)
	}

	if err := input.Close(); err != nil {
		t.Fatalf("closing the input of the site: %v", err)
	}

	if err := command.Wait(); err != nil {
		t.Errorf("the site ended with %v, want it to stop in order", err)
	}
}

func TestAHelperStartedWhileThePluginIsLoadedHoldsNoBuildUp(t *testing.T) {
	t.Parallel()

	for hasGroup, isLeftRunning := range map[string]bool{"false": false, "true": true} {
		s, folder, helperFolder := newSite(t), notesPlugin(t, notesGoMod).folder, t.TempDir()
		writeFiles(t, folder, map[string]string{
			"helper.go": strings.Replace(helperSource, "HASGROUP", hasGroup, 1),
			"init.go": "package notes\n\nimport \"os\"\n\nfunc init() { _ = os.WriteFile(" +
				strconv.Quote(filepath.Join(helperFolder, "helper.txt")) + ", []byte(startHelper()), 0o600) }\n",
		})

		output, err := build(t.Context(), t, s, folder)

		if err != nil {
			t.Fatalf("build() = %v, saying %s", err, output)
		}
		pid, err := strconv.Atoi(strings.TrimPrefix(databaseText(t, helperFolder, "helper.txt"), "with helper "))
		if err != nil {
			t.Fatalf("reading the number of the helper: %v", err)
		}
		if isLeftRunning {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		awaitGone(t, pid)
	}
}

func TestABuildThatLeavesNoProgramIsAnError(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	writeFiles(t, s.folder, map[string]string{programName + "/file": ""})

	output, err := build(t.Context(), t, s, notesPlugin(t, notesGoMod).folder)

	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("build() over a folder = %v, saying %q, want that a folder is no program", err, output)
	}
}

func TestAProgramThatDiesAtOnceIsNoSite(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	writeFiles(t, folder, map[string]string{
		"init.go": "package notes\n\nimport \"os\"\n\nfunc init() {\n\tprint(\"no key\")\n\tos.Exit(1)\n}\n",
	})

	output, err := build(t.Context(), t, newSite(t), folder)

	if err == nil || !strings.HasSuffix(output, "no key\n") {
		t.Errorf("build() = %v, saying %q, want why the program dies", err, output)
	}
}

func TestABuildEndsWithItsContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	if _, err := build(ctx, t, newSite(t), notesPlugin(t, notesGoMod).folder); err == nil {
		t.Error("build() under a context that ended = nil, want an error")
	}
}

func TestAReleaseIsDownloadedAndBuiltFrom(t *testing.T) {
	t.Parallel()

	s := newSite(t)
	environ := publishedEnviron(t)

	source, err := downloadCore(t.Context(), s.toolchain(environ), s.folder, standInRelease)

	if err != nil {
		t.Fatalf("downloadCore() = %v, want the release", err)
	}
	p := notesPlugin(t, notesGoMod+"\nrequire github.com/gopherium/gophenberg v0.99.0\n")
	if err := writeModule(s.path(moduleFolderName), source, p); err != nil {
		t.Fatalf("writing the module of the site: %v", err)
	}
	var output outputBuffer
	if err := runnerOf(s, &output).buildSite(t.Context(), p, environ); err != nil {
		t.Errorf("buildSite() from the release = %v, saying %s", err, output.String())
	}
}

func TestAReleaseThatCannotBeDownloadedSaysWhy(t *testing.T) {
	t.Parallel()

	s := newSite(t)

	_, err := downloadCore(t.Context(), s.toolchain(offlineEnviron()), s.folder, "0.0.0-none")

	if err == nil || !strings.Contains(err.Error(), "downloading the source of Gophenberg 0.0.0-none: ") ||
		!strings.Contains(err.Error(), "GOPROXY=off") {
		t.Errorf("downloadCore() = %v, want the release and the reason", err)
	}
	environ := append(offlineEnviron(), "GOFLAGS=-foo")
	if _, err := downloadCore(t.Context(), s.toolchain(environ), s.folder, standInRelease); err == nil ||
		!strings.Contains(err.Error(), "unknown flag -foo") {
		t.Errorf("downloadCore() with a wrong flag of Go = %v, want what Go says", err)
	}
}
