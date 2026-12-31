// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"

	"github.com/gopherium/gophenberg/internal/version"
)

// standInRelease is the version of Gophenberg the file proxy of the tests holds.
const standInRelease = "0.22.0"

// standInSDK is the version of the SDK the stand-in core requires.
const standInSDK = "v0.7.0"

// standInMain is the main.go of the stand-in core.
const standInMain = `package main

import (
	_ "embed"
	"os"

	"github.com/gopherium/gophenberg/internal/app"
)

//go:embed plugins_index.json
var pluginIndex []byte

func main() {
	os.Exit(app.Main(os.Getenv, pluginRegistrations, pluginIndex))
}
`

// standInApp is the command line of the stand-in core, whose site logs what each plugin answers and runs until SIGTERM.
const standInApp = `package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/sdk"
)

func Main(getenv func(string) string, plugins []pluginkit.Registration[sdk.Deps, sdk.Plugin], index []byte) int {
	if os.Args[1] != "serve" {
		fmt.Println("ran", os.Args[1])
		return 0
	}
	for _, registration := range plugins {
		if step, err := start(getenv, registration); err != nil {
			fmt.Printf("level=WARN msg=\"plugin paused\" plugin=%s step=%s error=%q\n", registration.ID, step, err)
		}
	}
	if getenv("GOPHENBERG_PLUGIN_NOTES__END") != "" {
		return len(getenv("GOPHENBERG_PLUGIN_NOTES__END")) - 1
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM)
	fmt.Println("level=INFO msg=listening addr=" + getenv("GOPHENBERG_ADDR"))
	<-signals
	if getenv("GOPHENBERG_PLUGIN_NOTES__HANG") != "" {
		select {}
	}
	fmt.Println("the site stopped in order")
	return 0
}

func start(getenv func(string) string, registration pluginkit.Registration[sdk.Deps, sdk.Plugin]) (string, error) {
	plugin, err := registration.Register(sdk.Deps{Setting: getenv})
	if err != nil {
		return "register", err
	}
	if provider, isProvider := plugin.(interface{ Migrations() fs.FS }); isProvider {
		database := strings.TrimPrefix(getenv("GOPHENBERG_DATABASE_URL"), "sqlite:")
		if err := migrate(database, provider.Migrations()); err != nil {
			return "migrate", err
		}
	}
	fmt.Println(plugin.ID(), "answers", plugin.Answer())
	return "", nil
}

func migrate(database string, migrations fs.FS) error {
	content, _ := os.ReadFile(database)
	ranLines := regexp.MustCompile("(?m)^ran .*\n").FindAllString(string(content), -1)
	var fileLines []string
	names, _ := fs.Glob(migrations, "migrations/sqlite/*.sql")
	for _, name := range names {
		var number int
		_, _ = fmt.Sscanf(path.Base(name), "%d_", &number)
		text, _ := fs.ReadFile(migrations, name)
		fileLines = append(fileLines, fmt.Sprintf("ran %d %q\n", number, text))
	}
	switch {
	case highestNumber(fileLines) < highestNumber(ranLines):
		return nil
	case !slices.Equal(fileLines[:min(len(ranLines), len(fileLines))], ranLines):
		return errors.New("the files numbered up to 1 changed after the site applied them")
	}
	for _, line := range fileLines[len(ranLines):] {
		if strings.Contains(line, "TABEL") {
			return errors.New("near \"TABEL\": syntax error")
		}
		content = append(content, line...)
		_ = os.WriteFile(database, content, 0o600)
	}
	return nil
}

func highestNumber(lines []string) int {
	var number int
	for _, line := range lines {
		_, _ = fmt.Sscanf(line, "ran %d ", &number)
	}
	return number
}
`

// standInSDKSource is the SDK of the stand-in core.
const standInSDKSource = `package sdk

type Deps struct {
	Setting func(string) string
}

type Plugin interface {
	ID() string
	Answer() string
}
`

// notesSource is the source of the plugin notes, whose answer is ANSWER.
const notesSource = `package notes

import "github.com/gopherium/gophenberg/sdk"

type notes struct {
	deps sdk.Deps
}

func Register(deps sdk.Deps) (sdk.Plugin, error) {
	return notes{deps: deps}, nil
}

func (notes) ID() string {
	return "notes"
}

func (n notes) Answer() string {
	return ANSWER
}
`

// feedSource is the source of the plugin the stand-in core holds itself.
var feedSource = strings.NewReplacer("notes", "feed", "ANSWER", `"the feed"`).Replace(notesSource)

// notesMigrationsSource is a second file of the plugin notes, which gives it the migration files of its folder.
const notesMigrationsSource = `package notes

import (
	"embed"
	"io/fs"
)

//go:embed migrations
var migrations embed.FS

func (notes) Migrations() fs.FS {
	return migrations
}
`

// notesSourceWith returns the source of the plugin notes whose answer is the Go expression answer.
func notesSourceWith(answer string) string {
	return strings.Replace(notesSource, "ANSWER", answer, 1)
}

// pluginkitVersion returns the version of pluginkit this repository requires.
func pluginkitVersion(t *testing.T) string {
	t.Helper()

	goMod, err := readGoMod(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("reading the go.mod of this repository: %v", err)
	}
	return requiredVersion(goMod, "github.com/gopherium/framework/pluginkit")
}

// standInCore returns a folder that holds a small stand-in for the source of Gophenberg.
func standInCore(t *testing.T) string {
	t.Helper()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{
		"go.mod": "module github.com/gopherium/gophenberg\n\ngo 1.27\n\nrequire (\n" +
			"\tgithub.com/gopherium/framework/pluginkit " + pluginkitVersion(t) + "\n" +
			"\tgithub.com/gopherium/gophenberg/sdk " + standInSDK + "\n)\n",
		"cmd/gophenberg/main.go":   standInMain,
		"internal/app/app.go":      standInApp,
		"internal/version/VERSION": version.Minimum() + "\n",
		"plugins/feed/feed.go":     feedSource,
		"plugins/feed/plugin.json": `{"id": "feed", "name": "Feed", ` +
			`"backend": "github.com/gopherium/gophenberg/plugins/feed"}`,
		"sdk/go.mod":         "module github.com/gopherium/gophenberg/sdk\n\ngo 1.27\n",
		"sdk/sdk.go":         standInSDKSource,
		"sdk/sdktest/go.mod": "module github.com/gopherium/gophenberg/sdk/sdktest\n\ngo 1.27\n",
	})
	return folder
}

// standInVersion returns the version of the migration files that the stand-in core's database at databaseURL records.
func standInVersion(_ context.Context, databaseURL, _ string) (string, error) {
	content, err := os.ReadFile(strings.TrimPrefix(databaseURL, "sqlite:"))
	highestNumber, filesHash := 0, sha256.New()
	for line := range strings.Lines(string(content)) {
		var text string
		if _, err := fmt.Sscanf(line, "ran %d %q\n", &highestNumber, &text); err == nil {
			_, _ = fmt.Fprintf(filesHash, "%d\n%d\n%s", highestNumber, len(text), text)
		}
	}
	if highestNumber == 0 {
		return "", err
	}
	return fmt.Sprintf("%d:%x", highestNumber, filesHash.Sum(nil)), err
}

// offlineEnviron returns this process's environment with no way to the network for the go command.
func offlineEnviron() []string {
	return append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=")
}

// goEnv returns the value the go command of this computer has for name.
func goEnv(t *testing.T, name string) string {
	t.Helper()

	value, err := exec.Command("go", "env", name).Output()
	if err != nil {
		t.Fatalf("go env %s: %v", name, err)
	}
	return strings.TrimSpace(string(value))
}

// publish writes the module in folder into the file proxy at proxyFolder under moduleVersion.
func publish(t *testing.T, proxyFolder, folder, moduleVersion string) {
	t.Helper()

	goMod, err := readGoMod(folder)
	if err != nil {
		t.Fatalf("reading the go.mod of %s: %v", folder, err)
	}
	goModText, _ := os.ReadFile(filepath.Join(folder, goModName))
	path := goMod.Module.Mod.Path
	writeFiles(t, proxyFolder, map[string]string{
		path + "/@v/" + moduleVersion + ".info": `{"Version": "` + moduleVersion + `", "Time": "2026-03-04T10:00:00Z"}`,
		path + "/@v/" + moduleVersion + ".mod":  string(goModText),
	})
	archive, err := os.Create(filepath.Join(proxyFolder, path, "@v", moduleVersion+".zip"))
	if err != nil {
		t.Fatalf("creating the archive of %s: %v", path, err)
	}
	if err := zip.CreateFromDir(archive, module.Version{Path: path, Version: moduleVersion}, folder); err != nil {
		t.Fatalf("packing %s: %v", path, err)
	}
	if err := archive.Close(); err != nil {
		t.Fatalf("closing the archive of %s: %v", path, err)
	}
}

// publishedEnviron returns an environment whose go command finds the stand-in core as a release in a file proxy.
func publishedEnviron(t *testing.T) []string {
	t.Helper()

	proxyFolder, coreFolder := t.TempDir(), standInCore(t)
	publish(t, proxyFolder, filepath.Join(coreFolder, "sdk"), standInSDK)
	if err := os.RemoveAll(filepath.Join(coreFolder, "sdk")); err != nil {
		t.Fatalf("removing the SDK from the stand-in core: %v", err)
	}
	publish(t, proxyFolder, coreFolder, "v"+standInRelease)
	downloads := filepath.Join(goEnv(t, "GOMODCACHE"), "cache", "download")
	return append(os.Environ(), "GOPROXY=file://"+proxyFolder+",file://"+downloads, "GOSUMDB=off",
		"GOFLAGS=-modcacherw", "GOMODCACHE="+t.TempDir())
}

// adminFiles returns the files of a small stand-in for the admin.
func adminFiles(t *testing.T) fs.FS {
	t.Helper()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"index.html": "the admin", "assets/admin.js": "script"})
	return os.DirFS(folder)
}
