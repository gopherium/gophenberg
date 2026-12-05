// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// ruleHookCalls is the rule that each hook method the plugin lists answers a plain page or change in time.
	ruleHookCalls = "hook-calls"
	// fixHookCalls is the fix of a hook method that panicked or did not return in time.
	fixHookCalls = "Let each hook method answer any page or change the site passes with no panic, " +
		"returning by the time its context ends."
	// fixStopAfterHookCalls is the fix of a Stop that panicked, answered an error or did not return after the hook calls.
	fixStopAfterHookCalls = "Let Stop release what Start and the hook methods opened, " +
		"and return nil by the time its context ends."
)

// hookCall is one hook the site fires: its name, its method, what the kit passes it and its call on a plugin.
type hookCall struct {
	name         string
	method       string
	argumentText string
	callOn       func(plugin sdk.Plugin) func(context.Context) error
}

// siteHookCalls lists the call of each hook the site fires.
var siteHookCalls = []hookCall{
	{name: sdk.HeadTagsHook, method: "HeadTags", argumentText: "a plain page", callOn: headTagsCall},
	{name: sdk.ContentChangedHook, method: "ContentChanged", argumentText: "a plain change", callOn: contentChangedCall},
}

// listedHookCall is the call of one hook method a plugin has and lists: the method, what the kit passes it, the call.
type listedHookCall struct {
	method       string
	argumentText string
	call         func(context.Context) error
}

// listedHookCalls returns the call of each hook of the site that plugin lists in listed and has the method of.
func listedHookCalls(plugin sdk.Plugin, listed []string) []listedHookCall {
	var calls []listedHookCall
	for _, hook := range siteHookCalls {
		call := hook.callOn(plugin)
		if call != nil && slices.Contains(listed, hook.name) {
			calls = append(calls, listedHookCall{method: hook.method, argumentText: hook.argumentText, call: call})
		}
	}
	return calls
}

// headTagsCall returns the call of the HeadTags method of plugin on a plain page, nil when plugin has none.
func headTagsCall(plugin sdk.Plugin) func(context.Context) error {
	contributor, isContributor := plugin.(sdk.HeadContributor)
	if !isContributor {
		return nil
	}
	return func(ctx context.Context) error {
		_, err := contributor.HeadTags(ctx, homeListingPage())
		return err
	}
}

// contentChangedCall returns the call of the ContentChanged method of plugin on a plain change, nil when it has none.
func contentChangedCall(plugin sdk.Plugin) func(context.Context) error {
	listener, isListener := plugin.(sdk.ContentListener)
	if !isListener {
		return nil
	}
	return func(ctx context.Context) error {
		return listener.ContentChanged(ctx, publishedPostChange())
	}
}

// homeListingPage returns the page the kit passes a HeadTags method: the home listing of a site named Gophenberg.
func homeListingPage() sdk.PageMeta {
	return sdk.PageMeta{Kind: sdk.PageArchive, Type: "post", Path: "/", Page: 1, SiteTitle: "Gophenberg"}
}

// publishedPostChange returns the change the kit passes a ContentChanged method: a post published for the first time.
func publishedPostChange() sdk.ContentChange {
	publishTime := time.Date(2026, time.January, 5, 9, 0, 0, 0, time.UTC)
	return sdk.ContentChange{Kind: sdk.Published, Item: sdk.Item{
		ID: sdk.ID{0x01}, Type: "post", Path: "hello-world", Slug: "hello-world", Title: "Hello world",
		Excerpt: "A first post.", Content: "<p>A first post.</p>", PublishedAt: publishTime, UpdatedAt: publishTime,
	}}
}

// hookCallFindings calls each hook method plugin lists in listed once and returns the findings under hook-calls.
func hookCallFindings(plugin sdk.Plugin, listed []string, stepBudget time.Duration) []Finding {
	var findings []Finding
	for _, call := range listedHookCalls(plugin, listed) {
		if problem := call.problem(stepBudget); problem != "" {
			findings = append(findings, Finding{Rule: ruleHookCalls, Problem: problem, Fix: fixHookCalls})
		}
	}
	return findings
}

// problem makes the call within stepBudget and returns how it broke the rule hook-calls, or "" when it kept it.
func (c listedHookCall) problem(stepBudget time.Duration) string {
	err := errorOfCall(stepBudget, c.call)
	var panicErr *panicError
	switch {
	case errors.As(err, &panicErr):
		return fmt.Sprintf("%s panicked on %s: %s", c.method, c.argumentText, panicErr.text)
	case errors.Is(err, errOverBudget):
		return fmt.Sprintf("%s did not return within %s on %s", c.method, stepBudget, c.argumentText)
	default:
		return ""
	}
}

// stopAfterHookCallsFindings stops plugin and returns the finding of a Stop that broke its promise after a hook call.
func stopAfterHookCallsFindings(plugin sdk.Plugin, manifestHooks []string, stepBudget time.Duration) []Finding {
	problem := stopAfterHookCallsProblem(errorOfCall(stepBudget, plugin.Stop), stepBudget)
	if problem == "" || len(listedHookCalls(plugin, manifestHooks)) == 0 {
		return nil
	}
	return []Finding{{Rule: ruleHookCalls, Problem: problem, Fix: fixStopAfterHookCalls}}
}

// stopAfterHookCallsProblem returns how a Stop after the hook calls that answered err broke its promise, or "".
func stopAfterHookCallsProblem(err error, stepBudget time.Duration) string {
	var panicErr *panicError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &panicErr):
		return "Stop after the hook calls panicked: " + panicErr.text
	case errors.Is(err, errOverBudget):
		return fmt.Sprintf("Stop after the hook calls did not return within %s", stepBudget)
	default:
		return "Stop after the hook calls answered the error: " + err.Error()
	}
}
