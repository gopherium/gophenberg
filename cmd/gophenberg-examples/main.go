// SPDX-License-Identifier: Apache-2.0

// Command gophenberg-examples runs the gophenberg command line with the example plugins, for development only.
package main

import (
	_ "embed"
	"os"

	"github.com/joho/godotenv"

	"github.com/gopherium/gophenberg/internal/app"
)

// pluginIndex holds the manifest of every compiled plugin, the examples among them, in wiring order.
//
//go:embed plugins_index.json
var pluginIndex []byte

// main runs the gophenberg command line over the compiled plugins, after .env unless dev or a server: command runs.
func main() {
	if app.ReadsDotEnv(os.Args[1:]) {
		_ = godotenv.Load()
	}
	os.Exit(app.Main(os.Getenv, pluginRegistrations, pluginIndex))
}
