// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"

	"github.com/gopherium/gophenberg/sdk"
)

// errNotThePlugin is why the kit runs no further a plugin whose Register answered none, or one with another id.
var errNotThePlugin = errors.New("sdktest: Register answered no plugin, or one that calls itself by another id")

// siteRunFindings returns the findings of one more plugin registered, started and stopped as the site does it.
func (r *pluginRun) siteRunFindings(register RegisterFunc) []Finding {
	plugin, err := r.pluginFromRegister(register)
	if err != nil {
		return nil
	}
	return append(hooksListedFindings(plugin, r.manifest), r.startToStopFindings(plugin)...)
}

// pluginFromRegister returns a new plugin from register over closed fakes, or why it is none the site would keep.
func (r *pluginRun) pluginFromRegister(register RegisterFunc) (sdk.Plugin, error) {
	deps, manifestID := r.newDeps(), r.manifest.ID
	var plugin sdk.Plugin
	err := errorOfCall(r.kitSettings.stepBudget, func(context.Context) error {
		var registerErr error
		plugin, registerErr = registerOverClosedFakes(r.checkedRegister(register))(deps)
		if registerErr != nil {
			return registerErr
		}
		return checkPluginID(plugin, manifestID)
	})
	if err != nil {
		return nil, err
	}
	return plugin, nil
}

// checkPluginID rejects plugin when it is nil or calls itself by an id other than manifestID.
func checkPluginID(plugin sdk.Plugin, manifestID string) error {
	if plugin == nil || plugin.ID() != manifestID {
		return errNotThePlugin
	}
	return nil
}

// startToStopFindings starts plugin, returns the findings of its goroutines, its hook calls and the Stop after them.
func (r *pluginRun) startToStopFindings(plugin sdk.Plugin) []Finding {
	runCtx, endRun := context.WithCancel(context.Background())
	defer endRun()
	labelValue := newStartLabelValue()
	err := errorOfCall(r.kitSettings.stepBudget, func(context.Context) error {
		return startWithLabel(runCtx, plugin, labelValue)
	})
	if err != nil {
		return nil
	}
	findings := r.standingGoroutineFindings(labelValue)
	findings = append(findings, hookCallFindings(plugin, r.manifest.Hooks, r.kitSettings.stepBudget)...)
	endRun()
	return append(findings, stopAfterHookCallsFindings(plugin, r.manifest.Hooks, r.kitSettings.stepBudget)...)
}
