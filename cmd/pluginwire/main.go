// SPDX-License-Identifier: Apache-2.0

// Command pluginwire regenerates the plugin wiring of the gophenberg and gophenberg-examples commands.
package main

import (
	"fmt"
	"os"

	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk/rules"
)

// releaseWiring parameterizes the shared wiring generator for the gophenberg command, over the plugins folder.
var releaseWiring = wire.Config{
	SDKImport:         "github.com/gopherium/gophenberg/sdk",
	FrontendSDK:       "@gophenberg/frontend-sdk",
	GoWiringPath:      "cmd/gophenberg/plugins_gen.go",
	ManifestIndexPath: "cmd/gophenberg/plugins_index.json",
	TSWiringPath:      "frontend/src/plugins/index.ts",
	License:           "Apache-2.0",
	RegistrationList:  true,
	Reserved:          rules.ReservedIDs(),
}

// examplesWiring parameterizes the shared wiring generator for gophenberg-examples, over the plugins and the examples.
var examplesWiring = wire.Config{
	SDKImport:         "github.com/gopherium/gophenberg/sdk",
	FrontendSDK:       "@gophenberg/frontend-sdk",
	GoWiringPath:      "cmd/gophenberg-examples/plugins_gen.go",
	ManifestIndexPath: "cmd/gophenberg-examples/plugins_index.json",
	TSWiringPath:      releaseWiring.TSWiringPath,
	License:           "Apache-2.0",
	RegistrationList:  true,
	Reserved:          rules.ReservedIDs(),
	Roots:             []string{"plugins", "examples"},
}

// main regenerates the wiring of gophenberg, then of gophenberg-examples, and stops at the first that fails.
func main() {
	for _, wiring := range []wire.Config{releaseWiring, examplesWiring} {
		if err := wire.Run(".", wiring); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
