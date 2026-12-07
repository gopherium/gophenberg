// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"errors"
	"fmt"
	"slices"

	"github.com/gopherium/gophenberg/sdk"
)

// hook is one hook the site fires: the name a plugin lists, the method it needs and the check that it has it.
type hook struct {
	name            string
	method          string
	isImplementedBy func(sdk.Plugin) bool
}

// siteHooks lists every hook the site fires.
var siteHooks = []hook{
	{name: sdk.HeadTagsHook, method: "HeadTags", isImplementedBy: isImplementedBy[sdk.HeadContributor]},
	{name: sdk.ContentChangedHook, method: "ContentChanged", isImplementedBy: isImplementedBy[sdk.ContentListener]},
}

// isImplementedBy reports whether plugin implements the interface C.
func isImplementedBy[C any](plugin sdk.Plugin) bool {
	_, ok := plugin.(C)
	return ok
}

// CheckHooks rejects a hook listed twice, one the plugin has no method for or nobody defines, and an unlisted method.
func CheckHooks(plugin sdk.Plugin, listed, defined []string) error {
	rejections := make([]error, 0, len(listed)+len(siteHooks))
	for i := range listed {
		rejections = append(rejections, checkListedAt(plugin, listed, i, defined))
	}
	return errors.Join(append(rejections, unlistedHookErrors(plugin, listed)...)...)
}

// checkListedAt rejects the hook the plugin lists at i when it listed it before, lacks its method or nobody defines it.
func checkListedAt(plugin sdk.Plugin, listed []string, i int, defined []string) error {
	name := listed[i]
	if slices.Contains(listed[:i], name) {
		return fmt.Errorf("lists %s twice", name)
	}
	return checkListedHook(plugin, name, defined)
}

// unlistedHookErrors returns an error for each hook the plugin has the method of but does not list.
func unlistedHookErrors(plugin sdk.Plugin, listed []string) []error {
	var rejections []error
	for _, h := range siteHooks {
		if h.isImplementedBy(plugin) && !slices.Contains(listed, h.name) {
			rejections = append(rejections, fmt.Errorf("has a %s method but does not list %s", h.method, h.name))
		}
	}
	return rejections
}

// checkListedHook rejects the hook name a plugin lists when the plugin lacks its method or nobody defines it.
func checkListedHook(plugin sdk.Plugin, name string, defined []string) error {
	for _, h := range siteHooks {
		if h.name != name {
			continue
		}
		if h.isImplementedBy(plugin) {
			return nil
		}
		return fmt.Errorf("lists %s but has no %s method", name, h.method)
	}
	if slices.Contains(defined, name) {
		return nil
	}
	return fmt.Errorf("lists %s, a hook neither the site nor a plugin defines", name)
}
