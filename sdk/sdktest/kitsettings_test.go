// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"testing"
	"time"
)

// getenvOf returns a getenv over values, answering "" for a name values does not hold.
func getenvOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestTheKitSettingsStartAtTheirDefaults(t *testing.T) {
	t.Parallel()

	got, findings := kitSettingsFrom(getenvOf(nil))

	want := kitSettings{stepBudget: time.Second, hookBudget: 2 * time.Millisecond, goroutineWait: time.Second}
	if got != want || len(findings) != 0 {
		t.Errorf("kitSettingsFrom(no settings) = %+v with %v, want the defaults %+v and no finding", got, findings, want)
	}
}

func TestTheKitSettingsTakeEachDurationAboveZero(t *testing.T) {
	t.Parallel()

	got, findings := kitSettingsFrom(getenvOf(map[string]string{
		"GOPHENBERG_SDKTEST_STEP_BUDGET":    "250ms",
		"GOPHENBERG_SDKTEST_HOOK_BUDGET":    "1us",
		"GOPHENBERG_SDKTEST_GOROUTINE_WAIT": "2s",
	}))

	want := kitSettings{stepBudget: 250 * time.Millisecond, hookBudget: time.Microsecond, goroutineWait: 2 * time.Second}
	if got != want || len(findings) != 0 {
		t.Errorf("kitSettingsFrom() = %+v with %v, want %+v and no finding", got, findings, want)
	}
}

func TestAKitSettingThatIsNotADurationAboveZeroIsAFindingAndRunsOnItsDefault(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		value string
		fix   string
	}{
		{"GOPHENBERG_SDKTEST_STEP_BUDGET", "soon",
			"Set GOPHENBERG_SDKTEST_STEP_BUDGET to a duration above zero, such as its default 1s, or leave it unset."},
		{"GOPHENBERG_SDKTEST_HOOK_BUDGET", "0s",
			"Set GOPHENBERG_SDKTEST_HOOK_BUDGET to a duration above zero, such as its default 2ms, or leave it unset."},
		{"GOPHENBERG_SDKTEST_GOROUTINE_WAIT", "-1s",
			"Set GOPHENBERG_SDKTEST_GOROUTINE_WAIT to a duration above zero, such as its default 1s, or leave it unset."},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, findings := kitSettingsFrom(getenvOf(map[string]string{testCase.name: testCase.value}))

			want := []Finding{{
				Rule:    "kit-settings",
				Problem: testCase.name + ` is "` + testCase.value + `", not a duration above zero`,
				Fix:     testCase.fix,
			}}
			if !slices.Equal(findings, want) {
				t.Errorf("kitSettingsFrom(%s=%s) findings = %v, want %v", testCase.name, testCase.value, findings, want)
			}
			defaults := kitSettings{stepBudget: time.Second, hookBudget: 2 * time.Millisecond, goroutineWait: time.Second}
			if got != defaults {
				t.Errorf("kitSettingsFrom(%s=%s) = %+v, want the defaults %+v", testCase.name, testCase.value, got, defaults)
			}
		})
	}
}

func TestEveryKitSettingThatIsNotADurationAboveZeroIsAFindingInTheOrderTheKitReadsThem(t *testing.T) {
	t.Parallel()

	_, findings := kitSettingsFrom(getenvOf(map[string]string{
		"GOPHENBERG_SDKTEST_STEP_BUDGET":    "1 second",
		"GOPHENBERG_SDKTEST_HOOK_BUDGET":    "-2ms",
		"GOPHENBERG_SDKTEST_GOROUTINE_WAIT": "0",
	}))

	var problems []string
	for _, finding := range findings {
		problems = append(problems, finding.Problem)
	}
	want := []string{
		`GOPHENBERG_SDKTEST_STEP_BUDGET is "1 second", not a duration above zero`,
		`GOPHENBERG_SDKTEST_HOOK_BUDGET is "-2ms", not a duration above zero`,
		`GOPHENBERG_SDKTEST_GOROUTINE_WAIT is "0", not a duration above zero`,
	}
	if !slices.Equal(problems, want) {
		t.Errorf("kitSettingsFrom() problems = %q, want %q", problems, want)
	}
}
