// SPDX-License-Identifier: Apache-2.0

// Package rules lists the rules the site holds every plugin to.
package rules

// SettingsPrefix starts the environment variable of every plugin setting, as in GOPHENBERG_PLUGIN_EVENTS__MAX_SEATS.
const SettingsPrefix = "GOPHENBERG_PLUGIN_"

// ReservedSettingStarts returns the starts a plugin setting key may not take.
func ReservedSettingStarts() []string {
	return []string{"job_", "db_"}
}

// CoreSettings returns the core settings a plugin may read through Settings.Core.
func CoreSettings() []string {
	return []string{"TRUSTED_PROXIES"}
}

// ReservedIDs returns the plugin ids the site keeps for itself.
func ReservedIDs() []string {
	return []string{
		"help", "list", "version", "check", "serve", "migrate", "seed", "account", "about", "core",
		"update", "server", "database", "plugin", "theme", "setup", "build", "health", "dev",
		"db", "query", "tx", "start", "hook", "hook-save", "hook-timed", "migration",
	}
}
