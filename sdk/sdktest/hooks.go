// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

const (
	// ruleHooksListed is the rule that the hooks plugin.json lists match the plugin's hook methods both ways.
	ruleHooksListed = "hooks-listed"
	// fixHooksListed is the fix of hooks that differ from the plugin's hook methods.
	fixHooksListed = "List under hooks in plugin.json each hook the plugin has a method for, once, " +
		"by the name the site gives it."
)

// hooksListedFindings returns a finding for each way the hooks manifest lists differ from plugin's hook methods.
func hooksListedFindings(plugin sdk.Plugin, manifest wire.Manifest) []Finding {
	rejections, _ := rules.CheckHooks(plugin, manifest.Hooks, definedHooks(manifest)).(interface{ Unwrap() []error })
	if rejections == nil {
		return nil
	}
	var findings []Finding
	for _, rejection := range rejections.Unwrap() {
		findings = append(findings, Finding{
			Rule: ruleHooksListed, Problem: manifest.ID + " " + rejection.Error(), Fix: fixHooksListed,
		})
	}
	return findings
}

// definedHooks returns the name of each hook manifest defines for other plugins.
func definedHooks(manifest wire.Manifest) []string {
	names := make([]string, len(manifest.Defines))
	for i, define := range manifest.Defines {
		names[i] = define.Hook
	}
	return names
}
