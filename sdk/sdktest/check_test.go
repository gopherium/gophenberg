// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"testing"
)

// subtestRecorder runs each subtest it is given on a recorder of its own and keeps the subtests' names in order.
type subtestRecorder struct {
	names     []string
	recorders map[string]*recorder
}

// run runs report on a new recorder kept under rule.
func (s *subtestRecorder) run(rule string, report func(testReporter)) {
	s.names = append(s.names, rule)
	s.recorders[rule] = &recorder{}
	report(s.recorders[rule])
}

func TestCheckPassesEveryRuleOfAPluginThatKeepsThem(t *testing.T) {
	t.Parallel()

	Check(t, headlinesDir, headlines(pluginFaults{}).register)
}

func TestCheckRunsASubtestPerRuleAndFailsItOncePerFinding(t *testing.T) {
	t.Parallel()

	subtests := &subtestRecorder{recorders: map[string]*recorder{}}
	hooksListed := Finding{Rule: "hooks-listed", Problem: "headlines lists public.head-tags twice", Fix: "List it once."}
	firstHostOnly := Finding{Rule: "host-only", Problem: "fake.go:9 refers to sdk.HostOnly", Fix: "Take the fakes."}
	secondHostOnly := Finding{Rule: "host-only", Problem: "fake.go:12 refers to sdk.HostOnly", Fix: "Take the fakes."}

	reportFindings(subtests.run, []Finding{firstHostOnly, hooksListed, secondHostOnly})

	if !slices.Equal(subtests.names, ruleNames) {
		t.Errorf("the subtests are %q, want one per rule in order, %q", subtests.names, ruleNames)
	}
	for _, rule := range ruleNames {
		var want []string
		switch rule {
		case "host-only":
			want = []string{firstHostOnly.String(), secondHostOnly.String()}
		case "hooks-listed":
			want = []string{hooksListed.String()}
		}
		if got := subtests.recorders[rule].failureTexts(); !slices.Equal(got, want) {
			t.Errorf("the subtest %s failed with %q, want %q", rule, got, want)
		}
	}
}

func TestCheckFailsASubtestAfterTheKnownOnesForEachRuleTheKitDoesNotList(t *testing.T) {
	t.Parallel()

	subtests := &subtestRecorder{recorders: map[string]*recorder{}}
	firstUnknownRuleFinding := Finding{Rule: "start-twice", Problem: "the second Start panicked: busy", Fix: "Start once."}
	secondUnknownRuleFinding := Finding{Rule: "stop-late", Problem: "Stop did not return within 1s", Fix: "Return sooner."}

	reportFindings(subtests.run, []Finding{secondUnknownRuleFinding, firstUnknownRuleFinding, secondUnknownRuleFinding})

	if want := append(slices.Clone(ruleNames), "stop-late", "start-twice"); !slices.Equal(subtests.names, want) {
		t.Errorf("the subtests are %q, want %q", subtests.names, want)
	}
	for _, finding := range []Finding{firstUnknownRuleFinding, secondUnknownRuleFinding} {
		var failureTexts []string
		if subtest, isRun := subtests.recorders[finding.Rule]; isRun {
			failureTexts = subtest.failureTexts()
		}
		if len(failureTexts) == 0 || failureTexts[0] != finding.String() {
			t.Errorf("the subtest %s failed with %q, want %q first", finding.Rule, failureTexts, finding.String())
		}
	}
}
