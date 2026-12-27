// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"fmt"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/postgres"
	"github.com/gopherium/gophenberg/internal/themehost"
	"github.com/gopherium/gophenberg/internal/version"
)

// shortCommit is how many characters of the commit the summary line shows.
const shortCommit = 7

// buildFacts is what about tells of this binary, the fields every release.json repeats.
type buildFacts struct {
	Schema         int      `json:"schema"`
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	BuildName      string   `json:"build_name"`
	Commit         string   `json:"commit"`
	Stamp          string   `json:"stamp"`
	MinimumVersion string   `json:"minimum_version"`
	PostgreSQL     int      `json:"postgresql"`
	Node           int      `json:"node"`
	Kits           []string `json:"kits"`
}

// aboutCommand returns the command that prints what thisBinary is, as one document with -json.
func aboutCommand(thisBinary binary) gonsole.Command {
	return gonsole.Command{
		Name:    "about",
		Summary: "print the version, the build stamp, the commit and the theme kits of this binary",
		JSON:    true,
		Run:     aboutRun(thisBinary),
	}
}

// aboutRun returns the run that prints the facts of thisBinary, one line for people or one document with -json.
func aboutRun(thisBinary binary) func(context.Context, gonsole.Call) error {
	return func(_ context.Context, call gonsole.Call) error {
		facts := buildFactsOf(thisBinary)
		if call.JSON {
			return call.Encode(facts)
		}
		_, err := fmt.Fprintln(call.Stdout, facts.summary())
		return err
	}
}

// buildFactsOf returns the facts of thisBinary that the about command prints.
func buildFactsOf(thisBinary binary) buildFacts {
	return buildFacts{
		Schema: 1, Name: "gophenberg", Version: version.Version(), BuildName: thisBinary.buildName,
		Commit: version.Commit(), Stamp: thisBinary.stamp, MinimumVersion: version.Minimum(),
		PostgreSQL: postgres.OldestMajor, Node: themehost.OldestNodeMajor, Kits: themehost.ServedKits(),
	}
}

// summary returns the build facts as the one line about prints for people.
func (f buildFacts) summary() string {
	line := fmt.Sprintf("Gophenberg %s, %s build", f.Version, cmp.Or(f.Stamp, "custom"))
	if f.Commit != "" {
		line += ", commit " + f.Commit[:min(shortCommit, len(f.Commit))]
	}
	return line + ", theme kits " + f.Kits[0] + " to " + f.Kits[len(f.Kits)-1]
}
