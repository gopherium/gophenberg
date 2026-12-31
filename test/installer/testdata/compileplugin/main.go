// SPDX-License-Identifier: Apache-2.0

// Command compileplugin compiles one version of a plugin's module against a store, for the server install test.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/gopherium/framework/pluginkit/link/compile"
)

// main compiles what the arguments name: the store folder, the module path, its version and the new plugin folder.
func main() {
	if len(os.Args) != 5 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: compileplugin <store folder> <module path> <version> <new folder>")
		os.Exit(2)
	}
	source := compile.PluginSource{StoreFolder: os.Args[1], ModulePath: os.Args[2], Version: os.Args[3]}
	if err := compile.WritePlugin(context.Background(), source, os.Args[4]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "compileplugin:", err)
		os.Exit(1)
	}
}
