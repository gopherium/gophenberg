// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk/rules"
)

const (
	// ruleManifest is the rule that the site can read plugin.json.
	ruleManifest = "manifest"
	// fixManifest is the fix of a plugin.json the site cannot read.
	fixManifest = "Correct plugin.json where the problem points, so the site can read it."
	// ruleReservedID is the rule that the id is not one the site keeps or one the generated wiring uses.
	ruleReservedID = "reserved-id"
	// fixReservedID is the fix of an id the site keeps or the generated wiring uses.
	fixReservedID = "Give the plugin another id, in plugin.json and in its ID method, " +
		"one the site does not keep for itself and the generated wiring can name."
	// ruleSettings is the rule that each setting plugin.json declares follows the site's rules.
	ruleSettings = "settings"
	// fixSettings is the fix of a setting the site rejects.
	fixSettings = "Correct the setting the problem names under settings in plugin.json, " +
		"so the site can check it and work out its default."
)

// manifestFindingsIn returns the manifest of plugin.json in dir and its findings under manifest, reserved-id, settings.
func manifestFindingsIn(dir string) (wire.Manifest, []Finding) {
	manifest, err := manifestIn(dir)
	if err != nil {
		return manifest, []Finding{{Rule: ruleManifest, Problem: err.Error(), Fix: fixManifest}}
	}
	var findings []Finding
	if err := wire.CheckID(manifest, rules.ReservedIDs()); err != nil {
		findings = append(findings, Finding{Rule: ruleReservedID, Problem: err.Error(), Fix: fixReservedID})
	}
	if _, err := newSettings(manifest); err != nil {
		findings = append(findings, Finding{Rule: ruleSettings, Problem: err.Error(), Fix: fixSettings})
	}
	return manifest, findings
}
