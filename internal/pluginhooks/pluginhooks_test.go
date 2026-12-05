// SPDX-License-Identifier: Apache-2.0

package pluginhooks_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/gophenberg/internal/pluginhooks"
	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// minuteBudgetSettings are hook settings no test plugin runs out of.
var minuteBudgetSettings = pluginhooks.Settings{Budget: time.Minute, SaveBudget: time.Minute, TimedFirings: 20}

// headTags is what a test plugin answers when asked for the head tags of a page.
type headTags = func(ctx context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error)

// hooklessPlugin is a plugin that implements no hook.
type hooklessPlugin struct{ id string }

// ID returns the plugin's id.
func (p hooklessPlugin) ID() string { return p.id }

// Start starts nothing.
func (hooklessPlugin) Start(context.Context) error { return nil }

// Stop stops nothing.
func (hooklessPlugin) Stop(context.Context) error { return nil }

// headTagsPlugin is a plugin that adds the head tags its function answers.
type headTagsPlugin struct {
	hooklessPlugin
	tags headTags
}

// HeadTags answers what the plugin's function answers for the page.
func (h headTagsPlugin) HeadTags(ctx context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
	return h.tags(ctx, page)
}

// headTagsPluginOf returns a plugin under id that adds the head tags tags answers.
func headTagsPluginOf(id string, tags headTags) headTagsPlugin {
	return headTagsPlugin{hooklessPlugin: hooklessPlugin{id: id}, tags: tags}
}

// idMetaTagPlugin returns a plugin under id that adds one meta tag carrying its id.
func idMetaTagPlugin(id string) headTagsPlugin {
	return headTagsPluginOf(id, func(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) {
		return []sdk.HeadTag{idMetaTagOf(id)}, nil
	})
}

// idMetaTagOf returns the meta tag carrying id that idMetaTagPlugin adds for the plugin under id.
func idMetaTagOf(id string) sdk.HeadTag {
	return sdk.HeadTag{Tag: "meta", Attrs: []sdk.Attr{{Key: "name", Value: id + "-mark"}}}
}

// hookSetAndLogUnder returns the hook set over plugins under settings and the log it writes to.
func hookSetAndLogUnder(
	t *testing.T, settings pluginhooks.Settings, plugins ...sdk.Plugin,
) (*pluginhooks.Set, *bytes.Buffer) {
	t.Helper()
	logBuffer := &bytes.Buffer{}
	set, err := pluginhooks.New(plugins, settings, slog.New(slog.NewTextHandler(logBuffer, nil)))
	if err != nil {
		t.Fatalf("New() = %v, want the hooks built", err)
	}
	return set, logBuffer
}

// hookSetAndLog returns the hook set over plugins under minuteBudgetSettings and the log it writes to.
func hookSetAndLog(t *testing.T, plugins ...sdk.Plugin) (*pluginhooks.Set, *bytes.Buffer) {
	t.Helper()
	return hookSetAndLogUnder(t, minuteBudgetSettings, plugins...)
}

// loggedLine fails the test unless the log carries line.
func loggedLine(t *testing.T, logged *bytes.Buffer, line string) {
	t.Helper()
	if !strings.Contains(logged.String(), line) {
		t.Errorf("the log %q, want %q among it", logged, line)
	}
}

// everyHookPlugin is a plugin that implements every hook the site fires.
type everyHookPlugin struct{}

// ID returns the plugin's id.
func (everyHookPlugin) ID() string { return "events" }

// Start starts nothing.
func (everyHookPlugin) Start(context.Context) error { return nil }

// Stop stops nothing.
func (everyHookPlugin) Stop(context.Context) error { return nil }

// HeadTags adds no tag.
func (everyHookPlugin) HeadTags(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) {
	return nil, nil
}

// ContentChanged hears the change and does nothing.
func (everyHookPlugin) ContentChanged(context.Context, sdk.ContentChange) error { return nil }

func TestNewFiresTheHooksTheSDKRulesAccept(t *testing.T) {
	t.Parallel()

	plugin := everyHookPlugin{}
	set, err := pluginhooks.New([]sdk.Plugin{plugin}, minuteBudgetSettings, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("New() = %v, want the hooks built", err)
	}

	if !set.Heads() || !set.Listens() {
		t.Errorf("Heads() = %v and Listens() = %v, want both for a plugin with every hook method",
			set.Heads(), set.Listens())
	}
	if err := rules.CheckHooks(plugin, []string{sdk.HeadTagsHook, sdk.ContentChangedHook}, nil); err != nil {
		t.Errorf("rules.CheckHooks() with both hooks listed = %v, want no error", err)
	}
	want := "has a HeadTags method but does not list public.head-tags\n" +
		"has a ContentChanged method but does not list content.changed"
	if err := rules.CheckHooks(plugin, nil, nil); err == nil || err.Error() != want {
		t.Errorf("rules.CheckHooks() with no hook listed = %v, want %q", err, want)
	}
}

func TestNewRejectsSettingsAHookCannotRunUnder(t *testing.T) {
	t.Parallel()

	_, err := pluginhooks.New(nil, pluginhooks.Settings{TimedFirings: 20}, slog.New(slog.DiscardHandler))

	if err == nil || !strings.Contains(err.Error(), "the budget must stand above zero") {
		t.Errorf("New() = %v, want the empty budget rejected", err)
	}
}

func TestANilSetAddsNoHeadTag(t *testing.T) {
	t.Parallel()

	var set *pluginhooks.Set

	if set.Heads() || set.HeadTags(t.Context(), sdk.PageMeta{}) != nil {
		t.Error("a nil set says it adds head tags, want none")
	}
}

func TestASetOverPluginsThatAddNoHeadTagSaysSo(t *testing.T) {
	t.Parallel()

	set, _ := hookSetAndLog(t, hooklessPlugin{id: "events"}, hooklessPlugin{id: "notes"})

	if set.Heads() || set.HeadTags(t.Context(), sdk.PageMeta{}) != nil {
		t.Error("the set says it adds head tags, want none from plugins that add none")
	}
}

func TestHeadTagsAnswersTheTagsOfEachPluginInOrder(t *testing.T) {
	t.Parallel()

	set, logBuffer := hookSetAndLog(t, idMetaTagPlugin("events"), hooklessPlugin{id: "quiet"}, idMetaTagPlugin("notes"))

	got := set.HeadTags(t.Context(), sdk.PageMeta{Kind: sdk.PageArchive, Path: "/"})

	if want := []sdk.HeadTag{idMetaTagOf("events"), idMetaTagOf("notes")}; !slices.EqualFunc(got, want, sameTag) {
		t.Errorf("HeadTags() = %+v, want %+v", got, want)
	}
	if !set.Heads() || logBuffer.Len() != 0 {
		t.Errorf("Heads() = %v with the log %q, want true and nothing logged", set.Heads(), logBuffer)
	}
}

func TestHeadTagsHandsEachPluginThePage(t *testing.T) {
	t.Parallel()

	var receivedPages []sdk.PageMeta
	pageRecorder := headTagsPluginOf("notes", func(_ context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
		receivedPages = append(receivedPages, page)
		return nil, nil
	})
	set, _ := hookSetAndLog(t, pageRecorder)
	page := sdk.PageMeta{Kind: sdk.PageItem, Type: "post", Path: "/hello", Page: 0, SiteTitle: "A Site"}

	set.HeadTags(t.Context(), page)

	if !slices.Equal(receivedPages, []sdk.PageMeta{page}) {
		t.Errorf("the plugin saw %+v, want the page %+v", receivedPages, page)
	}
}

func TestHeadTagsGivesEachPluginAnItemOfItsOwn(t *testing.T) {
	t.Parallel()

	titleRewriter := headTagsPluginOf("events", func(_ context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
		page.Item.Title = "Rewritten"
		return nil, nil
	})
	var receivedTitle string
	titleReader := headTagsPluginOf("notes", func(_ context.Context, page sdk.PageMeta) ([]sdk.HeadTag, error) {
		receivedTitle = page.Item.Title
		return nil, nil
	})
	set, _ := hookSetAndLog(t, titleRewriter, titleReader)
	item := &sdk.Item{Title: "Hello"}

	set.HeadTags(t.Context(), sdk.PageMeta{Kind: sdk.PageItem, Item: item})

	if receivedTitle != "Hello" || item.Title != "Hello" {
		t.Errorf("the second plugin read %q and the page holds %q, want both Hello", receivedTitle, item.Title)
	}
}

func TestHeadTagsLogsAPluginThatFailsAndKeepsTheOthers(t *testing.T) {
	t.Parallel()

	failingPlugin := headTagsPluginOf("notes", func(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) {
		return []sdk.HeadTag{idMetaTagOf("notes")}, errors.New("no head today")
	})
	set, logBuffer := hookSetAndLog(t, idMetaTagPlugin("events"), failingPlugin)

	got := set.HeadTags(t.Context(), sdk.PageMeta{})

	if want := []sdk.HeadTag{idMetaTagOf("events")}; !slices.EqualFunc(got, want, sameTag) {
		t.Errorf("HeadTags() = %+v, want only the tags of the plugin that did not fail", got)
	}
	loggedLine(t, logBuffer, `level=WARN msg="plugin hook failed" plugin=notes hook=public.head-tags `+
		`error="pluginkit: notes public.head-tags: no head today"`)
}

func TestHeadTagsLogsAPluginThatPanicsWithItsStack(t *testing.T) {
	t.Parallel()

	panickingPlugin := headTagsPluginOf("notes", func(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) {
		panic("boom")
	})
	set, logBuffer := hookSetAndLog(t, panickingPlugin, idMetaTagPlugin("events"))

	got := set.HeadTags(t.Context(), sdk.PageMeta{})

	if want := []sdk.HeadTag{idMetaTagOf("events")}; !slices.EqualFunc(got, want, sameTag) {
		t.Errorf("HeadTags() = %+v, want the tags of the plugin after the panic", got)
	}
	loggedLine(t, logBuffer, `level=ERROR msg="plugin hook panicked" plugin=notes hook=public.head-tags `+
		`error="pluginkit: notes public.head-tags panicked: boom" stack="goroutine `)
}

func TestHeadTagsLogsAPluginStillWorkingWhenTheTimeRunsOut(t *testing.T) {
	t.Parallel()

	waitingPlugin := headTagsPluginOf("notes", func(ctx context.Context, _ sdk.PageMeta) ([]sdk.HeadTag, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	set, logBuffer := hookSetAndLogUnder(t,
		pluginhooks.Settings{Budget: time.Nanosecond, SaveBudget: time.Minute, TimedFirings: 20}, waitingPlugin)

	set.HeadTags(t.Context(), sdk.PageMeta{})

	loggedLine(t, logBuffer, `level=INFO msg="plugin hook ran out of time" plugin=notes hook=public.head-tags `+
		`error="pluginkit: notes public.head-tags: context deadline exceeded"`)
}

func TestHeadTagsDropsATagOutsideTheRulesAndKeepsThePluginsOtherTags(t *testing.T) {
	t.Parallel()

	scriptAndMetaPlugin := headTagsPluginOf("notes", func(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) {
		return []sdk.HeadTag{{Tag: "script"}, idMetaTagOf("notes")}, nil
	})
	set, logBuffer := hookSetAndLog(t, scriptAndMetaPlugin)

	got := set.HeadTags(t.Context(), sdk.PageMeta{})

	if want := []sdk.HeadTag{idMetaTagOf("notes")}; !slices.EqualFunc(got, want, sameTag) {
		t.Errorf("HeadTags() = %+v, want the tag inside the rules", got)
	}
	loggedLine(t, logBuffer, fmt.Sprintf("level=WARN msg=%q plugin=notes hook=public.head-tags error=%q",
		"plugin hook failed", "pluginkit: notes public.head-tags: dropped the head tag script: only meta and link are kept"))
}

// heardChange is what a test plugin answers when it hears a content change.
type heardChange = func(ctx context.Context, change sdk.ContentChange) error

// contentListenerPlugin is a plugin that hears content changes through its function.
type contentListenerPlugin struct {
	hooklessPlugin
	hear heardChange
}

// ContentChanged answers what the plugin's function answers for the change.
func (l contentListenerPlugin) ContentChanged(ctx context.Context, change sdk.ContentChange) error {
	return l.hear(ctx, change)
}

// contentListenerPluginOf returns a plugin under id that hears content changes through hear.
func contentListenerPluginOf(id string, hear heardChange) contentListenerPlugin {
	return contentListenerPlugin{hooklessPlugin: hooklessPlugin{id: id}, hear: hear}
}

// recording returns a plugin under id that keeps a line for each change it hears in changeLines.
func recording(id string, changeLines *[]string) contentListenerPlugin {
	return contentListenerPluginOf(id, func(_ context.Context, change sdk.ContentChange) error {
		*changeLines = append(*changeLines, id+" "+string(change.Kind)+" "+change.Item.Title)
		return nil
	})
}

func TestNewRejectsASaveBudgetAHookCannotRunUnder(t *testing.T) {
	t.Parallel()

	_, err := pluginhooks.New(nil, pluginhooks.Settings{Budget: time.Minute, TimedFirings: 20},
		slog.New(slog.DiscardHandler))

	if err == nil || !strings.Contains(err.Error(), "hook content.changed: the budget must stand above zero") {
		t.Errorf("New() = %v, want the empty save budget rejected", err)
	}
}

func TestANilSetHearsNoContentChange(t *testing.T) {
	t.Parallel()

	var set *pluginhooks.Set

	set.ContentChanged(t.Context(), sdk.ContentChange{Kind: sdk.Published})

	if set.Listens() {
		t.Error("a nil set says plugins hear content changes, want none")
	}
}

func TestASetOverPluginsThatHearNoChangeSaysSo(t *testing.T) {
	t.Parallel()

	set, _ := hookSetAndLog(t, hooklessPlugin{id: "events"}, idMetaTagPlugin("notes"))

	if set.Listens() {
		t.Error("the set says plugins hear content changes, want none from plugins that hear none")
	}
}

func TestContentChangedTellsEachListeningPluginInOrder(t *testing.T) {
	t.Parallel()

	var changeLines []string
	set, logBuffer := hookSetAndLog(t,
		recording("events", &changeLines), hooklessPlugin{id: "quiet"}, recording("notes", &changeLines))

	set.ContentChanged(t.Context(), sdk.ContentChange{Kind: sdk.Trashed, Item: sdk.Item{Title: "Spring workshop"}})

	want := []string{"events trashed Spring workshop", "notes trashed Spring workshop"}
	if !slices.Equal(changeLines, want) {
		t.Errorf("the plugins heard %v, want %v", changeLines, want)
	}
	if !set.Listens() || logBuffer.Len() != 0 {
		t.Errorf("Listens() = %v with the log %q, want true and nothing logged", set.Listens(), logBuffer)
	}
}

func TestContentChangedGivesEachPluginFieldsOfItsOwn(t *testing.T) {
	t.Parallel()

	fieldsRewriter := contentListenerPluginOf("events", func(_ context.Context, change sdk.ContentChange) error {
		change.Item.Fields["seats"] = 0.0
		change.Item.Fields["venue"].(map[string]any)["city"] = "Elsewhere"
		change.Item.Fields["tags"].([]any)[0] = "changed"
		return nil
	})
	var receivedFields map[string]any
	fieldsReader := contentListenerPluginOf("notes", func(_ context.Context, change sdk.ContentChange) error {
		receivedFields = change.Item.Fields
		return nil
	})
	set, _ := hookSetAndLog(t, fieldsRewriter, fieldsReader)
	newFields := func() map[string]any {
		return map[string]any{
			"seats": 40.0, "venue": map[string]any{"city": "Lisbon"}, "tags": []any{"workshop"}, "note": nil,
		}
	}
	fields := newFields()

	set.ContentChanged(t.Context(), sdk.ContentChange{Kind: sdk.Published, Item: sdk.Item{Fields: fields}})

	want := newFields()
	if !reflect.DeepEqual(receivedFields, want) || !reflect.DeepEqual(fields, want) {
		t.Errorf("the second plugin read %v and the change holds %v, want both %v", receivedFields, fields, want)
	}
}

func TestContentChangedLogsAListenerThatFailsOrPanics(t *testing.T) {
	t.Parallel()

	failingPlugin := contentListenerPluginOf("events", func(context.Context, sdk.ContentChange) error {
		return errors.New("the index is offline")
	})
	panickingPlugin := contentListenerPluginOf("notes", func(context.Context, sdk.ContentChange) error {
		panic("boom")
	})
	set, logBuffer := hookSetAndLog(t, failingPlugin, panickingPlugin)

	set.ContentChanged(t.Context(), sdk.ContentChange{Kind: sdk.Deleted})

	loggedLine(t, logBuffer, `level=WARN msg="plugin hook failed" plugin=events hook=content.changed `+
		`error="pluginkit: events content.changed: the index is offline"`)
	loggedLine(t, logBuffer, `level=ERROR msg="plugin hook panicked" plugin=notes hook=content.changed `+
		`error="pluginkit: notes content.changed panicked: boom" stack="goroutine `)
}

func TestContentChangedRunsUnderTheSaveBudget(t *testing.T) {
	t.Parallel()

	waitingPlugin := contentListenerPluginOf("notes", func(ctx context.Context, _ sdk.ContentChange) error {
		<-ctx.Done()
		return ctx.Err()
	})
	set, logBuffer := hookSetAndLogUnder(t,
		pluginhooks.Settings{Budget: time.Minute, SaveBudget: time.Nanosecond, TimedFirings: 20}, waitingPlugin)

	set.ContentChanged(t.Context(), sdk.ContentChange{Kind: sdk.Published})

	loggedLine(t, logBuffer, `level=INFO msg="plugin hook ran out of time" plugin=notes hook=content.changed `+
		`error="pluginkit: notes content.changed: context deadline exceeded"`)
}

// sameTag reports whether both tags carry the same name and the same attributes in the same order.
func sameTag(a, b sdk.HeadTag) bool {
	return a.Tag == b.Tag && slices.Equal(a.Attrs, b.Attrs)
}
