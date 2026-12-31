// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/version"
)

// commandRun is one run of the command that a test watches.
type commandRun struct {
	stdout outputBuffer
	stderr outputBuffer
	cancel context.CancelFunc
	result chan error
}

// startRun starts Run with cfg in the background and ends it with the test.
func startRun(t *testing.T, cfg Config) *commandRun {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	run := &commandRun{cancel: cancel, result: make(chan error, 1)}
	cfg.Stdout, cfg.Stderr = &run.stdout, &run.stderr
	done := make(chan struct{})
	go func() {
		defer close(done)
		run.result <- Run(ctx, cfg)
	}()
	t.Cleanup(func() {
		cancel()
		nextValue(t, done, "end of the command")
	})
	return run
}

// awaitText waits until output holds text count times, failing the test when the command ends or time runs out first.
func (r *commandRun) awaitText(t *testing.T, output *outputBuffer, text string, count int) {
	t.Helper()

	limit := time.After(answerLimit)
	for strings.Count(output.String(), text) < count {
		select {
		case err := <-r.result:
			t.Fatalf("Run() = %v before it said %q", err, text)
		case <-limit:
			t.Fatalf("the command does not say %q %d times. Its output:\n%s\nIts errors:\n%s", text, count, r.stdout.String(),
				r.stderr.String())
		case <-time.After(time.Millisecond):
		}
	}
}

// awaitFirstStart waits until the command said all about the first start of the site.
func (r *commandRun) awaitFirstStart(t *testing.T) {
	t.Helper()

	r.awaitText(t, &r.stdout, "Press Ctrl+C to stop.\n", 1)
}

// stop ends the command as Ctrl+C does, failing the test on an error.
func (r *commandRun) stop(t *testing.T) {
	t.Helper()

	r.cancel()
	if err := nextValue(t, r.result, "end of the command"); err != nil {
		t.Fatalf("Run() = %v after its context ended, want none", err)
	}
}

// freeAddress returns an address on this computer nothing listens at.
func freeAddress(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("finding a free address: %v", err)
	}
	_ = listener.Close()
	address := listener.Addr().String()
	for {
		connection, err := net.Dial("tcp", address)
		if err != nil {
			return address
		}
		_ = connection.Close()
	}
}

// relativePath returns the path that leads from the folder the tests run in to folder.
func relativePath(t *testing.T, folder string) string {
	t.Helper()

	currentFolder, err := os.Getwd()
	if err != nil {
		t.Fatalf("reading the current folder: %v", err)
	}
	relativeFolder, err := filepath.Rel(currentFolder, folder)
	if err != nil {
		t.Fatalf("finding the way to %s: %v", folder, err)
	}
	return relativeFolder
}

// notesConfig returns the Config of a run on the plugin in folder with the stand-in core.
func notesConfig(t *testing.T, folder string) Config {
	t.Helper()

	return Config{
		Folder: folder, CoreFolder: relativePath(t, standInCore(t)), Program: writeScript(t, "exit 0"),
		RecordedVersion: standInVersion, Admin: adminFiles(t),
		Environ: append(offlineEnviron(), "GOPHENBERG_DEV_DIR="+realPath(t.TempDir()), "GOPHENBERG_ADDR="+freeAddress(t),
			"GOPHENBERG_DEV_WATCH_INTERVAL=5ms"),
		Stdout: &outputBuffer{}, Stderr: &outputBuffer{},
	}
}

// runError returns the error of a run with cfg, none when it still runs after the time a test waits for an answer.
func runError(t *testing.T, cfg Config) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), answerLimit)
	defer cancel()
	return Run(ctx, cfg)
}

// releaseConfig returns the Config of a run on the plugin in folder with the stand-in core as a release.
func releaseConfig(t *testing.T, folder string) Config {
	t.Helper()

	cfg := notesConfig(t, folder)
	cfg.CoreFolder, cfg.Release = "", standInRelease
	cfg.Environ = append(publishedEnviron(t), cfg.Environ[len(offlineEnviron()):]...)
	return cfg
}

// variable returns the value of the variable called name in the environment of cfg.
func variable(cfg Config, name string) string {
	authorEnvironment, _ := environmentOf(cfg.Environ, cfg.Folder)
	return authorEnvironment.lookup(name)
}

// siteFolder returns the folder of the one site the runs of cfg made.
func siteFolder(t *testing.T, cfg Config) string {
	t.Helper()

	folders, _ := filepath.Glob(filepath.Join(variable(cfg, "GOPHENBERG_DEV_DIR"), "notes-*"))
	if len(folders) != 1 {
		t.Fatalf("the sites are %q, want one", folders)
	}
	return folders[0]
}

func TestTheFirstStartTellsWhatTheAuthorNeedsToKnow(t *testing.T) {
	t.Parallel()

	cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)

	run.stop(t)

	address := variable(cfg, "GOPHENBERG_ADDR")
	want := "Building a site with the plugin notes and the source of Gophenberg in " + cfg.CoreFolder +
		". The first time takes a few minutes.\n" +
		"The site runs at http://" + address + "\n" +
		"The admin runs at http://" + address + "/admin/, open it in Chrome, Edge or Firefox\n" +
		"Sign in as admin@example.com with password1234. editor@example.com, author@example.com and member@example.com " +
		"have the same password\n" +
		"The files of the site are in " + siteFolder(t, cfg) + "\n" +
		"The plugin notes is active. Its routes start with http://" + address + "/api/plugins/notes/\n" +
		"Save a file of the plugin and the site starts again with it. Press Ctrl+C to stop.\n"
	if got := run.stdout.String(); got != want {
		t.Errorf("the command says\n%s\nwant\n%s", got, want)
	}
	if got := run.stderr.String(); !strings.Contains(got, "notes answers hello\n") ||
		!strings.HasSuffix(got, "the site stopped in order\n") {
		t.Errorf("the log says %q, want that of the site up to its end", got)
	}
}

func TestTheCommandNamesTheReleaseAndWhatItLeavesOut(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod+"\nreplace example.com/lib => ../lib\n").folder
	run := startRun(t, releaseConfig(t, folder))

	run.awaitFirstStart(t)

	want := "Building a site with the plugin notes and Gophenberg 0.22.0. The first time takes a few minutes.\n" +
		"The replace lines of go.mod are not used, as on a site that installs the plugin.\n"
	if got := run.stdout.String(); !strings.HasPrefix(got, want) {
		t.Errorf("the command says %q, want it to start with %q", got, want)
	}
}

func TestTheContentStaysUntilAReset(t *testing.T) {
	t.Parallel()

	cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
	for number, tc := range []struct {
		isReset bool
		want    string
	}{{false, ""}, {false, "typed yesterday"}, {true, ""}} {
		cfg.Reset = tc.isReset
		run := startRun(t, cfg)
		run.awaitFirstStart(t)
		if got := databaseText(t, siteFolder(t, cfg), databaseName); got != tc.want {
			t.Errorf("the database holds %q in run %d with -reset %t, want %q", got, number, tc.isReset, tc.want)
		}
		hasFirstBuildNote := strings.Contains(run.stdout.String(), "The first time takes")
		if hasFirstBuildNote != (number == 0) {
			t.Errorf("run %d says that it is the first: %t", number, hasFirstBuildNote)
		}
		run.stop(t)
		writeFiles(t, siteFolder(t, cfg), map[string]string{databaseName: "typed yesterday"})
	}
}

func TestAResetThatFindsNoSourceKeepsTheContent(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(cfg *Config){
		"a folder that is gone":       func(cfg *Config) { cfg.CoreFolder = filepath.Join(cfg.CoreFolder, "gone") },
		"a release that is not there": func(cfg *Config) { cfg.CoreFolder, cfg.Release = "", "0.0.0-none" },
		"a source that is too old": func(cfg *Config) {
			writeFiles(t, cfg.CoreFolder, map[string]string{versionFile: "0.1.0\n"})
		},
	} {
		cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
		cfg.Reset = true
		change(&cfg)
		r, err := newRunner(cfg)
		if err != nil {
			t.Fatalf("newRunner() with %s = %v, want a runner", name, err)
		}
		writeFiles(t, r.site.folder, map[string]string{databaseName: "typed yesterday", seededMarkerName: ""})

		if err := runError(t, cfg); err == nil {
			t.Errorf("Run() with %s = nil, want an error", name)
		}

		if got := databaseText(t, r.site.folder, databaseName); got != "typed yesterday" {
			t.Errorf("the database holds %q after a reset with %s, want what the author typed", got, name)
		}
	}
}

func TestAResetThatIsStoppedBeforeItDeletesKeepsTheContent(t *testing.T) {
	t.Parallel()

	cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
	cfg.Reset = true
	r, err := newRunner(cfg)
	if err != nil {
		t.Fatalf("newRunner() = %v, want a runner", err)
	}
	writeFiles(t, r.site.folder, map[string]string{databaseName: "typed yesterday", seededMarkerName: ""})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := Run(ctx, cfg); err != nil {
		t.Errorf("Run() = %v after its context ended, want none", err)
	}

	if got := databaseText(t, r.site.folder, databaseName); got != "typed yesterday" {
		t.Errorf("the database holds %q after a reset that was stopped, want what the author typed", got)
	}
}

func TestASecondRunLeavesTheSiteOfTheFirstAlone(t *testing.T) {
	t.Parallel()

	folder := notesPlugin(t, notesGoMod).folder
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatalf("making the link: %v", err)
	}
	cfg := notesConfig(t, folder)
	run := startRun(t, cfg)
	run.awaitFirstStart(t)
	writeFiles(t, siteFolder(t, cfg), map[string]string{databaseName: "typed today"})
	cfg.Folder, cfg.Reset = link, true

	err := runError(t, cfg)

	want := "a site of this plugin runs at http://" + variable(cfg, "GOPHENBERG_ADDR") +
		" already, so stop that command first"
	if err == nil || err.Error() != want {
		t.Errorf("a second Run() = %v, want %q", err, want)
	}
	if got := databaseText(t, siteFolder(t, cfg), databaseName); got != "typed today" {
		t.Errorf("the database holds %q after a second run with -reset, want what the author typed", got)
	}
}

func TestTheCurrentFolderReachedByALinkIsTheFolderItself(t *testing.T) {
	folder := notesPlugin(t, notesGoMod).folder
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(folder, link); err != nil {
		t.Fatalf("making the link: %v", err)
	}
	want, err := realFolder(folder)
	if err != nil {
		t.Fatalf("realFolder(%q) = %v, want the folder", folder, err)
	}
	t.Chdir(link)

	got, err := realFolder(".")

	if err != nil || got != want {
		t.Errorf("realFolder() in a link = %q, %v, want %q", got, err, want)
	}
}

func TestARunThatCannotStartSaysWhy(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	defer func() { _ = listener.Close() }()
	takenAddress := listener.Addr().String()
	folderOfNothing := t.TempDir()

	for name, tc := range map[string]struct {
		change func(cfg *Config)
		want   string
	}{
		"no folder": {func(cfg *Config) { cfg.Folder = filepath.Join(folderOfNothing, "gone") },
			"no such file or directory"},
		"no plugin":    {func(cfg *Config) { cfg.Folder = folderOfNothing }, "no go.mod in this folder"},
		"a broken env": {func(cfg *Config) { writeFiles(t, cfg.Folder, map[string]string{".env": "A='b"}) }, ".env: "},
		"an open address": {func(cfg *Config) { cfg.Environ = append(cfg.Environ, "GOPHENBERG_ADDR=:8081") },
			"can be reached from outside this computer"},
		"a taken address": {func(cfg *Config) { cfg.Environ = append(cfg.Environ, "GOPHENBERG_ADDR="+takenAddress) },
			"address already in use. Name another one: GOPHENBERG_ADDR=localhost:8082 gophenberg dev"},
		"sites beside the code": {func(cfg *Config) {
			cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_DIR="+filepath.Join(cfg.Folder, "sites"))
		}, "GOPHENBERG_DEV_DIR: must be outside the plugin's folder, got \""},
		"sites beside the code by a link": {func(cfg *Config) {
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(cfg.Folder, link); err != nil {
				t.Fatalf("making the link: %v", err)
			}
			cfg.Environ = append(cfg.Environ, "GOPHENBERG_DEV_DIR="+filepath.Join(link, "new", "sites"))
		}, "GOPHENBERG_DEV_DIR: must be outside the plugin's folder, got \""},
		"no release and no source": {func(cfg *Config) { cfg.CoreFolder = "" },
			"this program is no release, so name the folder with the source of Gophenberg: gophenberg dev -core FOLDER"},
		"a source that is gone": {func(cfg *Config) { cfg.CoreFolder = filepath.Join(folderOfNothing, "gone") },
			"no such file or directory"},
		"a source of nothing": {func(cfg *Config) { cfg.CoreFolder = folderOfNothing },
			"does not hold the source of Gophenberg"},
		"a source that is too old": {func(cfg *Config) {
			writeFiles(t, cfg.CoreFolder, map[string]string{versionFile: "0.1.0\n"})
		}, "holds Gophenberg 0.1.0, and this program makes sites for " + version.Minimum() + " or newer"},
		"a source with no version": {func(cfg *Config) {
			removeFile(t, cfg.CoreFolder, versionFile)
		}, versionFile + ": no such file or directory"},
		"a release that is not there": {func(cfg *Config) { cfg.CoreFolder, cfg.Release = "", "0.0.0-none" },
			"downloading the source of Gophenberg 0.0.0-none: "},
		"a missing admin": {func(cfg *Config) { cfg.Admin = os.DirFS(filepath.Join(folderOfNothing, "gone")) },
			"no such file or directory"},
		"demo content that fails": {func(cfg *Config) { cfg.Program = writeScript(t, "echo no room; exit 1") },
			"filling the new site: exit status 1\nno room"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
			tc.change(&cfg)

			err := runError(t, cfg)

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Run() = %v, want an error holding %q", err, tc.want)
			}
		})
	}
}

func TestARunWithoutGoNamesWhereToGetIt(t *testing.T) {
	cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
	t.Setenv("PATH", t.TempDir())

	err := runError(t, cfg)

	if want := "this command builds the site with Go, and no go command is on the PATH. Get it from " +
		"https://go.dev/dl/"; err == nil || err.Error() != want {
		t.Errorf("Run() = %v, want %q", err, want)
	}
}

func TestARunThatIsStoppedWhileItFillsTheSiteEndsWithNoError(t *testing.T) {
	t.Parallel()

	cfg := notesConfig(t, notesPlugin(t, notesGoMod).folder)
	startedFile := filepath.Join(t.TempDir(), "started")
	cfg.Program = writeScript(t, "echo > "+startedFile, "exec sleep 600")
	run := startRun(t, cfg)
	limit := time.After(answerLimit)
	for _, err := os.Stat(startedFile); err != nil; _, err = os.Stat(startedFile) {
		select {
		case err := <-run.result:
			t.Fatalf("Run() = %v before it filled the site", err)
		case <-limit:
			t.Fatalf("the command did not start to fill the site within %v", answerLimit)
		case <-time.After(time.Millisecond):
		}
	}

	run.stop(t)
}
