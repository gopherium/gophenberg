// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"cmp"
	"os"
	"slices"

	"github.com/gopherium/framework/pluginkit/plugintest"

	"github.com/gopherium/gophenberg/sdk"
)

// RegisterFunc builds a plugin from the dependencies the site lends it, the shape of every plugin's Register function.
type RegisterFunc func(sdk.Deps) (sdk.Plugin, error)

// ruleNames lists every rule the kit checks, in the order Findings returns their findings and Check runs them.
var ruleNames = []string{
	ruleManifest, ruleReservedID, ruleSettings, ruleHostOnly,
	plugintest.RuleRegister, plugintest.RuleRegisterTime, ruleRegisterOpensNothing, plugintest.RuleRoutesBeforeStart,
	plugintest.RuleStopWithoutStart, plugintest.RuleStartStopAgain, plugintest.RuleStopTwice,
	ruleHooksListed, ruleHookCalls, ruleSettingsReads, ruleNoStandingGoroutines, ruleKitSettings,
}

// Findings runs every rule on the plugin in dir that register builds, and returns what they found in rule order.
func Findings(dir string, register RegisterFunc) []Finding {
	kitSettings, findings := kitSettingsFrom(os.Getenv)
	findings = append(findings, hostOnlyFindings(dir)...)
	manifest, manifestFindings := manifestFindingsIn(dir)
	findings = append(findings, manifestFindings...)
	if len(manifestFindings) == 0 {
		findings = append(findings, newPluginRun(manifest, kitSettings).findings(register)...)
	}
	return inRuleOrder(findings)
}

// inRuleOrder returns findings sorted by the place of their rules in ruleNames, the findings of one rule in order.
func inRuleOrder(findings []Finding) []Finding {
	slices.SortStableFunc(findings, func(a, b Finding) int {
		return cmp.Compare(ruleIndex(a.Rule), ruleIndex(b.Rule))
	})
	return findings
}

// ruleIndex returns the index of rule in ruleNames, or the index after the last for a rule ruleNames does not list.
func ruleIndex(rule string) int {
	if index := slices.Index(ruleNames, rule); index >= 0 {
		return index
	}
	return len(ruleNames)
}
