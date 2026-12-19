// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/gopherium/framework/goncierge"
	"github.com/gopherium/framework/pluginkit"

	"github.com/gopherium/gophenberg/internal/definitions"
	"github.com/gopherium/gophenberg/internal/pluginhooks"
	"github.com/gopherium/gophenberg/internal/role"
	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// registrations lists every compiled plugin's id and Register function, in the order the wiring holds them.
type registrations = []pluginkit.Registration[sdk.Deps, sdk.Plugin]

// pausedLine is the warning serve logs for each plugin a start pauses.
const pausedLine = "plugin paused"

// slowStartLine is the warning serve logs for each plugin whose Start ran past its budget.
const slowStartLine = "plugin started slower than its budget"

// recordFailureLine is the warning serve logs for each plugin whose files ran but whose new version was not recorded.
const recordFailureLine = "plugin migration version not recorded"

const (
	// stepTypes is the declaration of a plugin's content types, a step only this site runs.
	stepTypes pluginkit.Step = "types"
	// stepHooks is the check of a plugin's listed hooks against its methods, a step only this site runs.
	stepHooks pluginkit.Step = "hooks"
)

// pluginStart is what one start of the plugins left: a host over each tried plugin, the started ones' routes and hooks.
type pluginStart struct {
	host        *pluginkit.Host
	routes      map[string]http.Handler
	publicPaths map[string][]string
	hooks       *pluginhooks.Set
	walked      definitions.Walked
}

// declaredPlugins is what the declaring steps of one start kept: the plugins that passed, the types walked, routes.
type declaredPlugins struct {
	kept   []sdk.Plugin
	walked definitions.Walked
	routes pluginkit.RoutesOutcome
}

// pluginPauser pauses the plugins one start fails on through its records, logging each and keeping their ids.
type pluginPauser struct {
	records   *pluginkit.Boot
	logger    *slog.Logger
	pausedIDs []string
}

// startPlugins registers, declares and starts the plugins the records let in, pausing each one that fails.
func (b boot) startPlugins(ctx context.Context, plugins registrations) (pluginStart, error) {
	startOutcome := pluginStart{host: pluginkit.NewHost()}
	pauser, registeredPlugins, err := b.registerPlugins(ctx, plugins)
	if err != nil {
		return startOutcome, err
	}
	declareOutcome, err := b.declarePlugins(ctx, pauser, role.Core(), registeredPlugins)
	if err != nil {
		return startOutcome, err
	}
	host, err := hostOf(declareOutcome.kept, b.siteStores.pluginMigrationOptions(b.logger))
	if err != nil {
		return startOutcome, err
	}
	startOutcome.host, startOutcome.walked = host, declareOutcome.walked
	runningPlugins, err := b.startEachPlugin(ctx, pauser, startOutcome.host, declareOutcome.kept)
	startOutcome.routes, startOutcome.publicPaths = servedRoutes(declareOutcome.routes, runningPlugins)
	pauser.mark(declareOutcome.walked)
	if err != nil {
		return startOutcome, err
	}
	startOutcome.hooks, err = pluginhooks.New(runningPlugins, b.settings.hookSettings(), b.logger)
	return startOutcome, err
}

// hookSettings returns the values every plugin hook runs under.
func (c runConfig) hookSettings() pluginhooks.Settings {
	return pluginhooks.Settings{
		Budget: c.pluginHookBudget, SaveBudget: c.pluginHookSaveBudget, TimedFirings: c.pluginHookTimedFirings,
	}
}

// registerPlugins reads the plugin records, then registers each plugin they let in, pausing each that fails.
func (b boot) registerPlugins(ctx context.Context, plugins registrations) (*pluginPauser, []sdk.Plugin, error) {
	records, err := pluginkit.NewBoot(ctx, b.siteStores.pluginRecords)
	if err != nil {
		return nil, nil, err
	}
	outcome, err := pluginkit.Register(ctx, records, b.siteStores.checked(plugins), b.siteStores.depsFor)
	if err != nil {
		return nil, nil, err
	}
	pauser := &pluginPauser{records: records, logger: b.logger}
	pauser.logFailures(outcome.Failed)
	return pauser, outcome.Registered, nil
}

// declarePlugins grants coreRoles, then plugin roles, types, hooks and routes, pausing failures, and lends a share.
func (b boot) declarePlugins(
	ctx context.Context, pauser *pluginPauser, coreRoles []goncierge.Role, registeredPlugins []sdk.Plugin,
) (declaredPlugins, error) {
	if err := declareRoles(b.siteStores.roles, coreRoles, nil); err != nil {
		return declaredPlugins{}, err
	}
	pluginsWithRoles, err := pauser.keep(ctx, registeredPlugins, pluginkit.StepRoles, func(plugin sdk.Plugin) error {
		return declarePlugin(b.siteStores.roles, plugin)
	})
	if err != nil {
		return declaredPlugins{}, err
	}
	declareOutcome := declaredPlugins{walked: definitions.Walked{}}
	pluginsWithTypes, err := pauser.keep(ctx, pluginsWithRoles, stepTypes, func(plugin sdk.Plugin) error {
		return b.declarePluginTypes(ctx, plugin, declareOutcome.walked)
	})
	if err != nil {
		return declaredPlugins{}, err
	}
	pluginsWithHooks, err := pauser.keep(ctx, pluginsWithTypes, stepHooks, func(plugin sdk.Plugin) error {
		return rules.CheckHooks(plugin, b.manifestHooks.byPlugin[plugin.ID()], b.manifestHooks.defined)
	})
	if err != nil {
		return declaredPlugins{}, err
	}
	if declareOutcome.kept, declareOutcome.routes, err = pauser.routed(ctx, pluginsWithHooks); err != nil {
		return declaredPlugins{}, err
	}
	if err := b.siteStores.openLane(len(declareOutcome.kept)); err != nil {
		return declaredPlugins{}, err
	}
	b.siteStores.accounts.Open()
	return declareOutcome, nil
}

// servedRoutes returns the routes and public paths read for the running plugins only.
func servedRoutes(read pluginkit.RoutesOutcome, running []sdk.Plugin) (map[string]http.Handler, map[string][]string) {
	routes, public := map[string]http.Handler{}, map[string][]string{}
	for _, plugin := range running {
		id := plugin.ID()
		if handler, ok := read.Routes[id]; ok {
			routes[id] = handler
		}
		if paths, ok := read.PublicPaths[id]; ok {
			public[id] = paths
		}
	}
	return routes, public
}

// startEachPlugin starts each kept plugin on its own, pauses each that fails and answers the ones that started.
func (b boot) startEachPlugin(
	ctx context.Context, pauser *pluginPauser, host *pluginkit.Host, keptPlugins []sdk.Plugin,
) ([]sdk.Plugin, error) {
	outcome, err := host.StartEach(ctx)
	if err := errors.Join(err, pauser.records.Started(ctx, outcome)); err != nil {
		return nil, err
	}
	pauser.logFailures(outcome.Failed)
	b.warnSlow(outcome.Started)
	for _, id := range pauser.pausedIDs {
		b.siteStores.roles.Withdraw(id)
	}
	if err := checkDefaultRole(b.siteStores.roles, b.siteStores.defaultRole, pauser.pausedIDs); err != nil {
		return nil, err
	}
	return startedOf(keptPlugins, outcome.Started), nil
}

// warnSlow logs each started plugin whose Start ran past the budget the settings name.
func (b boot) warnSlow(started []pluginkit.StartedPlugin) {
	budget := b.settings.pluginStartBudget
	for _, plugin := range started {
		if plugin.Took > budget {
			b.logger.Warn(slowStartLine, "plugin", plugin.ID, "took", plugin.Took, "budget", budget)
		}
	}
}

// startedOf returns the kept plugins that started, in their order.
func startedOf(kept []sdk.Plugin, started []pluginkit.StartedPlugin) []sdk.Plugin {
	return slices.DeleteFunc(slices.Clone(kept), func(plugin sdk.Plugin) bool {
		return !slices.ContainsFunc(started, func(held pluginkit.StartedPlugin) bool { return held.ID == plugin.ID() })
	})
}

// logFailures logs each failure, keeping the id of each plugin the records paused, never of one whose record failed.
func (p *pluginPauser) logFailures(failures []pluginkit.Failure) {
	for _, failure := range failures {
		if failure.Step == pluginkit.StepRecord {
			p.logger.Warn(recordFailureLine, "plugin", failure.ID, "error", failure.Err)
			continue
		}
		p.logPause(failure)
	}
}

// keep runs step on each plugin, answering the ones it passed and pausing each it failed at that step.
func (p *pluginPauser) keep(
	ctx context.Context, plugins []sdk.Plugin, step pluginkit.Step, run func(sdk.Plugin) error,
) ([]sdk.Plugin, error) {
	keptPlugins := make([]sdk.Plugin, 0, len(plugins))
	for _, plugin := range plugins {
		failure := stepOf(plugin.ID(), step, func() error { return run(plugin) })
		if failure.Err == nil {
			keptPlugins = append(keptPlugins, plugin)
			continue
		}
		if err := p.pause(ctx, failure); err != nil {
			return nil, err
		}
	}
	return keptPlugins, nil
}

// routed reads each plugin's routes, pausing each whose routes fail to load, and answers the rest and what it read.
func (p *pluginPauser) routed(
	ctx context.Context, plugins []sdk.Plugin,
) ([]sdk.Plugin, pluginkit.RoutesOutcome, error) {
	routesOutcome := pluginkit.RoutesEach(plugins)
	for _, failure := range routesOutcome.Failed {
		if err := p.pause(ctx, failure); err != nil {
			return nil, routesOutcome, err
		}
	}
	keptPlugins := slices.DeleteFunc(slices.Clone(plugins), func(plugin sdk.Plugin) bool {
		return slices.ContainsFunc(routesOutcome.Failed, func(failure pluginkit.Failure) bool {
			return failure.ID == plugin.ID()
		})
	})
	return keptPlugins, routesOutcome, nil
}

// pause pauses the plugin the failure names through the records, then logs the pause and keeps its id.
func (p *pluginPauser) pause(ctx context.Context, failure pluginkit.Failure) error {
	if err := p.records.Pause(ctx, failure); err != nil {
		return err
	}
	p.logPause(failure)
	return nil
}

// stepOf runs the step of the plugin id, answering its failure, or one with no Err when the step passed.
func stepOf(id string, step pluginkit.Step, run func() error) (failure pluginkit.Failure) {
	failure = pluginkit.Failure{ID: id, Step: step}
	defer func() {
		if caught := recover(); caught != nil {
			failure.Panicked, failure.Reason = true, fmt.Sprintf("panicked: %v", caught)
			failure.Err = fmt.Errorf("plugin %s %s %s", id, step, failure.Reason)
		}
	}()
	if err := run(); err != nil {
		failed := &stepError{front: fmt.Sprintf("plugin %s %s: ", id, step), text: fmt.Sprint(err), err: err}
		failure.Err, failure.Reason = failed, failed.text
	}
	return failure
}

// stepError is the error a plugin's step returned, its text read once and kept apart from the plugin id and the step.
type stepError struct {
	front string
	text  string
	err   error
}

// Error returns the text with the plugin id and the step in front, as the log line prints it.
func (e *stepError) Error() string {
	return e.front + e.text
}

// Unwrap returns the error the step returned.
func (e *stepError) Unwrap() error {
	return e.err
}

// mark marks each plugin the start paused as paused in declarationsByPlugin.
func (p *pluginPauser) mark(declarationsByPlugin definitions.Walked) {
	for _, id := range p.pausedIDs {
		declaration := declarationsByPlugin[id]
		declaration.Paused = true
		declarationsByPlugin[id] = declaration
	}
}

// logPause logs the pause the failure names, with its whole error, and keeps the paused plugin's id.
func (p *pluginPauser) logPause(failure pluginkit.Failure) {
	p.logger.Warn(pausedLine, "plugin", failure.ID, "step", string(failure.Step), "error", failure.Err)
	p.pausedIDs = append(p.pausedIDs, failure.ID)
}

// declarePluginTypes hands a declaring plugin a registrar over the types, noting its walk and what it could not claim.
func (b boot) declarePluginTypes(
	ctx context.Context, plugin sdk.Plugin, declarationsByPlugin definitions.Walked,
) error {
	declarer, ok := plugin.(sdk.TypeDeclarer)
	if !ok {
		return nil
	}
	registrar := definitions.New(b.siteStores.registry, plugin.ID())
	if err := declarer.DeclareTypes(ctx, registrar); err != nil {
		return err
	}
	declarationsByPlugin[plugin.ID()] = definitions.Walk{
		Declared: registrar.Declared(), Skipped: registrar.Skipped(), Kept: registrar.Kept(),
	}
	if keptDefinitions := registrar.Kept(); len(keptDefinitions) > 0 {
		b.logger.Warn("plugin declarations kept as they stand, the site's content holds them",
			"plugin", plugin.ID(), "keys", keptDefinitions)
	}
	if skippedDefinitions := registrar.Skipped(); len(skippedDefinitions) > 0 {
		b.logger.Warn("plugin declarations skipped, another owner holds the key",
			"plugin", plugin.ID(), "keys", skippedDefinitions)
	}
	return nil
}

// pausedNote returns the tail of an error naming the plugins a start paused, empty when it paused none.
func pausedNote(paused []string) string {
	if len(paused) == 0 {
		return ""
	}
	return ", and this start paused " + strings.Join(paused, ", ")
}
