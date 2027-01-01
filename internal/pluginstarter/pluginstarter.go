// SPDX-License-Identifier: Apache-2.0

// Package pluginstarter writes the files of a new plugin, a copy of the starter plugin noticeboard under other names.
package pluginstarter

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	// corePath is the path of Gophenberg's Go module.
	corePath = "github.com/gopherium/gophenberg"
	// starterFolder is the folder of the starter plugin, named after its Go package.
	starterFolder = "noticeboard"
	// licenseLine is what the first line of the starter's Go and SQL files ends with, with the blank line below it.
	licenseLine = "SPDX-License-Identifier: Apache-2.0\n\n"
)

// markdownPattern matches what Markdown reads as more than text in a name.
var markdownPattern = regexp.MustCompile("[\\\\`*_#\\[<~]|&#?[0-9A-Za-z]+;")

// starterFiles holds the files of the starter plugin that a new plugin gets.
//
//go:embed noticeboard/.gitignore noticeboard/README.md noticeboard/go.mod.tmpl noticeboard/migrations
//go:embed noticeboard/plugin.go noticeboard/plugin.json noticeboard/plugin_test.go
var starterFiles embed.FS

// Request is the plugin an author asks for. An empty ModulePath or Name is made from ID.
type Request struct {
	ID         string
	ModulePath string
	Name       string
	// TakenIDs are the ids of the plugins this program has already.
	TakenIDs []string
}

// starter is the starter plugin under its own names.
var starter = Request{
	ID:         "notice-board",
	ModulePath: corePath + "/internal/pluginstarter/" + starterFolder,
	Name:       "Notice board",
}

// Create writes the plugin of request into a new folder below parentFolder and returns that folder, or writes nothing.
func Create(parentFolder string, request Request) (string, error) {
	if err := request.checkID(); err != nil {
		return "", err
	}
	request.Name = cmp.Or(strings.TrimSpace(request.Name), request.nameFromID())
	request.ModulePath = cmp.Or(request.ModulePath, "example.com/"+request.ID)
	if err := cmp.Or(request.checkModulePath(), request.checkName()); err != nil {
		return "", err
	}
	folder := filepath.Join(parentFolder, request.ID)
	return folder, writeFolder(folder, request.fileTexts())
}

// Tidy runs go mod tidy in folder under environ, answering what Go says when it fails.
func Tidy(ctx context.Context, folder string, environ []string) error {
	cmd := exec.CommandContext(ctx, "go", "mod", "tidy")
	cmd.Dir, cmd.Env = folder, append(slices.Clone(environ), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	if err != nil && len(output) > 0 {
		return fmt.Errorf("%w\n%s", err, strings.TrimSpace(string(output)))
	}
	return err
}

// nameFromID returns the words of the plugin's id as a name, such as Guest book.
func (r Request) nameFromID() string {
	return strings.ToUpper(r.ID[:1]) + strings.ReplaceAll(r.ID[1:], "-", " ")
}

// packageName returns the name of the plugin's Go package, such as guestbook.
func (r Request) packageName() string {
	return strings.ReplaceAll(r.ID, "-", "")
}

// snakeCaseID returns the plugin's id as the names of its tables hold it, such as guest_book.
func (r Request) snakeCaseID() string {
	return strings.ReplaceAll(r.ID, "-", "_")
}

// fileTexts returns the text of each file of the plugin, by its slash path in the plugin's folder.
func (r Request) fileTexts() map[string]string {
	texts := map[string]string{}
	_ = fs.WalkDir(starterFiles, starterFolder, func(file string, entry fs.DirEntry, _ error) error {
		if entry.IsDir() {
			return nil
		}
		text, _ := starterFiles.ReadFile(file)
		name := strings.TrimSuffix(strings.TrimPrefix(file, starterFolder+"/"), ".tmpl")
		texts[name] = r.pluginText(name, string(text))
		return nil
	})
	return texts
}

// pluginText returns text, the starter's file called name, with the names of the plugin and without the license line.
func (r Request) pluginText(name, text string) string {
	if _, afterLicense, hasLicense := strings.Cut(text, licenseLine); hasLicense {
		text = afterLicense
	}
	displayName := r.Name
	switch filepath.Ext(name) {
	case ".json":
		displayName = strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(displayName)
	case ".md":
		displayName = markdownPattern.ReplaceAllString(displayName, `\$0`)
	}
	return strings.NewReplacer(
		starter.ModulePath, r.ModulePath,
		starter.ID, r.ID,
		starter.snakeCaseID(), r.snakeCaseID(),
		strings.ToUpper(starter.snakeCaseID()), strings.ToUpper(r.snakeCaseID()),
		starter.packageName(), r.packageName(),
		starter.Name, displayName,
	).Replace(text)
}

// writeFolder writes texts, each by its slash path, into the new folder, which it removes again when one fails.
func writeFolder(folder string, texts map[string]string) error {
	err := os.Mkdir(folder, 0o755)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s is there already, and a new plugin needs a folder of its own", folder)
	}
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(texts)) {
		if err := writeFile(filepath.Join(folder, filepath.FromSlash(name)), texts[name]); err != nil {
			return errors.Join(err, os.RemoveAll(folder))
		}
	}
	return nil
}

// writeFile writes text into the new file, making the folders above it.
func writeFile(file, text string) error {
	return errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(text), 0o644))
}
