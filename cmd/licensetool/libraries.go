// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ownLicensePath matches the path of the license of a whole library, below the folder of the library.
var ownLicensePath = regexp.MustCompile(`(?i)^((un)?licen[cs]e|copying|copyright)([-._][^/]*)?$`)

// licenseWord matches the word in the name of every file about licenses, notices, copyright or patents.
var licenseWord = regexp.MustCompile(`(?i)licen[cs]e|notice|copying|copyright|patents`)

// separator is the line above and below the names of the files that hold a license text.
var separator = strings.Repeat("=", 80) + "\n"

// library is a Go module of another repository, with each folder that holds a package of the program or leads to one.
type library struct {
	dir     string
	folders map[string]bool
}

// librariesIn returns the modules of packages by path and version, without the main module and those below its path.
func librariesIn(packages []listedPackage, mainModulePath string) map[string]library {
	libraries := map[string]library{}
	for _, pkg := range packages {
		if pkg.Standard || strings.HasPrefix(pkg.Module.Path+"/", mainModulePath+"/") {
			continue
		}
		name := pkg.Module.Path + " " + pkg.Module.Version
		if libraries[name].folders == nil {
			libraries[name] = library{dir: pkg.Module.Dir, folders: map[string]bool{".": true}}
		}
		folder := path.Clean(strings.TrimPrefix(pkg.ImportPath+"/", pkg.Module.Path+"/"))
		for ; folder != "."; folder = path.Dir(folder) {
			libraries[name].folders[folder] = true
		}
	}
	return libraries
}

// licenseFiles returns the text of each license file in the folders of the library, by its path in the library.
func (l library) licenseFiles() (map[string]string, error) {
	texts := map[string]string{}
	var errs []error
	for folder := range l.folders {
		entries, err := os.ReadDir(filepath.Join(l.dir, folder))
		errs = append(errs, err)
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !isLicenseFile(entry.Name()) {
				continue
			}
			content, err := os.ReadFile(filepath.Join(l.dir, folder, entry.Name()))
			errs = append(errs, err)
			if text := strings.ReplaceAll(string(content), "\r\n", "\n"); strings.TrimSpace(text) != "" {
				texts[path.Join(folder, entry.Name())] = strings.TrimRight(text, "\n") + "\n"
			}
		}
	}
	return texts, errors.Join(errs...)
}

// isLicenseFile reports whether the file called name holds a license text, and no Go code.
func isLicenseFile(name string) bool {
	return licenseWord.MatchString(name) && path.Ext(name) != ".go"
}

// joinLicenseTexts returns the license texts of libraries as one, or an error that names every library without one.
func joinLicenseTexts(libraries map[string]library) (string, error) {
	filesWithText := map[string][]string{}
	var unlicensedNames []string
	for _, name := range slices.Sorted(maps.Keys(libraries)) {
		texts, err := libraries[name].licenseFiles()
		if err != nil {
			return "", err
		}
		files := slices.Sorted(maps.Keys(texts))
		if !slices.ContainsFunc(files, ownLicensePath.MatchString) {
			unlicensedNames = append(unlicensedNames, name)
		}
		for _, file := range files {
			filesWithText[texts[file]] = append(filesWithText[texts[file]], name+", "+file+"\n")
		}
	}
	if unlicensedNames != nil {
		return "", fmt.Errorf("no license text in the folder of %s", strings.Join(unlicensedNames, ", "))
	}
	var page strings.Builder
	page.WriteString("The license texts of the Go libraries in this program.\n")
	for _, text := range slices.SortedFunc(maps.Keys(filesWithText), func(a, b string) int {
		return strings.Compare(filesWithText[a][0], filesWithText[b][0])
	}) {
		page.WriteString("\n" + separator + strings.Join(filesWithText[text], "") + separator + "\n" + text)
	}
	return page.String(), nil
}
