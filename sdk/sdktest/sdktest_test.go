// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"fmt"
	"testing"
)

func TestAFindingPrintsItsProblemItsFixAndTheDocsPartOfItsRule(t *testing.T) {
	t.Parallel()

	finding := Finding{
		Rule:    "hooks-listed",
		Problem: "feed has a HeadTags method but does not list public.head-tags",
		Fix:     "List under hooks in plugin.json each hook the plugin has a method for, once.",
	}

	want := "feed has a HeadTags method but does not list public.head-tags\n" +
		"Fix: List under hooks in plugin.json each hook the plugin has a method for, once.\n" +
		"Rule: https://docs.gophenberg.org/extending/test-a-plugin/#hooks-listed"
	if got := finding.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got := fmt.Sprint(finding); got != want {
		t.Errorf("fmt.Sprint(finding) = %q, want the three lines of String, %q", got, want)
	}
}
