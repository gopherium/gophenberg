// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"reflect"
	"time"

	"github.com/gopherium/framework/pluginkit/plugintest"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// fixStartWithSiteContext is the fix of a Start that broke its promise with the context the site gives it.
	fixStartWithSiteContext = "Let Start return nil with the context the site gives, " +
		"which has no deadline and stays open until the site stops."
	// fixStopAfterFailedStart is the fix of a Stop that broke its promise after a failed Start.
	fixStopAfterFailedStart = "Let Stop release what a failed Start opened, " +
		"and return nil by the time its context ends."
	// fixStopAfterStart is the fix of a Stop that broke its promise after a Start that returned nil and no hook call.
	fixStopAfterStart = "Let Stop release what a Start that returned nil opened, " +
		"and return nil by the time its context ends."
	// fixRegisterOnEveryCall is the fix of a Register that failed in the run that starts the plugin as the site does.
	fixRegisterOnEveryCall = "Let Register answer the same plugin on every call."
	// fixRegisterTime is the fix of a Register that did not return within the step budget, as pluginkit words it.
	fixRegisterTime = "Keep Register to building the plugin, and open connections or read data in Start."
	// siteRunRegisterCallName names the Register of the run that starts the plugin as the site does in a problem.
	siteRunRegisterCallName = "Register of the run that starts the plugin as the site does"
)

// errNotThePlugin is why the kit runs no further a plugin whose Register answered none, or one with another id.
var errNotThePlugin = errors.New("sdktest: Register answered no plugin, or one that calls itself by another id")

// siteRunFindings returns the findings of one more plugin registered, started and stopped as the site does it.
func (r *pluginRun) siteRunFindings(register RegisterFunc) []Finding {
	plugin, err := r.pluginFromRegister(register)
	if err != nil {
		return []Finding{siteRunRegisterFinding(err, r.kitSettings.stepBudget)}
	}
	return append(hooksListedFindings(plugin, r.manifest), r.startToStopFindings(plugin)...)
}

// siteRunRegisterFinding returns the finding of the site run's Register that answered err within stepBudget.
func siteRunRegisterFinding(err error, stepBudget time.Duration) Finding {
	problem := siteRunRegisterProblem(err, stepBudget)
	if errors.Is(err, errOverBudget) {
		return Finding{Rule: plugintest.RuleRegisterTime, Problem: problem, Fix: fixRegisterTime}
	}
	return Finding{Rule: plugintest.RuleRegister, Problem: problem, Fix: fixRegisterOnEveryCall}
}

// siteRunRegisterProblem returns how the site run's Register that answered err within stepBudget broke its promise.
func siteRunRegisterProblem(err error, stepBudget time.Duration) string {
	if errors.Is(err, errNotThePlugin) {
		return siteRunRegisterCallName + " answered no plugin, or one that calls itself by another id"
	}
	return callProblem(siteRunRegisterCallName, err, stepBudget)
}

// pluginFromRegister returns a new plugin from register over closed fakes, or why it is none the site would keep.
func (r *pluginRun) pluginFromRegister(register RegisterFunc) (sdk.Plugin, error) {
	deps, manifestID := r.newDeps(), r.manifest.ID
	var plugin sdk.Plugin
	var pluginIDErr error
	err := errorOfCall(r.kitSettings.stepBudget, func(context.Context) error {
		var registerErr error
		plugin, registerErr = registerOverClosedFakes(r.checkedRegister(register))(deps)
		if registerErr != nil {
			return registerErr
		}
		pluginIDErr = checkPluginID(plugin, manifestID)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if pluginIDErr != nil {
		return nil, pluginIDErr
	}
	return plugin, nil
}

// checkPluginID rejects plugin when it holds nothing or calls itself by an id other than manifestID.
func checkPluginID(plugin sdk.Plugin, manifestID string) error {
	if isNilPlugin(plugin) || plugin.ID() != manifestID {
		return errNotThePlugin
	}
	return nil
}

// isNilPlugin reports whether plugin holds nothing: nil, or a nil pointer, map, slice, channel or function.
func isNilPlugin(plugin sdk.Plugin) bool {
	value := reflect.ValueOf(plugin)
	switch value.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func:
		return value.IsNil()
	default:
		return false
	}
}

// startToStopFindings returns the findings of plugin's Start and, once it returns, its goroutines, hook calls and Stop.
func (r *pluginRun) startToStopFindings(plugin sdk.Plugin) []Finding {
	runCtx, endRun := context.WithCancel(context.Background())
	defer endRun()
	labelValue, stepBudget := newStartLabelValue(), r.kitSettings.stepBudget
	startErr := errorOfCall(stepBudget, func(context.Context) error {
		return startWithLabel(runCtx, plugin, labelValue)
	})
	findings := failedStartFindings(startErr, stepBudget)
	if errors.Is(startErr, errOverBudget) {
		return findings
	}
	findings = append(findings, r.standingGoroutineFindings(labelValue)...)
	if startErr != nil {
		endRun()
		return append(findings, stopAfterFailedStartFindings(plugin, stepBudget)...)
	}
	findings = append(findings, hookCallFindings(plugin, r.manifest.Hooks, stepBudget)...)
	endRun()
	return append(findings, stopAfterStartFindings(plugin, r.manifest.Hooks, stepBudget)...)
}

// stopAfterStartFindings stops plugin after a Start that returned nil and returns the finding of a Stop that failed.
func stopAfterStartFindings(plugin sdk.Plugin, manifestHooks []string, stepBudget time.Duration) []Finding {
	stopErr := errorOfCall(stepBudget, plugin.Stop)
	if stopErr == nil {
		return nil
	}
	if len(listedHookCalls(plugin, manifestHooks)) == 0 {
		return []Finding{{
			Rule:    plugintest.RuleStartStopAgain,
			Problem: callProblem("Stop after the Start with a context that has no deadline", stopErr, stepBudget),
			Fix:     fixStopAfterStart,
		}}
	}
	return []Finding{{
		Rule:    ruleHookCalls,
		Problem: callProblem("Stop after the hook calls", stopErr, stepBudget),
		Fix:     fixStopAfterHookCalls,
	}}
}

// failedStartFindings returns the finding of a Start with no deadline that answered startErr, none when it is nil.
func failedStartFindings(startErr error, stepBudget time.Duration) []Finding {
	problem := callProblem("Start with a context that has no deadline", startErr, stepBudget)
	if problem == "" {
		return nil
	}
	return []Finding{{Rule: plugintest.RuleStartStopAgain, Problem: problem, Fix: fixStartWithSiteContext}}
}

// stopAfterFailedStartFindings stops plugin after a failed Start and returns the finding of a Stop that failed.
func stopAfterFailedStartFindings(plugin sdk.Plugin, stepBudget time.Duration) []Finding {
	problem := callProblem("Stop after the failed Start", errorOfCall(stepBudget, plugin.Stop), stepBudget)
	if problem == "" {
		return nil
	}
	return []Finding{{Rule: plugintest.RuleStartStopAgain, Problem: problem, Fix: fixStopAfterFailedStart}}
}
