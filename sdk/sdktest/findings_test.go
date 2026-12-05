// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

func TestTheKitChecksSixteenRulesInAFixedOrder(t *testing.T) {
	t.Parallel()

	want := []string{
		"manifest", "reserved-id", "settings", "host-only", "register", "register-time", "register-opens-nothing",
		"routes-before-start", "stop-without-start", "start-stop-again", "stop-twice", "hooks-listed", "hook-calls",
		"settings-reads", "no-standing-goroutines", "kit-settings",
	}
	if !slices.Equal(ruleNames, want) {
		t.Errorf("ruleNames = %q, want %q", ruleNames, want)
	}
}

func TestAFindingUnderARuleTheKitDoesNotListComesAfterTheKnownRules(t *testing.T) {
	t.Parallel()

	unknownRuleFinding := Finding{Rule: "start-twice", Problem: "the second Start panicked: busy"}
	manifest := Finding{Rule: "manifest", Problem: "plugin.json: hooks[0]: must not be empty"}
	kitSetting := Finding{Rule: "kit-settings", Problem: `GOPHENBERG_SDKTEST_STEP_BUDGET is "soon"`}

	got := inRuleOrder([]Finding{unknownRuleFinding, kitSetting, manifest})

	if want := []Finding{manifest, kitSetting, unknownRuleFinding}; !slices.Equal(got, want) {
		t.Errorf("inRuleOrder() = %v, want %v", got, want)
	}
}

func TestAPluginThatKeepsEveryRuleGivesNoFinding(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		dir     string
		plugins *fixtures
	}{
		{"the feed-shaped headlines plugin", headlinesDir, headlines(pluginFaults{})},
		{"the events plugin, which lists no hook", eventsDir, events(pluginFaults{})},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if findings := Findings(testCase.dir, testCase.plugins.register); len(findings) != 0 {
				t.Errorf("Findings(%q) = %v, want none", testCase.dir, findings)
			}
		})
	}
}

func TestTheKitRunsNoPluginWhosePluginJSONTheSiteRejects(t *testing.T) {
	t.Parallel()

	cases := []struct {
		dir  string
		rule string
	}{
		{"testdata/misspelled-key", "manifest"},
		{"testdata/reserved-id", "reserved-id"},
		{"testdata/reserved-setting-start", "settings"},
	}
	for _, testCase := range cases {
		t.Run(testCase.rule, func(t *testing.T) {
			t.Parallel()

			isRegistered := false

			findings := Findings(testCase.dir, func(sdk.Deps) (sdk.Plugin, error) {
				isRegistered = true
				return nil, errNoDatabase
			})

			if len(findings) != 1 || findings[0].Rule != testCase.rule || isRegistered {
				t.Errorf("Findings(%q) = %v with Register called %v, want one finding under %s and no Register",
					testCase.dir, findings, isRegistered, testCase.rule)
			}
		})
	}
}

func TestTheKitGoesOnPastAStuckRegisterAndGivesEveryFindingInRuleOrder(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_STEP_BUDGET", "50ms")
	t.Setenv("GOPHENBERG_SDKTEST_HOOK_BUDGET", "soon")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	blockedRegisterFixtures := events(pluginFaults{})

	findings := Findings(hostOnlyDir, func(deps sdk.Deps) (sdk.Plugin, error) {
		<-release
		return blockedRegisterFixtures.register(deps)
	})

	want := []string{"host-only", "host-only", "host-only", "host-only", "register-time", "kit-settings"}
	var rules []string
	for _, finding := range findings {
		rules = append(rules, finding.Rule)
	}
	if !slices.Equal(rules, want) {
		t.Errorf("Findings() = %v, want findings under %q in that order", findings, want)
	}
}

func TestAKitSettingThatIsNotADurationAboveZeroIsTheOnlyFindingAndTheKitRunsOnItsDefault(t *testing.T) {
	t.Setenv("GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "-1s")

	findings := Findings(headlinesDir, headlines(pluginFaults{}).register)

	assertProblems(t, findings, "kit-settings", `GOPHENBERG_SDKTEST_GOROUTINE_WAIT is "-1s", not a duration above zero`)
}
