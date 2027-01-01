// SPDX-License-Identifier: Apache-2.0

package pluginstarter

import (
	"fmt"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gopherium/framework/pluginkit/wire"
	"golang.org/x/mod/module"

	"github.com/gopherium/gophenberg/sdk/rules"
)

const (
	// maxIDLength is the most characters the id of a plugin with a table may have.
	maxIDLength = 38
	// maxNameLength is the most characters the name of a new plugin may have.
	maxNameLength = 50
)

// idPattern matches the id of a new plugin.
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// controlPattern matches a character that breaks a line or controls a terminal.
var controlPattern = regexp.MustCompile(`[\p{Cc}\p{Zl}\p{Zp}]`)

// gitSuffixPattern matches a module path whose repository ends in .git on a host where Go rejects that.
var gitSuffixPattern = regexp.MustCompile(`^(?:github\.com|bitbucket\.org)/[^/]+/[^/]+\.git(?:/|$)`)

// reservedPackageNames are the package names besides its keywords that Go gives a meaning of their own.
var reservedPackageNames = []string{"main", "documentation"}

// reservedPathParts are the parts of a module path that keep other modules from importing the package.
var reservedPathParts = []string{"internal", "vendor"}

// checkID returns why no site would run a plugin with this id.
func (r Request) checkID() error {
	switch {
	case !idPattern.MatchString(r.ID):
		return fmt.Errorf("the id %q must be lowercase letters and digits, in words joined by one hyphen, starting with "+
			"a letter, such as guest-book", r.ID)
	case len(r.ID) > maxIDLength:
		return fmt.Errorf("the id %s has %d characters, and can have at most %d", r.ID, len(r.ID), maxIDLength)
	case slices.Contains(r.TakenIDs, r.ID):
		return fmt.Errorf("this program has a plugin %s already, so pick another id", r.ID)
	}
	if err := wire.CheckID(wire.Manifest{ID: r.ID, Backend: r.ID}, rules.ReservedIDs()); err != nil {
		return fmt.Errorf("%w, so pick another id", err)
	}
	return r.checkPackageName()
}

// checkPackageName returns why Go cannot use the package name that the plugin's id gives.
func (r Request) checkPackageName() error {
	name := r.packageName()
	if token.IsKeyword(name) || slices.Contains(reservedPackageNames, name) {
		return fmt.Errorf("the id %s gives the Go package the name %s, which Go keeps for itself, so pick another id",
			r.ID, name)
	}
	return nil
}

// checkModulePath returns why the plugin's Go module cannot have its path.
func (r Request) checkModulePath() error {
	if err := module.CheckPath(r.ModulePath); err != nil {
		return fmt.Errorf("%w, so give -module the address of a repository without https://, such as "+
			"github.com/maria/guest-book", err)
	}
	if r.ModulePath == corePath || strings.HasPrefix(r.ModulePath, corePath+"/") {
		return fmt.Errorf("the module path %s is one of Gophenberg's own, so give another path with -module", r.ModulePath)
	}
	if gitSuffixPattern.MatchString(r.ModulePath) {
		return fmt.Errorf("the repository in the module path %s ends in .git, which Go rejects, so leave .git out",
			r.ModulePath)
	}
	parts := strings.Split(r.ModulePath, "/")
	for _, part := range reservedPathParts {
		if slices.Contains(parts, part) {
			return fmt.Errorf("the module path %s has the part %s, which Go keeps for itself, so give another path with "+
				"-module", r.ModulePath, part)
		}
	}
	if firstCharacter := parts[len(parts)-1][:1]; strings.Contains("-~", firstCharacter) {
		return fmt.Errorf("the last part of the module path %s starts with %s, and Go builds no such package", r.ModulePath,
			firstCharacter)
	}
	return nil
}

// checkName returns why the plugin cannot have its name.
func (r Request) checkName() error {
	isOneLine := utf8.ValidString(r.Name) && !controlPattern.MatchString(r.Name)
	if !isOneLine || utf8.RuneCountInString(r.Name) > maxNameLength {
		return fmt.Errorf("the name %q must be one line of at most %d characters", r.Name, maxNameLength)
	}
	return nil
}
