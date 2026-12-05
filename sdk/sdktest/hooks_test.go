// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"testing"
)

// fixHooksListedText is the fix of the rule hooks-listed.
const fixHooksListedText = "List under hooks in plugin.json each hook the plugin has a method for, once, " +
	"by the name the site gives it."

func TestHooksThatDifferFromThePluginsMethodsAreAFindingEachUnderHooksListed(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		dir      string
		plugins  *fixtures
		problems []string
	}{
		{"methods no hook lists", "testdata/unlisted-hooks", headlines(pluginFaults{}), []string{
			"headlines has a HeadTags method but does not list public.head-tags",
			"headlines has a ContentChanged method but does not list content.changed",
		}},
		{"hooks with no method", headlinesDir, &fixtures{id: "headlines"}, []string{
			"headlines lists public.head-tags but has no HeadTags method",
			"headlines lists content.changed but has no ContentChanged method",
		}},
		{"a hook listed twice, one it defines and one nobody defines", "testdata/odd-hooks", headlines(pluginFaults{}),
			[]string{
				"headlines lists public.head-tags twice",
				"headlines lists public.head-tag, a hook neither the site nor a plugin defines",
				"headlines has a ContentChanged method but does not list content.changed",
			}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			findings := Findings(testCase.dir, testCase.plugins.register)

			assertProblems(t, findings, "hooks-listed", testCase.problems...)
		})
	}
}

func TestAHooksListedFindingPrintsItsProblemItsFixAndItsDocsPart(t *testing.T) {
	t.Parallel()

	findings := Findings("testdata/unlisted-hooks", headlines(pluginFaults{}).register)

	if len(findings) == 0 {
		t.Fatal("Findings(a plugin listing no hook of its methods) gave no finding, want two")
	}
	want := "headlines has a HeadTags method but does not list public.head-tags\n" +
		"Fix: " + fixHooksListedText + "\n" +
		"Rule: https://docs.gophenberg.org/extending/test-a-plugin/#hooks-listed"
	if got := findings[0].String(); got != want {
		t.Errorf("the finding prints as\n%s\nwant\n%s", got, want)
	}
}

func TestTheHooksAFeedShapedPluginListsMatchItsMethods(t *testing.T) {
	t.Parallel()

	findings := Findings(headlinesDir, headlines(pluginFaults{}).register)

	if ruleFindings := findingsUnder(findings, "hooks-listed"); !slices.Equal(ruleFindings, nil) {
		t.Errorf("Findings(a plugin listing its two hooks) gives %v under hooks-listed, want none", ruleFindings)
	}
}
