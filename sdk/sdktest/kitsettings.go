// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"fmt"
	"slices"
	"time"
)

// ruleKitSettings is the rule that each setting of the kit is a duration above zero.
const ruleKitSettings = "kit-settings"

const (
	// stepBudgetSetting names the setting of the longest one call of plugin code may take in the kit.
	stepBudgetSetting = "GOPHENBERG_SDKTEST_STEP_BUDGET"
	// hookBudgetSetting names the setting of the time one hook call may take before Benchmark logs it.
	hookBudgetSetting = "GOPHENBERG_SDKTEST_HOOK_BUDGET"
	// goroutineWaitSetting names the setting of how long the kit waits for the plugin's goroutines to end after Start.
	goroutineWaitSetting = "GOPHENBERG_SDKTEST_GOROUTINE_WAIT"
)

const (
	// defaultStepBudget is the step budget while its setting is unset.
	defaultStepBudget = time.Second
	// defaultHookBudget is the hook budget while its setting is unset.
	defaultHookBudget = 2 * time.Millisecond
	// defaultGoroutineWait is the goroutine wait while its setting is unset.
	defaultGoroutineWait = time.Second
)

// kitSettings are the time limits the kit runs a plugin under.
type kitSettings struct {
	stepBudget    time.Duration
	hookBudget    time.Duration
	goroutineWait time.Duration
}

// kitSettingsFrom returns the kit's settings read through getenv, each with its default, and their findings.
func kitSettingsFrom(getenv func(string) string) (kitSettings, []Finding) {
	stepBudget, stepBudgetFindings := durationSetting(getenv, stepBudgetSetting, defaultStepBudget)
	hookBudget, hookBudgetFindings := durationSetting(getenv, hookBudgetSetting, defaultHookBudget)
	goroutineWait, goroutineWaitFindings := durationSetting(getenv, goroutineWaitSetting, defaultGoroutineWait)
	return kitSettings{stepBudget: stepBudget, hookBudget: hookBudget, goroutineWait: goroutineWait},
		slices.Concat(stepBudgetFindings, hookBudgetFindings, goroutineWaitFindings)
}

// durationSetting returns the duration name holds through getenv, or defaultValue with the finding of a bad value.
func durationSetting(getenv func(string) string, name string, defaultValue time.Duration) (time.Duration, []Finding) {
	value := getenv(name)
	if value == "" {
		return defaultValue, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return defaultValue, []Finding{{
			Rule:    ruleKitSettings,
			Problem: fmt.Sprintf("%s is %q, not a duration above zero", name, value),
			Fix: fmt.Sprintf("Set %s to a duration above zero, such as its default %s, or leave it unset.",
				name, defaultValue),
		}}
	}
	return duration, nil
}
