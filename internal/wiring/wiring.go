// SPDX-License-Identifier: Apache-2.0

// Package wiring holds how the plugin wiring of the gophenberg command is generated.
package wiring

import (
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk/rules"
)

// Release parameterizes the shared wiring generator for the gophenberg command, over the plugins folder.
var Release = wire.Config{
	SDKImport:         "github.com/gopherium/gophenberg/sdk",
	FrontendSDK:       "@gophenberg/frontend-sdk",
	GoWiringPath:      "cmd/gophenberg/plugins_gen.go",
	ManifestIndexPath: "cmd/gophenberg/plugins_index.json",
	TSWiringPath:      "frontend/src/plugins/index.ts",
	License:           "Apache-2.0",
	RegistrationList:  true,
	Reserved:          rules.ReservedIDs(),
}
