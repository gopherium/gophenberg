// SPDX-License-Identifier: Apache-2.0

// Command pluginwire regenerates the plugin wiring of the gophenberg command.
package main

import (
	"fmt"
	"os"

	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/wiring"
)

// main regenerates the wiring of gophenberg.
func main() {
	if err := wire.Run(".", wiring.Release); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
