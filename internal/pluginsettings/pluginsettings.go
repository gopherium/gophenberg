// SPDX-License-Identifier: Apache-2.0

// Package pluginsettings checks each plugin's declared settings, works out their values and lends each plugin a reader.
package pluginsettings

import (
	"cmp"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/sdk"
	"github.com/gopherium/gophenberg/sdk/rules"
)

// settingsRules are the variable prefix and the reserved key starts every plugin's settings follow.
var settingsRules = settings.Rules{Prefix: rules.SettingsPrefix, Reserved: rules.ReservedSettingStarts()}

// plugin is one plugin the set was handed: its checked settings and their environment values, or its rejection.
type plugin struct {
	schema    settings.Schema
	env       map[string]string
	rejection error
}

// Set holds every plugin it was handed, the current values of each accepted one, and the core values plugins may read.
type Set struct {
	values         atomic.Pointer[map[string]settings.Values]
	changeLock     sync.Mutex
	plugins        map[string]*plugin
	core           map[string]string
	logger         *slog.Logger
	loggedMessages sync.Map
}

// New checks and resolves each plugin's declared settings over getenv, logging misreads to logger.
func New(settingsByPlugin map[string][]wire.Setting, getenv func(string) string, logger *slog.Logger) *Set {
	set := &Set{
		plugins: make(map[string]*plugin, len(settingsByPlugin)),
		core:    coreOf(getenv),
		logger:  cmp.Or(logger, slog.New(slog.DiscardHandler)),
	}
	values := make(map[string]settings.Values, len(settingsByPlugin))
	for id, declaredSettings := range settingsByPlugin {
		entry, pluginValues := pluginOf(id, declaredSettings, getenv)
		set.plugins[id] = entry
		if entry.rejection == nil {
			values[id] = pluginValues
		}
	}
	set.values.Store(&values)
	return set
}

// For returns plugin id's reader, one with no keys for a plugin that declares none.
func (s *Set) For(id string) sdk.Settings {
	return &reader{set: s, id: id}
}

// Rejection returns why plugin id's settings were rejected, nil when they were not.
func (s *Set) Rejection(id string) error {
	entry, isKnown := s.plugins[id]
	if !isKnown {
		return nil
	}
	return entry.rejection
}

// pluginOf returns plugin id's checked settings, the variables it reads from getenv and the values they work out to.
func pluginOf(id string, declaredSettings []wire.Setting, getenv func(string) string) (*plugin, settings.Values) {
	schema, err := settings.Check(id, declaredSettings, settingsRules)
	if err != nil {
		return &plugin{rejection: err}, nil
	}
	envValues := make(map[string]string, len(schema.Fields))
	for _, field := range schema.Fields {
		envValues[field.Env] = getenv(field.Env)
	}
	values, _, err := schema.Resolve(settings.Sources{Env: envValues})
	if err != nil {
		return &plugin{rejection: err}, nil
	}
	return &plugin{schema: schema, env: envValues}, values
}
