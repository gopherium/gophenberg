// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/gopherium/framework/gonsole"

	"github.com/gopherium/gophenberg/internal/pluginstarter"
)

// pluginCreateCommandName is the name of the command that writes a new plugin on its author's computer.
const pluginCreateCommandName = "plugin:create"

// pluginCreateCommand returns the command that writes a new plugin, under an id no plugin of thisBinary has.
func pluginCreateCommand(thisBinary binary) gonsole.Command {
	return gonsole.Command{
		Name:    pluginCreateCommandName,
		Summary: "write the files of a new plugin into a folder of its own, on your own computer",
		Args:    []string{"id"},
		Flags:   pluginCreateFlags,
		Run:     runPluginCreate(thisBinary.pluginIDs()),
	}
}

// pluginCreateFlags declares the flags of plugin:create.
func pluginCreateFlags(fs *flag.FlagSet) {
	fs.String("module", "", "the `path` of the plugin's Go module, which is the address of its repository without "+
		"https://, example.com/<id> when left out")
	fs.String("name", "", "the `text` the admin shows as the plugin's name, the words of the id when left out")
}

// runPluginCreate returns the run of plugin:create, which rejects the takenIDs.
func runPluginCreate(takenIDs []string) func(context.Context, gonsole.Call) error {
	return func(ctx context.Context, call gonsole.Call) error {
		folder, err := pluginstarter.Create(".", pluginstarter.Request{
			ID: call.Args[0], ModulePath: call.Flags["module"], Name: call.Flags["name"], TakenIDs: takenIDs,
		})
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(call.Stderr, "Getting the Go modules the plugin needs.")
		if err := pluginstarter.Tidy(ctx, folder, os.Environ()); err != nil {
			_, _ = fmt.Fprintf(call.Stderr, "go mod tidy: %v\nThe files are written. Run go mod tidy in the folder %s "+
				"before you test the plugin.\n", err, folder)
		}
		_, err = fmt.Fprintf(call.Stdout, "The plugin %[1]s is in the folder %[1]s. To run it on a site of its own:\n\n"+
			"  cd %[1]s\n  gophenberg dev\n\nIts README.md says how to try it, how to test it and what to change before "+
			"you publish it.\n", folder)
		return err
	}
}

// pluginIDs returns the id of each plugin compiled into b.
func (b binary) pluginIDs() []string {
	ids := make([]string, 0, len(b.plugins))
	for _, plugin := range b.plugins {
		ids = append(ids, plugin.ID)
	}
	return ids
}
