// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// headlinesDir is the folder of the feed-shaped headlines plugin, listing both hooks and a text and a count setting.
const headlinesDir = "testdata/headlines"

// pluginFaults are the ways a test makes a fixture plugin break a rule, each nil while the plugin keeps that rule.
type pluginFaults struct {
	start          func(plugin *fixturePlugin, ctx context.Context) error
	stop           func(plugin *fixturePlugin) error
	routes         func() http.Handler
	headTags       func(plugin *fixturePlugin, ctx context.Context) error
	contentChanged func(plugin *fixturePlugin, ctx context.Context) error
}

// fixturePlugin is a plugin the kit's tests register: it keeps every rule unless its faults say how it breaks one.
type fixturePlugin struct {
	id         string
	deps       sdk.Deps
	faults     pluginFaults
	startCount int
	stopCount  int
	startCtx   context.Context
	pages      []sdk.PageMeta
	changes    []sdk.ContentChange
}

// ID returns the id the fixture was given.
func (p *fixturePlugin) ID() string {
	return p.id
}

// Start counts the start, keeps its context and answers the fault of Start, nil when it has none.
func (p *fixturePlugin) Start(ctx context.Context) error {
	p.startCount++
	p.startCtx = ctx
	if p.faults.start == nil {
		return nil
	}
	return p.faults.start(p, ctx)
}

// Stop counts the stop and answers the fault of Stop, nil when it has none.
func (p *fixturePlugin) Stop(context.Context) error {
	p.stopCount++
	if p.faults.stop == nil {
		return nil
	}
	return p.faults.stop(p)
}

// Routes answers the handler of the routes fault, or one that answers every request with not found.
func (p *fixturePlugin) Routes() http.Handler {
	if p.faults.routes != nil {
		return p.faults.routes()
	}
	return http.NotFoundHandler()
}

// PublicPaths returns the one address the fixture serves without a session.
func (p *fixturePlugin) PublicPaths() []string {
	return []string{"/headlines.xml"}
}

// hookMethodsPlugin is a fixture plugin that also adds head tags and hears content changes, reading its settings.
type hookMethodsPlugin struct {
	*fixturePlugin
}

// HeadTags keeps the page and answers a link titled with the setting title, or the fault of HeadTags.
func (p hookMethodsPlugin) HeadTags(ctx context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
	p.pages = append(p.pages, page)
	if p.faults.headTags != nil {
		return nil, p.faults.headTags(p.fixturePlugin, ctx)
	}
	title := sdk.Attr{Key: "title", Value: p.deps.Settings.Text("title")}
	return []sdk.HeadTag{{Tag: "link", Attrs: []sdk.Attr{title}}}, nil
}

// ContentChanged keeps the change and reads the setting items, or answers the fault of ContentChanged.
func (p hookMethodsPlugin) ContentChanged(ctx context.Context, change sdk.ContentChange) error {
	p.changes = append(p.changes, change)
	if p.faults.contentChanged != nil {
		return p.faults.contentChanged(p.fixturePlugin, ctx)
	}
	p.deps.Settings.Count("items")
	return nil
}

// constantIDPlugin is a plugin whose methods read nothing through the pointer, so a nil one calls itself events.
type constantIDPlugin struct{}

// ID returns the id of the events plugin, even on a nil pointer.
func (*constantIDPlugin) ID() string {
	return "events"
}

// Start answers nil, even on a nil pointer.
func (*constantIDPlugin) Start(context.Context) error {
	return nil
}

// Stop answers nil, even on a nil pointer.
func (*constantIDPlugin) Stop(context.Context) error {
	return nil
}

// registerNilConstantIDPlugin answers a nil *constantIDPlugin as the plugin, with no error.
func registerNilConstantIDPlugin(sdk.Deps) (sdk.Plugin, error) {
	var nilPlugin *constantIDPlugin
	return nilPlugin, nil
}

// panicWhenStartContextEnded is the fault of a hook method that panics once the context its plugin's Start got ended.
func panicWhenStartContextEnded(plugin *fixturePlugin, _ context.Context) error {
	if plugin.startCtx.Err() != nil {
		panic("the context of Start ended")
	}
	return nil
}

// nilPointerErrorAfterStart is the fault of a Stop that answers a nil error pointer once its plugin started.
func nilPointerErrorAfterStart(plugin *fixturePlugin) error {
	if plugin.startCount == 0 {
		return nil
	}
	return nilPointerError()
}

// fixtures registers fixture plugins that call themselves id and break the rules faults say, and keeps each one.
type fixtures struct {
	id             string
	hasHookMethods bool
	faults         pluginFaults
	mu             sync.Mutex
	plugins        []*fixturePlugin
}

// register answers a new fixture plugin over deps, one with hook methods when the fixtures have them.
func (f *fixtures) register(deps sdk.Deps) (sdk.Plugin, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	plugin := &fixturePlugin{id: f.id, deps: deps, faults: f.faults}
	f.plugins = append(f.plugins, plugin)
	if f.hasHookMethods {
		return hookMethodsPlugin{plugin}, nil
	}
	return plugin, nil
}

// registeredPlugins returns each plugin the fixtures registered so far, in order.
func (f *fixtures) registeredPlugins() []*fixturePlugin {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.plugins)
}

// events returns fixtures of the events plugin, which calls no hook, with faults.
func events(faults pluginFaults) *fixtures {
	return &fixtures{id: "events", faults: faults}
}

// headlines returns fixtures of the headlines plugin, which has both hook methods of the site, with faults.
func headlines(faults pluginFaults) *fixtures {
	return &fixtures{id: "headlines", hasHookMethods: true, faults: faults}
}

// findingsUnder returns the findings of findings under rule, in order.
func findingsUnder(findings []Finding, rule string) []Finding {
	var ruleFindings []Finding
	for _, finding := range findings {
		if finding.Rule == rule {
			ruleFindings = append(ruleFindings, finding)
		}
	}
	return ruleFindings
}

// problemsOf returns the problem of each finding, in order.
func problemsOf(findings []Finding) []string {
	problems := make([]string, len(findings))
	for i, finding := range findings {
		problems[i] = finding.Problem
	}
	return problems
}

// assertProblems fails t unless findings are exactly the findings under rule with problems, in order.
func assertProblems(t *testing.T, findings []Finding, rule string, problems ...string) {
	t.Helper()
	if got := problemsOf(findings); !slices.Equal(got, problems) {
		t.Errorf("the findings are %v, want only these under %s: %q", findings, rule, problems)
		return
	}
	if ruleFindings := findingsUnder(findings, rule); len(ruleFindings) != len(findings) {
		t.Errorf("the findings are %v, want each under %s", findings, rule)
	}
}
