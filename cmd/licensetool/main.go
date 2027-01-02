// SPDX-License-Identifier: Apache-2.0

// Command licensetool writes the license texts of everything a built program contains into one folder.
package main

import (
	"bytes"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// repositoryTextsFolder is the folder of the repository with the license texts that go out with every program.
const repositoryTextsFolder = "LICENSES"

// npmTextsFile is the file of the built admin with the license texts of its npm packages.
const npmTextsFile = "internal/webui/dist/licenses.txt"

// main writes the license texts the arguments ask for and exits with the code of run.
func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run writes the license texts args ask for and returns the exit code: 0 done, 1 failed, 2 misused.
func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("licensetool", flag.ContinueOnError)
	flags.SetOutput(stderr)
	programFile := flags.String("program", "", "the program built from this repository, a `file`")
	textsFolder := flags.String("out", "", "the new `folder` the license texts are written into")
	switch err := flags.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case err != nil:
		return 2
	case *programFile == "" || *textsFolder == "" || flags.NArg() > 0:
		flags.Usage()
		return 2
	}
	texts, err := licenseTexts(*programFile, stderr)
	if err == nil {
		err = writeTexts(*textsFolder, texts)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "licensetool:", err)
		return 1
	}
	return 0
}

// writeTexts writes texts, each by the name of its file, into the new folder.
func writeTexts(folder string, texts map[string]string) error {
	err := os.Mkdir(folder, 0o755)
	for name, text := range texts {
		if err == nil {
			err = os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644)
		}
	}
	return err
}

// licenseTexts returns the license texts of everything in programFile, each by the name of the file it goes into.
func licenseTexts(programFile string, stderr io.Writer) (map[string]string, error) {
	program, err := buildinfo.ReadFile(programFile)
	if err != nil {
		return nil, err
	}
	goRoot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, err
	}
	packages, err := listPackages(program, stderr)
	if err != nil {
		return nil, fmt.Errorf("go list of %s: %w", program.Path, err)
	}
	librariesText, err := joinLicenseTexts(librariesIn(packages, program.Main.Path))
	if err != nil {
		return nil, err
	}
	texts, err := copiedTexts(strings.TrimSpace(string(goRoot)))
	texts["Go-libraries.txt"] = librariesText
	return texts, err
}

// copiedTexts returns the license texts that go out as they are, of the admin, its npm packages and Go in goRoot.
func copiedTexts(goRoot string) (map[string]string, error) {
	files := map[string]string{
		"Go-LICENSE.txt":   filepath.Join(goRoot, "LICENSE"),
		"Go-PATENTS.txt":   filepath.Join(goRoot, "PATENTS"),
		"npm-packages.txt": npmTextsFile,
	}
	entries, err := os.ReadDir(repositoryTextsFolder)
	for _, entry := range entries {
		files[entry.Name()] = filepath.Join(repositoryTextsFolder, entry.Name())
	}
	texts := map[string]string{}
	for name, file := range files {
		content, readErr := os.ReadFile(file)
		texts[name], err = string(content), errors.Join(err, readErr)
	}
	return texts, err
}

// listedPackage is what go list says about one package of a program.
type listedPackage struct {
	ImportPath string
	Standard   bool
	Module     struct{ Path, Version, Dir string }
}

// listPackages returns the packages program was built from, and writes what the go command says to stderr.
func listPackages(program *buildinfo.BuildInfo, stderr io.Writer) ([]listedPackage, error) {
	cmd := exec.Command("go", "list", "-deps", "-json=ImportPath,Standard,Module")
	cmd.Env, cmd.Stderr = os.Environ(), stderr
	for _, setting := range program.Settings {
		switch {
		case setting.Key == "-tags":
			cmd.Args = append(cmd.Args, "-tags="+setting.Value)
		case setting.Key == "CGO_ENABLED", strings.HasPrefix(setting.Key, "GO"):
			cmd.Env = append(cmd.Env, setting.Key+"="+setting.Value)
		}
	}
	cmd.Args = append(cmd.Args, program.Path)
	out, err := cmd.Output()
	var packages []listedPackage
	for decoder := json.NewDecoder(bytes.NewReader(out)); err == nil && decoder.More(); {
		var pkg listedPackage
		err = decoder.Decode(&pkg)
		packages = append(packages, pkg)
	}
	return packages, err
}
