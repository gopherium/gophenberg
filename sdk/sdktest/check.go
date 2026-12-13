// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"testing"
)

// Check runs every rule on the plugin in dir, then reports each as a subtest named after it, one failure per finding.
func Check(t *testing.T, dir string, register RegisterFunc) {
	t.Helper()
	reportFindings(func(rule string, report func(testReporter)) {
		t.Run(rule, func(t *testing.T) { report(t) })
	}, Findings(dir, register))
}

// reportFindings runs one subtest through runSubtest for each rule, in order, failing it once per finding of its rule.
func reportFindings(runSubtest func(rule string, report func(testReporter)), findings []Finding) {
	for _, rule := range reportedRules(findings) {
		runSubtest(rule, func(test testReporter) {
			for _, finding := range findings {
				if finding.Rule == rule {
					test.Errorf("%s", finding)
				}
			}
		})
	}
}

// reportedRules returns ruleNames, then each rule of findings that ruleNames does not list, in the order it comes up.
func reportedRules(findings []Finding) []string {
	rules := slices.Clone(ruleNames)
	for _, finding := range findings {
		if !slices.Contains(rules, finding.Rule) {
			rules = append(rules, finding.Rule)
		}
	}
	return rules
}
