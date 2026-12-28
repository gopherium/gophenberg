// SPDX-License-Identifier: Apache-2.0

// Command pluginwire regenerates the plugin wiring of the gophenberg and gophenberg-examples commands.
package main

import (
	"fmt"
	"os"

	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/wiring"
)

// main regenerates the wiring of gophenberg, then of gophenberg-examples, and stops at the first that fails.
func main() {
	if err := generateWiring("."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// generateWiring writes the wiring of gophenberg, then of gophenberg-examples once no example plugin names a frontend.
func generateWiring(root string) error {
	if err := wire.Run(root, wiring.Release); err != nil {
		return err
	}
	if err := checkExamplesNameNoFrontend(root); err != nil {
		return err
	}
	return wire.Run(root, wiring.Examples)
}

// checkExamplesNameNoFrontend rejects an example plugin that names a frontend.
func checkExamplesNameNoFrontend(root string) error {
	manifests, err := wire.Load(root, []string{"examples"}, nil)
	if err != nil {
		return err
	}
	for _, manifest := range manifests {
		if manifest.Frontend != "" {
			return fmt.Errorf("pluginwire: the example plugin %s names a frontend, and example plugins carry none, "+
				"since gophenberg-examples serves the admin of the release", manifest.ID)
		}
	}
	return nil
}
