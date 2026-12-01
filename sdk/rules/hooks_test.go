// SPDX-License-Identifier: Apache-2.0

package rules

import (
	"context"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// hooklessPlugin is a plugin that implements no hook.
type hooklessPlugin struct{}

// ID returns the plugin's id.
func (hooklessPlugin) ID() string { return "notes" }

// Start starts nothing.
func (hooklessPlugin) Start(context.Context) error { return nil }

// Stop stops nothing.
func (hooklessPlugin) Stop(context.Context) error { return nil }

// headTagsPlugin is a plugin that implements the head tags hook.
type headTagsPlugin struct{ hooklessPlugin }

// HeadTags adds no tag.
func (headTagsPlugin) HeadTags(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) { return nil, nil }

// contentListenerPlugin is a plugin that implements the content changed hook.
type contentListenerPlugin struct{ hooklessPlugin }

// ContentChanged hears the change and does nothing.
func (contentListenerPlugin) ContentChanged(context.Context, sdk.ContentChange) error { return nil }

func TestCheckHooksPassesAPluginWhoseListedHooksMatchItsMethods(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		plugin  sdk.Plugin
		listed  []string
		defined []string
	}{
		"no hook and no method":        {plugin: hooklessPlugin{}},
		"a listed hook and its method": {plugin: headTagsPlugin{}, listed: []string{sdk.HeadTagsHook}},
		"the content hook and its method": {
			plugin: contentListenerPlugin{}, listed: []string{sdk.ContentChangedHook},
		},
		"a hook another plugin defines": {
			plugin: hooklessPlugin{}, listed: []string{"forum.badges"}, defined: []string{"forum.badges"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := CheckHooks(tc.plugin, tc.listed, tc.defined); err != nil {
				t.Errorf("CheckHooks() = %v, want no error", err)
			}
		})
	}
}

func TestCheckHooksRejectsAPluginWhoseListedHooksDifferFromItsMethods(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		plugin sdk.Plugin
		listed []string
		want   string
	}{
		"a listed hook with no method": {
			plugin: hooklessPlugin{}, listed: []string{sdk.HeadTagsHook},
			want: "lists public.head-tags but has no HeadTags method",
		},
		"a method whose hook is not listed": {
			plugin: headTagsPlugin{},
			want:   "has a HeadTags method but does not list public.head-tags",
		},
		"a hook nobody defines": {
			plugin: hooklessPlugin{}, listed: []string{"public.head-tag"},
			want: "lists public.head-tag, a hook neither the site nor a plugin defines",
		},
		"a hook listed twice": {
			plugin: headTagsPlugin{}, listed: []string{sdk.HeadTagsHook, sdk.HeadTagsHook},
			want: "lists public.head-tags twice",
		},
		"every problem at once": {
			plugin: headTagsPlugin{}, listed: []string{"public.head-tag", "public.head-tag"},
			want: "lists public.head-tag, a hook neither the site nor a plugin defines\n" +
				"lists public.head-tag twice\nhas a HeadTags method but does not list public.head-tags",
		},
		"the content hook listed with no method": {
			plugin: hooklessPlugin{}, listed: []string{sdk.ContentChangedHook},
			want: "lists content.changed but has no ContentChanged method",
		},
		"the content method with the hook not listed": {
			plugin: contentListenerPlugin{},
			want:   "has a ContentChanged method but does not list content.changed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := CheckHooks(tc.plugin, tc.listed, nil); err == nil || err.Error() != tc.want {
				t.Errorf("CheckHooks() = %v, want %q", err, tc.want)
			}
		})
	}
}
