// SPDX-License-Identifier: Apache-2.0

package features_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cucumber/godog"

	"github.com/gopherium/gophenberg/plugins/feed"
	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

// feedDir is the folder of the feed plugin as it ships.
const feedDir = "../../plugins/feed"

// manifestName is the name of the file a plugin declares itself in.
const manifestName = "plugin.json"

// eventsID is the id of the plugin the steps build.
const eventsID = "events"

// eventsManifest is the plugin.json of the events plugin: one count setting and the head tags hook.
const eventsManifest = `{
	"id": "events",
	"name": "Events",
	"description": "Lists the events of a site.",
	"version": "0.0.1",
	"backend": "example.com/events",
	"hooks": ["public.head-tags"],
	"settings": [
		{ "key": "seats", "type": "count", "default": "40", "min": 1, "label": "Seats per event" }
	]
}
`

// seatsKey is the key of the count setting the events plugin declares and reads in Start.
const seatsKey = "seats"

// registerStatement is the statement the events plugin runs on the database share when it breaks the rule.
const registerStatement = "SELECT 1"

// eventsAvatarSize is the avatar size in pixels the events plugin asks the accounts for.
const eventsAvatarSize = 48

// ruleDocsAddress starts the address of the docs part of each rule.
const ruleDocsAddress = "https://docs.gophenberg.org/extending/test-a-plugin/#"

// conformanceKey keys the conformance scenario in a scenario's context.
type conformanceKey struct{}

// conformanceScenario holds the plugin one conformance scenario checks, the kit settings it set and what it found.
type conformanceScenario struct {
	pluginDir        string
	isFeedCopy       bool
	eventsFaults     *eventsFaults
	priorKitSettings map[string]priorSetting
	findings         []sdktest.Finding
	authorTest       *authorTestRecorder
	authorSettings   *sdktest.Settings
	readAnswer       string
}

// priorSetting is the value an environment variable held before a scenario set it, and whether it held one.
type priorSetting struct {
	value string
	isSet bool
}

// findingRow is the rule and the problem of one finding, as a table of the feature names them.
type findingRow struct {
	rule    string
	problem string
}

// eventsFaults are the rules the events plugin breaks, none until a step names one, and whether it has a hook method.
type eventsFaults struct {
	pluginID                              string
	hasNoHookMethod                       bool
	registerErr                           error
	registerCallsBeforeFault              int64
	registerCallCount                     *atomic.Int64
	registerDelay                         time.Duration
	doesAnswerNilPluginPointer            bool
	doesRunStatementInRegister            bool
	doesReadAccountsInRegister            bool
	hasNoHandler                          bool
	stopErrBeforeStart                    error
	secondStartErr                        error
	startErrWithoutDeadline               error
	everyStartErr                         error
	stopErrAfterFailedStart               error
	stopErrAfterStartWithoutDeadline      error
	secondStopPanic                       string
	stopErrAfterHeadTags                  error
	headTagsPanic                         string
	readInStart                           func(settings sdk.Settings)
	doesLeaveGoroutine                    bool
	doesRunGoroutineUntilStartContextEnds bool
}

// eventsPlugin is the plugin the steps build, keeping every rule but those its faults break.
type eventsPlugin struct {
	faults                      eventsFaults
	settings                    sdk.Settings
	mu                          sync.Mutex
	seats                       int
	startCount                  int
	didLastStartFail            bool
	wasLastStartWithoutDeadline bool
	stopCountSinceStart         int
	headTagsCount               int
	stopSignal                  chan struct{}
}

// eventsPluginWithHeadTags is the events plugin with its one hook method, HeadTags, which its plugin.json lists.
type eventsPluginWithHeadTags struct {
	*eventsPlugin
}

var _ sdk.HeadContributor = eventsPluginWithHeadTags{}

// eventsPluginWithConstantID is the events plugin whose ID reads nothing through the pointer, so a nil one answers it.
type eventsPluginWithConstantID struct {
	eventsPluginWithHeadTags
}

// ID returns the id of the events plugin, even on a nil pointer.
func (*eventsPluginWithConstantID) ID() string {
	return eventsID
}

// authorTestRecorder stands in for the author's own test, keeping each failure the kit's settings report to it.
type authorTestRecorder struct {
	testing.TB
	failures []string
}

// Helper marks nothing.
func (*authorTestRecorder) Helper() {}

// Errorf keeps the failure.
func (r *authorTestRecorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

// provisionConformance gives a scenario an empty conformance scenario.
func provisionConformance(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
	scenario := &conformanceScenario{priorKitSettings: map[string]priorSetting{}}
	return context.WithValue(ctx, conformanceKey{}, scenario), nil
}

// conformanceOf returns the conformance scenario the context carries.
func conformanceOf(ctx context.Context) (*conformanceScenario, error) {
	scenario, ok := ctx.Value(conformanceKey{}).(*conformanceScenario)
	if !ok {
		return nil, errors.New("the scenario has no conformance state")
	}
	return scenario, nil
}

// restoreConformance puts back the kit settings the scenario set, removes its scratch folder and returns any failure.
func restoreConformance(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
	scenario, ok := ctx.Value(conformanceKey{}).(*conformanceScenario)
	if !ok {
		return ctx, nil
	}
	var restoreErrs []error
	for name, prior := range scenario.priorKitSettings {
		restoreErrs = append(restoreErrs, restoreSetting(name, prior))
	}
	if scenario.pluginDir != "" {
		restoreErrs = append(restoreErrs, os.RemoveAll(scenario.pluginDir))
	}
	return ctx, errors.Join(restoreErrs...)
}

// restoreSetting puts the environment variable name back to what prior holds.
func restoreSetting(name string, prior priorSetting) error {
	if prior.isSet {
		return os.Setenv(name, prior.value)
	}
	return os.Unsetenv(name)
}

// makePluginFolder makes the scenario's scratch folder with manifest as its plugin.json.
func (s *conformanceScenario) makePluginFolder(manifest []byte) error {
	if s.pluginDir != "" {
		return errors.New("the scenario already holds a plugin")
	}
	dir, err := os.MkdirTemp("", "gophenberg-conformance-")
	if err != nil {
		return err
	}
	s.pluginDir = dir
	return os.WriteFile(filepath.Join(dir, manifestName), manifest, 0o600)
}

// aCopyOfTheFeedPlugin copies the feed's plugin.json and Go files into a folder the kit checks with feed.Register.
func aCopyOfTheFeedPlugin(ctx context.Context) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	manifest, err := os.ReadFile(filepath.Join(feedDir, manifestName))
	if err != nil {
		return fmt.Errorf("reading the plugin.json of the feed: %w", err)
	}
	scenario.isFeedCopy = true
	if err := scenario.makePluginFolder(manifest); err != nil {
		return err
	}
	return copyFeedGoFiles(scenario.pluginDir)
}

// copyFeedGoFiles copies each Go file of the feed that is not a test file into dir, rejecting a feed with none.
func copyFeedGoFiles(dir string) error {
	goFilePaths, err := filepath.Glob(filepath.Join(feedDir, "*.go"))
	if err != nil {
		return err
	}
	goFilePaths = slices.DeleteFunc(goFilePaths, func(path string) bool { return strings.HasSuffix(path, "_test.go") })
	if len(goFilePaths) == 0 {
		return fmt.Errorf("the feed in %s has no Go file to copy", feedDir)
	}
	for _, path := range goFilePaths {
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(path)), source, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// thePluginWhichKeepsEveryRule builds the plugin name in a scratch folder of the scenario, with no fault.
func thePluginWhichKeepsEveryRule(ctx context.Context, name string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if name != eventsID {
		return fmt.Errorf("the steps build the plugin %q, not %q", eventsID, name)
	}
	scenario.eventsFaults = &eventsFaults{pluginID: eventsID, registerCallCount: new(atomic.Int64)}
	return scenario.makePluginFolder([]byte(eventsManifest))
}

// copyManifestPath returns the path of the plugin.json of the scenario's copy of the feed.
func copyManifestPath(ctx context.Context) (string, error) {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return "", err
	}
	if !scenario.isFeedCopy {
		return "", errors.New("the scenario holds no copy of the feed plugin")
	}
	return filepath.Join(scenario.pluginDir, manifestName), nil
}

// manifestAt returns the plugin.json at path as JSON values, its numbers kept as written.
func manifestAt(path string) (map[string]any, error) {
	manifestBytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(manifestBytes))
	decoder.UseNumber()
	var manifest map[string]any
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", path, err)
	}
	return manifest, nil
}

// editCopyManifest applies edit to the plugin.json of the scenario's copy of the feed.
func editCopyManifest(ctx context.Context, edit func(manifest map[string]any) error) error {
	path, err := copyManifestPath(ctx)
	if err != nil {
		return err
	}
	return editManifestAt(path, edit)
}

// editManifestAt applies edit to the plugin.json at path.
func editManifestAt(path string, edit func(manifest map[string]any) error) error {
	manifest, err := manifestAt(path)
	if err != nil {
		return err
	}
	if err := edit(manifest); err != nil {
		return err
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(path, manifestJSON, 0o600)
}

// theCopySpellsTheKeyAs renames the key of the copy's plugin.json to spelling, keeping its value.
func theCopySpellsTheKeyAs(ctx context.Context, key, spelling string) error {
	return editCopyManifest(ctx, func(manifest map[string]any) error {
		value, isPresent := manifest[key]
		if !isPresent {
			return fmt.Errorf("the copy's plugin.json has no key %q", key)
		}
		delete(manifest, key)
		manifest[spelling] = value
		return nil
	})
}

// theCopyHasTheID gives the copy's plugin.json the id.
func theCopyHasTheID(ctx context.Context, id string) error {
	return editCopyManifest(ctx, func(manifest map[string]any) error {
		manifest["id"] = id
		return nil
	})
}

// theCopyHasTheSettingKeyFor changes the key of the copy's setting key to newKey.
func theCopyHasTheSettingKeyFor(ctx context.Context, newKey, key string) error {
	return editCopyManifest(ctx, func(manifest map[string]any) error {
		settingEntries, _ := manifest["settings"].([]any)
		for _, entry := range settingEntries {
			if setting, isObject := entry.(map[string]any); isObject && setting["key"] == key {
				setting["key"] = newKey
				return nil
			}
		}
		return fmt.Errorf("the copy's plugin.json declares no setting %q", key)
	})
}

// setCopyHooks makes the copy's plugin.json list hooks, in order, and nothing else under hooks.
func setCopyHooks(ctx context.Context, hooks ...string) error {
	return editCopyManifest(ctx, func(manifest map[string]any) error {
		manifest["hooks"] = append([]string{}, hooks...)
		return nil
	})
}

// theCopyListsAnEmptyHook makes the copy's plugin.json list one hook with an empty name.
func theCopyListsAnEmptyHook(ctx context.Context) error {
	return setCopyHooks(ctx, "")
}

// theCopyListsTheHook makes the copy's plugin.json list hook alone.
func theCopyListsTheHook(ctx context.Context, hook string) error {
	return setCopyHooks(ctx, hook)
}

// theCopyListsTheHookTwice makes the copy's plugin.json list hook twice.
func theCopyListsTheHookTwice(ctx context.Context, hook string) error {
	return setCopyHooks(ctx, hook, hook)
}

// theCopyListsTheHooks makes the copy's plugin.json list the first hook, then the second.
func theCopyListsTheHooks(ctx context.Context, first, second string) error {
	return setCopyHooks(ctx, first, second)
}

// theCopyListsNoHook makes the copy's plugin.json list no hook.
func theCopyListsNoHook(ctx context.Context) error {
	return setCopyHooks(ctx)
}

// declaredSettingType returns the type the plugin.json in dir gives the setting key, or "" when it declares none.
func declaredSettingType(dir, key string) (string, error) {
	manifestBytes, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return "", err
	}
	var manifest struct {
		Settings []struct {
			Key  string `json:"key"`
			Type string `json:"type"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return "", err
	}
	for _, setting := range manifest.Settings {
		if setting.Key == key {
			return setting.Type, nil
		}
	}
	return "", nil
}

// checkSettingType rejects a plugin.json in dir that does not give the setting key the type wantType.
func checkSettingType(dir, key, wantType string) error {
	declaredType, err := declaredSettingType(dir, key)
	if err != nil {
		return err
	}
	if declaredType != wantType {
		return fmt.Errorf("plugin.json declares %s with the type %q, want %q", key, declaredType, wantType)
	}
	return nil
}

// eventsFaultsOf returns the faults of the plugin name the scenario built.
func eventsFaultsOf(ctx context.Context, name string) (*eventsFaults, error) {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return nil, err
	}
	if scenario.eventsFaults == nil || name != eventsID {
		return nil, fmt.Errorf("the scenario built no plugin %q", name)
	}
	return scenario.eventsFaults, nil
}

// changeEventsFaults applies change to the faults of the plugin name the scenario built.
func changeEventsFaults(ctx context.Context, name string, change func(faults *eventsFaults)) error {
	faults, err := eventsFaultsOf(ctx, name)
	if err != nil {
		return err
	}
	change(faults)
	return nil
}

// thePluginListsNoHookAndHasNoHookMethod makes the plugin name list no hook in its plugin.json and have no hook method.
func thePluginListsNoHookAndHasNoHookMethod(ctx context.Context, name string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if err := changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.hasNoHookMethod = true }); err != nil {
		return err
	}
	return editManifestAt(filepath.Join(scenario.pluginDir, manifestName), func(manifest map[string]any) error {
		manifest["hooks"] = []string{}
		return nil
	})
}

// thePluginAnswersTheErrorFromRegister makes Register of the plugin name answer an error reading text.
func thePluginAnswersTheErrorFromRegister(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.registerErr = errors.New(text) })
}

// thePluginAnswersTheErrorFromRegisterAfterCalls makes each Register of the plugin name after callCount answer text.
func thePluginAnswersTheErrorFromRegisterAfterCalls(ctx context.Context, name, text string, callCount int64) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.registerErr, faults.registerCallsBeforeFault = errors.New(text), callCount
	})
}

// thePluginAnswersANilPluginPointerFromRegister makes Register of the plugin name answer a nil plugin pointer.
func thePluginAnswersANilPluginPointerFromRegister(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.doesAnswerNilPluginPointer = true })
}

// thePluginCallsItself makes the plugin name answer id from its ID method.
func thePluginCallsItself(ctx context.Context, name, id string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.pluginID = id })
}

// thePluginRunsAStatementInRegister makes Register of the plugin name run a statement on the database share.
func thePluginRunsAStatementInRegister(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.doesRunStatementInRegister = true })
}

// thePluginReadsTheAccountsInRegister makes Register of the plugin name read the accounts.
func thePluginReadsTheAccountsInRegister(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.doesReadAccountsInRegister = true })
}

// thePluginAnswersNoHandlerFromRoutes makes Routes of the plugin name answer no handler.
func thePluginAnswersNoHandlerFromRoutes(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.hasNoHandler = true })
}

// thePluginAnswersTheErrorFromStopBeforeAnyStart makes a Stop of the plugin name before any Start answer text.
func thePluginAnswersTheErrorFromStopBeforeAnyStart(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.stopErrBeforeStart = errors.New(text) })
}

// thePluginAnswersTheErrorFromTheSecondStart makes every Start of the plugin name after its first answer text.
func thePluginAnswersTheErrorFromTheSecondStart(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.secondStartErr = errors.New(text) })
}

// thePluginAnswersTheErrorFromAStartWithoutDeadline makes a Start of the plugin name with no deadline answer text.
func thePluginAnswersTheErrorFromAStartWithoutDeadline(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.startErrWithoutDeadline = errors.New(text) })
}

// connectError is the error type of the events plugin, whose Error method reads its reason through the pointer.
type connectError struct {
	reason string
}

// Error returns the reason, panicking on a nil receiver.
func (e *connectError) Error() string {
	return e.reason
}

// thePluginAnswersANilErrorPointerFromAStartWithoutDeadline makes a Start with no deadline answer a nil *connectError.
func thePluginAnswersANilErrorPointerFromAStartWithoutDeadline(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		var nilConnectErr *connectError
		faults.startErrWithoutDeadline = nilConnectErr
	})
}

// thePluginAnswersTheErrorFromEveryStart makes every Start of the plugin name answer text.
func thePluginAnswersTheErrorFromEveryStart(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.everyStartErr = errors.New(text) })
}

// thePluginAnswersTheErrorFromStopAfterAFailedStart makes a Stop of the plugin name after a failed Start answer text.
func thePluginAnswersTheErrorFromStopAfterAFailedStart(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.stopErrAfterFailedStart = errors.New(text) })
}

// thePluginAnswersTheErrorFromStopAfterAStartWithoutDeadline makes a Stop after a Start with no deadline answer text.
func thePluginAnswersTheErrorFromStopAfterAStartWithoutDeadline(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.stopErrAfterStartWithoutDeadline = errors.New(text)
	})
}

// thePluginPanicsInTheSecondStop makes a second Stop of the plugin name after one Start panic with value.
func thePluginPanicsInTheSecondStop(ctx context.Context, name, value string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.secondStopPanic = value })
}

// thePluginAnswersTheErrorFromStopAfterHeadTags makes a Stop of the plugin name after a HeadTags call answer text.
func thePluginAnswersTheErrorFromStopAfterHeadTags(ctx context.Context, name, text string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.stopErrAfterHeadTags = errors.New(text) })
}

// thePluginPanicsInHeadTags makes HeadTags of the plugin name panic with value.
func thePluginPanicsInHeadTags(ctx context.Context, name, value string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.headTagsPanic = value })
}

// thePluginReadsTheUndeclaredKeyInStart makes Start of the plugin name read key, a key plugin.json does not declare.
func thePluginReadsTheUndeclaredKeyInStart(ctx context.Context, name, key string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if err := checkSettingType(scenario.pluginDir, key, ""); err != nil {
		return err
	}
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.readInStart = func(settings sdk.Settings) { settings.Count(key) }
	})
}

// thePluginReadsTheSettingWithTextInStart makes Start of the plugin name read key, a setting of settingType, with Text.
func thePluginReadsTheSettingWithTextInStart(ctx context.Context, name, settingType, key string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if err := checkSettingType(scenario.pluginDir, key, settingType); err != nil {
		return err
	}
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.readInStart = func(settings sdk.Settings) { settings.Text(key) }
	})
}

// thePluginReadsTheCoreSettingInStart makes Start of the plugin name read the core setting coreName.
func thePluginReadsTheCoreSettingInStart(ctx context.Context, name, coreName string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.readInStart = func(settings sdk.Settings) { settings.Core(coreName) }
	})
}

// thePluginTakesInRegister makes Register of the plugin name take the duration durationText reads as.
func thePluginTakesInRegister(ctx context.Context, name, durationText string) error {
	return thePluginTakesInRegisterAfterCalls(ctx, name, durationText, 0)
}

// thePluginTakesInRegisterAfterCalls makes each Register of the plugin name after callCount take durationText.
func thePluginTakesInRegisterAfterCalls(ctx context.Context, name, durationText string, callCount int64) error {
	delay, err := time.ParseDuration(durationText)
	if err != nil {
		return err
	}
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.registerDelay, faults.registerCallsBeforeFault = delay, callCount
	})
}

// thePluginLeavesAGoroutineRunningAfterStart makes Start of the plugin name leave a goroutine running until Stop.
func thePluginLeavesAGoroutineRunningAfterStart(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) { faults.doesLeaveGoroutine = true })
}

// thePluginRunsAGoroutineUntilStartContextEnds makes Start of the plugin name run a goroutine until its context ends.
func thePluginRunsAGoroutineUntilStartContextEnds(ctx context.Context, name string) error {
	return changeEventsFaults(ctx, name, func(faults *eventsFaults) {
		faults.doesRunGoroutineUntilStartContextEnds = true
	})
}

// hostOnlyFileText returns the text of a Go file that embeds sdk.HostOnly in a struct on line embedLine.
func hostOnlyFileText(embedLine int) (string, error) {
	lines := []string{"package events", "", `import "github.com/gopherium/gophenberg/sdk"`, ""}
	structLine := embedLine - 1
	if structLine <= len(lines) {
		return "", fmt.Errorf("the file cannot embed sdk.HostOnly before line %d", len(lines)+2)
	}
	for len(lines) < structLine-1 {
		lines = append(lines, "")
	}
	lines = append(lines, "type fakeAccounts struct {", "\tsdk.HostOnly", "}")
	return strings.Join(lines, "\n") + "\n", nil
}

// thePluginHasAFileThatEmbedsHostOnly puts fileName, a Go file embedding sdk.HostOnly on line, in the plugin's folder.
func thePluginHasAFileThatEmbedsHostOnly(ctx context.Context, name, fileName string, line int) error {
	if _, err := eventsFaultsOf(ctx, name); err != nil {
		return err
	}
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	text, err := hostOnlyFileText(line)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(scenario.pluginDir, fileName), []byte(text), 0o600)
}

// theKitSettingIs sets the kit setting name to value for this scenario only.
func theKitSettingIs(ctx context.Context, name, value string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if _, isPriorRecorded := scenario.priorKitSettings[name]; !isPriorRecorded {
		prior, isSet := os.LookupEnv(name)
		scenario.priorKitSettings[name] = priorSetting{value: prior, isSet: isSet}
	}
	return os.Setenv(name, value)
}

// register builds the events plugin from deps, breaking the rules of Register the faults name.
func (f *eventsFaults) register(deps sdk.Deps) (sdk.Plugin, error) {
	hasFaultStarted := f.registerCallCount.Add(1) > f.registerCallsBeforeFault
	if hasFaultStarted {
		time.Sleep(f.registerDelay)
	}
	if f.doesRunStatementInRegister {
		_, _ = deps.DB.Exec(context.Background(), registerStatement)
	}
	if f.doesReadAccountsInRegister {
		_, _ = deps.Accounts.People(context.Background(), nil, eventsAvatarSize)
	}
	if f.registerErr != nil && hasFaultStarted {
		return nil, f.registerErr
	}
	if f.doesAnswerNilPluginPointer {
		var nilPlugin *eventsPluginWithConstantID
		return nilPlugin, nil
	}
	plugin := &eventsPlugin{faults: *f, settings: deps.Settings}
	if f.hasNoHookMethod {
		return plugin, nil
	}
	return eventsPluginWithHeadTags{plugin}, nil
}

// ID returns the id the plugin calls itself.
func (p *eventsPlugin) ID() string {
	return p.faults.pluginID
}

// Start reads the seats and the setting its faults name, answering an error or leaving a goroutine where they say so.
func (p *eventsPlugin) Start(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.startCount++
	p.stopCountSinceStart = 0
	_, hasDeadline := ctx.Deadline()
	p.wasLastStartWithoutDeadline = !hasDeadline
	if p.faults.doesRunGoroutineUntilStartContextEnds {
		go waitUntilClosed(ctx.Done())
	}
	startErr := p.startErr(ctx)
	p.didLastStartFail = startErr != nil
	if startErr != nil {
		return startErr
	}
	p.seats = p.settings.Count(seatsKey)
	if p.faults.readInStart != nil {
		p.faults.readInStart(p.settings)
	}
	if p.faults.doesLeaveGoroutine {
		p.stopSignal = make(chan struct{})
		go waitUntilClosed(p.stopSignal)
	}
	return nil
}

// startErr returns the error the plugin's faults make this Start with ctx answer, nil when they name none.
func (p *eventsPlugin) startErr(ctx context.Context) error {
	if p.startCount > 1 && p.faults.secondStartErr != nil {
		return p.faults.secondStartErr
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline && p.faults.startErrWithoutDeadline != nil {
		return p.faults.startErrWithoutDeadline
	}
	return p.faults.everyStartErr
}

// waitUntilClosed returns once signal is closed.
func waitUntilClosed(signal <-chan struct{}) {
	<-signal
}

// Stop ends the goroutine Start left, answering or panicking where the plugin's faults say so.
func (p *eventsPlugin) Stop(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.startCount == 0 {
		return p.faults.stopErrBeforeStart
	}
	if p.didLastStartFail && p.faults.stopErrAfterFailedStart != nil {
		return p.faults.stopErrAfterFailedStart
	}
	p.stopCountSinceStart++
	if p.stopCountSinceStart > 1 && p.faults.secondStopPanic != "" {
		panic(p.faults.secondStopPanic)
	}
	if p.stopSignal != nil {
		close(p.stopSignal)
		p.stopSignal = nil
	}
	return p.stopErrAfterStart()
}

// stopErrAfterStart returns the error the plugin's faults make Stop answer once the plugin started.
func (p *eventsPlugin) stopErrAfterStart() error {
	if p.wasLastStartWithoutDeadline && p.faults.stopErrAfterStartWithoutDeadline != nil {
		return p.faults.stopErrAfterStartWithoutDeadline
	}
	if p.headTagsCount > 0 {
		return p.faults.stopErrAfterHeadTags
	}
	return nil
}

// Routes returns the plugin's handler, or none when its faults say so.
func (p *eventsPlugin) Routes() http.Handler {
	if p.faults.hasNoHandler {
		return nil
	}
	return http.NotFoundHandler()
}

// HeadTags counts the call and returns a meta tag naming the seats of an event, or panics when its faults say so.
func (p eventsPluginWithHeadTags) HeadTags(context.Context, sdk.PageMeta) ([]sdk.HeadTag, error) {
	if p.faults.headTagsPanic != "" {
		panic(p.faults.headTagsPanic)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.headTagsCount++
	return []sdk.HeadTag{{Tag: "meta", Attrs: []sdk.Attr{
		{Key: "name", Value: "event-seats"}, {Key: "content", Value: strconv.Itoa(p.seats)},
	}}}, nil
}

// theAuthorRunsTheKitOnTheCopy runs the kit on the scenario's copy of the feed with feed.Register.
func theAuthorRunsTheKitOnTheCopy(ctx context.Context) error {
	path, err := copyManifestPath(ctx)
	if err != nil {
		return err
	}
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	scenario.findings = sdktest.Findings(filepath.Dir(path), feed.Register)
	return nil
}

// theAuthorRunsTheKitOn runs the kit on the plugin name the scenario built.
func theAuthorRunsTheKitOn(ctx context.Context, name string) error {
	faults, err := eventsFaultsOf(ctx, name)
	if err != nil {
		return err
	}
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	scenario.findings = sdktest.Findings(scenario.pluginDir, faults.register)
	return nil
}

// startAuthorTest starts a stand-in for the author's own test over the kit's settings for the copy.
func startAuthorTest(ctx context.Context) (*conformanceScenario, error) {
	path, err := copyManifestPath(ctx)
	if err != nil {
		return nil, err
	}
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return nil, err
	}
	scenario.authorTest = &authorTestRecorder{}
	scenario.authorSettings = sdktest.NewSettings(scenario.authorTest, filepath.Dir(path))
	return scenario, nil
}

// theAuthorsOwnTestReadsTheSettingWithText reads key, a setting of settingType, with Text in the author's own test.
func theAuthorsOwnTestReadsTheSettingWithText(ctx context.Context, settingType, key string) error {
	scenario, err := startAuthorTest(ctx)
	if err != nil {
		return err
	}
	if err := checkSettingType(scenario.pluginDir, key, settingType); err != nil {
		return err
	}
	scenario.readAnswer = scenario.authorSettings.Text(key)
	return nil
}

// theAuthorsOwnTestSets sets key to value on the kit's settings for the copy in the author's own test.
func theAuthorsOwnTestSets(ctx context.Context, key, value string) error {
	scenario, err := startAuthorTest(ctx)
	if err != nil {
		return err
	}
	scenario.authorSettings.Set(key, value)
	return nil
}

// findingsText returns findings one per line as their rule and their problem, or "no finding" when there is none.
func findingsText(findings []sdktest.Finding) string {
	if len(findings) == 0 {
		return "no finding"
	}
	lines := make([]string, len(findings))
	for i, finding := range findings {
		lines[i] = finding.Rule + ": " + finding.Problem
	}
	return strings.Join(lines, "\n")
}

// theKitGivesNoFinding asserts the kit found nothing wrong.
func theKitGivesNoFinding(ctx context.Context) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if len(scenario.findings) != 0 {
		return fmt.Errorf("the kit gave\n%s\nwant no finding", findingsText(scenario.findings))
	}
	return nil
}

// rowOf returns the rule and the problem of finding.
func rowOf(finding sdktest.Finding) findingRow {
	return findingRow{rule: finding.Rule, problem: finding.Problem}
}

// theKitGivesAFindingUnder asserts one of the kit's findings falls under rule with exactly problem.
func theKitGivesAFindingUnder(ctx context.Context, rule, problem string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	want := findingRow{rule: rule, problem: problem}
	if !slices.ContainsFunc(scenario.findings, func(finding sdktest.Finding) bool { return rowOf(finding) == want }) {
		return fmt.Errorf("the kit gave\n%s\nwant a finding under %q whose problem reads %q",
			findingsText(scenario.findings), rule, problem)
	}
	return nil
}

// findingRowsOf returns the rule and the problem of each finding of a table headed rule and problem, in order.
func findingRowsOf(table *godog.Table) ([]findingRow, error) {
	if len(table.Rows) == 0 {
		return nil, errors.New("the table has no heading")
	}
	heading := []string{table.Rows[0].Cells[0].Value, table.Rows[0].Cells[1].Value}
	if !slices.Equal(heading, []string{"rule", "problem"}) {
		return nil, fmt.Errorf("the table is headed %v, want rule and problem", heading)
	}
	rows := make([]findingRow, 0, len(table.Rows)-1)
	for _, row := range table.Rows[1:] {
		rows = append(rows, findingRow{rule: row.Cells[0].Value, problem: row.Cells[1].Value})
	}
	return rows, nil
}

// theKitGivesTheseFindingsInOrder asserts the kit's findings are the table's rows, in order and no other.
func theKitGivesTheseFindingsInOrder(ctx context.Context, table *godog.Table) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	want, err := findingRowsOf(table)
	if err != nil {
		return err
	}
	got := make([]findingRow, len(scenario.findings))
	for i, finding := range scenario.findings {
		got[i] = rowOf(finding)
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("the kit gave\n%s\nwant %+v in this order", findingsText(scenario.findings), want)
	}
	return nil
}

// theFindingUnderPrintsAs asserts the kit gave one finding under rule, and that it prints as text.
func theFindingUnderPrintsAs(ctx context.Context, rule string, text *godog.DocString) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	var findingTexts []string
	for _, finding := range scenario.findings {
		if finding.Rule == rule {
			findingTexts = append(findingTexts, finding.String())
		}
	}
	if !slices.Equal(findingTexts, []string{text.Content}) {
		return fmt.Errorf("the findings under %q print as %q, want one printing as %q", rule, findingTexts, text.Content)
	}
	return nil
}

// fixIn returns the fix the text of a finding names, the text between its Fix and Rule lines.
func fixIn(findingText string) string {
	_, fixAndRuleText, _ := strings.Cut(findingText, "\nFix: ")
	fix, _, _ := strings.Cut(fixAndRuleText, "\nRule: ")
	return fix
}

// thatTestFailsNaming asserts the author's own test failed once, with problem, a fix and the docs part of rule.
func thatTestFailsNaming(ctx context.Context, rule, problem string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if scenario.authorTest == nil {
		return errors.New("the author's own test has not run")
	}
	failures := scenario.authorTest.failures
	if len(failures) != 1 {
		return fmt.Errorf("the author's own test failed with %q, want one failure", failures)
	}
	fix := fixIn(failures[0])
	want := problem + "\nFix: " + fix + "\nRule: " + ruleDocsAddress + rule
	if fix == "" || failures[0] != want {
		return fmt.Errorf("the author's own test failed with %q, want %q with a fix", failures[0], want)
	}
	return nil
}

// theReadAnswers asserts the read in the author's own test answered want.
func theReadAnswers(ctx context.Context, want string) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if scenario.readAnswer != want {
		return fmt.Errorf("the read answered %q, want %q", scenario.readAnswer, want)
	}
	return nil
}

// scenarioWithAuthorSettings returns the scenario, checking it holds the author's settings and key is of settingType.
func scenarioWithAuthorSettings(ctx context.Context, key, settingType string) (*conformanceScenario, error) {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return nil, err
	}
	if scenario.authorSettings == nil {
		return nil, errors.New("the author's own test holds no settings of the kit")
	}
	return scenario, checkSettingType(scenario.pluginDir, key, settingType)
}

// theSettingsAnswerTheCount asserts the kit's settings for the copy answer want for the count setting key.
func theSettingsAnswerTheCount(ctx context.Context, want int, key string) error {
	scenario, err := scenarioWithAuthorSettings(ctx, key, "count")
	if err != nil {
		return err
	}
	if got := scenario.authorSettings.Count(key); got != want {
		return fmt.Errorf("the kit's settings answer %d for %s, want %d", got, key, want)
	}
	return nil
}

// theSettingsAnswerTheText asserts the kit's settings for the copy answer want for the text setting key.
func theSettingsAnswerTheText(ctx context.Context, want, key string) error {
	scenario, err := scenarioWithAuthorSettings(ctx, key, "text")
	if err != nil {
		return err
	}
	if got := scenario.authorSettings.Text(key); got != want {
		return fmt.Errorf("the kit's settings answer %q for %s, want %q", got, key, want)
	}
	return nil
}

// thatTestHasNotFailed asserts the author's own test kept no failure.
func thatTestHasNotFailed(ctx context.Context) error {
	scenario, err := conformanceOf(ctx)
	if err != nil {
		return err
	}
	if scenario.authorTest == nil {
		return errors.New("the author's own test has not run")
	}
	if len(scenario.authorTest.failures) != 0 {
		return fmt.Errorf("the author's own test failed with %q, want no failure", scenario.authorTest.failures)
	}
	return nil
}

// initializePluginConformance binds the steps of the plugin conformance feature.
func initializePluginConformance(sc *godog.ScenarioContext) {
	sc.Before(provisionConformance)
	sc.After(restoreConformance)
	sc.Given(`^a copy of the feed plugin$`, aCopyOfTheFeedPlugin)
	sc.Given(`^the plugin "([^"]*)", which keeps every rule$`, thePluginWhichKeepsEveryRule)
	sc.Given(`^the copy's plugin\.json spells the key "([^"]*)" as "([^"]*)"$`, theCopySpellsTheKeyAs)
	sc.Given(`^the copy's plugin\.json lists an empty hook$`, theCopyListsAnEmptyHook)
	sc.Given(`^the copy's plugin\.json has the id "([^"]*)"$`, theCopyHasTheID)
	sc.Given(`^the copy's plugin\.json has the setting key "([^"]*)" for "([^"]*)"$`, theCopyHasTheSettingKeyFor)
	sc.Given(`^the copy's plugin\.json lists the hook "([^"]*)"$`, theCopyListsTheHook)
	sc.Given(`^the copy's plugin\.json lists the hook "([^"]*)" twice$`, theCopyListsTheHookTwice)
	sc.Given(`^the copy's plugin\.json lists the hooks "([^"]*)" and "([^"]*)"$`, theCopyListsTheHooks)
	sc.Given(`^the copy's plugin\.json lists no hook$`, theCopyListsNoHook)
	initializeEventsFaults(sc)
	sc.Given(`^(GOPHENBERG_SDKTEST_[A-Z_]+) is "([^"]*)"$`, theKitSettingIs)
	sc.When(`^the author runs the kit on the copy$`, theAuthorRunsTheKitOnTheCopy)
	sc.When(`^the author runs the kit on "([^"]*)"$`, theAuthorRunsTheKitOn)
	sc.When(`^the author's own test reads the (\w+) setting "([^"]*)" with Text from the kit's settings for the copy$`,
		theAuthorsOwnTestReadsTheSettingWithText)
	sc.When(`^the author's own test sets "([^"]*)" to "([^"]*)" on the kit's settings for the copy$`,
		theAuthorsOwnTestSets)
	sc.Then(`^the kit gives no finding$`, theKitGivesNoFinding)
	sc.Then(`^the kit gives a finding under the rule "([^"]*)" whose problem reads: (.+)$`, theKitGivesAFindingUnder)
	sc.Then(`^the kit gives these findings, in this order:$`, theKitGivesTheseFindingsInOrder)
	sc.Then(`^the finding under the rule "([^"]*)" prints as:$`, theFindingUnderPrintsAs)
	sc.Then(`^that test fails, naming the rule "([^"]*)" and the problem: (.+)$`, thatTestFailsNaming)
	sc.Then(`^the read answers "([^"]*)"$`, theReadAnswers)
	sc.Then(`^the kit's settings for the copy answer (\d+) for the count setting "([^"]*)"$`, theSettingsAnswerTheCount)
	sc.Then(`^the kit's settings for the copy answer "([^"]*)" for the text setting "([^"]*)"$`, theSettingsAnswerTheText)
	sc.Then(`^that test has not failed$`, thatTestHasNotFailed)
}

// initializeEventsFaults binds the steps that give the events plugin a fault.
func initializeEventsFaults(sc *godog.ScenarioContext) {
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from Register$`, thePluginAnswersTheErrorFromRegister)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from every Register after the first (\d+)$`,
		thePluginAnswersTheErrorFromRegisterAfterCalls)
	sc.Given(`^the plugin "([^"]*)" answers a plugin pointer it never set from Register$`,
		thePluginAnswersANilPluginPointerFromRegister)
	sc.Given(`^the plugin "([^"]*)" calls itself "([^"]*)"$`, thePluginCallsItself)
	sc.Given(`^the plugin "([^"]*)" lists no hook and has no hook method$`, thePluginListsNoHookAndHasNoHookMethod)
	sc.Given(`^the plugin "([^"]*)" runs a statement on the database share in Register$`,
		thePluginRunsAStatementInRegister)
	sc.Given(`^the plugin "([^"]*)" reads the accounts in Register$`, thePluginReadsTheAccountsInRegister)
	sc.Given(`^the plugin "([^"]*)" answers no handler from Routes$`, thePluginAnswersNoHandlerFromRoutes)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from Stop before any Start$`,
		thePluginAnswersTheErrorFromStopBeforeAnyStart)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from the second Start$`,
		thePluginAnswersTheErrorFromTheSecondStart)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from a Start whose context has no deadline$`,
		thePluginAnswersTheErrorFromAStartWithoutDeadline)
	sc.Given(`^the plugin "([^"]*)" answers an error pointer it never set from a Start whose context has no deadline$`,
		thePluginAnswersANilErrorPointerFromAStartWithoutDeadline)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from every Start$`,
		thePluginAnswersTheErrorFromEveryStart)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from Stop after a failed Start$`,
		thePluginAnswersTheErrorFromStopAfterAFailedStart)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from Stop after a Start whose context has no deadline$`,
		thePluginAnswersTheErrorFromStopAfterAStartWithoutDeadline)
	sc.Given(`^the plugin "([^"]*)" panics with "([^"]*)" in the second Stop after the first Start$`,
		thePluginPanicsInTheSecondStop)
	sc.Given(`^the plugin "([^"]*)" answers the error "([^"]*)" from Stop after HeadTags$`,
		thePluginAnswersTheErrorFromStopAfterHeadTags)
	sc.Given(`^the plugin "([^"]*)" panics with "([^"]*)" in HeadTags$`, thePluginPanicsInHeadTags)
	sc.Given(`^the plugin "([^"]*)" reads the undeclared key "([^"]*)" in Start$`, thePluginReadsTheUndeclaredKeyInStart)
	sc.Given(`^the plugin "([^"]*)" reads the (\w+) setting "([^"]*)" with Text in Start$`,
		thePluginReadsTheSettingWithTextInStart)
	sc.Given(`^the plugin "([^"]*)" reads the core setting "([^"]*)" in Start$`, thePluginReadsTheCoreSettingInStart)
	sc.Given(`^the plugin "([^"]*)" takes (\S+) in Register$`, thePluginTakesInRegister)
	sc.Given(`^the plugin "([^"]*)" takes (\S+) in every Register after the first (\d+)$`,
		thePluginTakesInRegisterAfterCalls)
	sc.Given(`^the plugin "([^"]*)" leaves a goroutine running after Start$`,
		thePluginLeavesAGoroutineRunningAfterStart)
	sc.Given(`^the plugin "([^"]*)" launches a goroutine from Start that runs until the context of Start ends$`,
		thePluginRunsAGoroutineUntilStartContextEnds)
	sc.Given(`^the plugin "([^"]*)" has a file "([^"]*)" that embeds sdk\.HostOnly on line (\d+)$`,
		thePluginHasAFileThatEmbedsHostOnly)
}
