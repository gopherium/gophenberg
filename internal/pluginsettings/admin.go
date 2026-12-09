// SPDX-License-Identifier: Apache-2.0

package pluginsettings

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/gopherium/framework/pluginkit/settings"
)

// rejectedValueMessage is the log message of a saved value its field no longer takes.
const rejectedValueMessage = "plugin setting stored value rejected, the default applies"

// ErrPluginUnknown marks a plugin id no compiled plugin has.
var ErrPluginUnknown = errors.New("pluginsettings: no compiled plugin has this id")

// ErrSettingsRejected marks a save for a plugin whose settings were rejected at start.
var ErrSettingsRejected = errors.New("pluginsettings: the plugin's settings were rejected at start")

// rejectedValueKey names one plugin's saved value under one key that its field rejected, logged once.
type rejectedValueKey struct {
	plugin string
	key    string
}

// Load reads every saved value from store, works out each plugin's values from them and swaps them in.
func (s *Set) Load(ctx context.Context, store Store) error {
	s.changeLock.Lock()
	defer s.changeLock.Unlock()
	savedByPlugin, err := store.Saved(ctx)
	if err != nil {
		return err
	}
	values := make(map[string]settings.Values, len(s.plugins))
	for id, entry := range s.plugins {
		if entry.rejection == nil {
			values[id] = s.valuesOf(id, entry, savedByPlugin[id])
		}
	}
	s.values.Store(&values)
	return nil
}

// Fields returns plugin id's settings described for a form, and false when no compiled plugin has the id.
func (s *Set) Fields(id string) ([]settings.FormField, bool) {
	entry, isKnown := s.plugins[id]
	if !isKnown {
		return nil, false
	}
	if entry.rejection != nil {
		return []settings.FormField{}, true
	}
	return entry.schema.FormFields((*s.values.Load())[id]), true
}

// Save checks change for plugin id, saves it through store and swaps in the values it works out to.
func (s *Set) Save(ctx context.Context, store Store, id string, change map[string]string) error {
	entry, err := s.entryToChange(id)
	if err != nil {
		return err
	}
	if err = entry.schema.CheckChange(change, entry.env); err != nil {
		return err
	}
	s.changeLock.Lock()
	defer s.changeLock.Unlock()
	savedValues, err := saveChange(ctx, store, id, change)
	if err != nil {
		return err
	}
	nextValues := maps.Clone(*s.values.Load())
	nextValues[id] = s.valuesOf(id, entry, savedValues)
	s.values.Store(&nextValues)
	return nil
}

// entryToChange returns plugin id's entry, or why no change to its settings can be saved.
func (s *Set) entryToChange(id string) (*plugin, error) {
	entry, isKnown := s.plugins[id]
	if !isKnown {
		return nil, ErrPluginUnknown
	}
	if entry.rejection != nil {
		return nil, fmt.Errorf("%w: %w", ErrSettingsRejected, entry.rejection)
	}
	return entry, nil
}

// saveChange saves change for plugin id through store and returns the stored values with the change applied.
func saveChange(ctx context.Context, store Store, id string, change map[string]string) (map[string]string, error) {
	var savedValues map[string]string
	err := store.Change(ctx, id, func(storedValues map[string]string) (map[string]string, error) {
		maps.Copy(storedValues, change)
		savedValues = storedValues
		return change, nil
	})
	return savedValues, err
}

// valuesOf returns plugin id's values from its environment and savedValues, logging each saved value it rejects once.
func (s *Set) valuesOf(id string, entry *plugin, savedValues map[string]string) settings.Values {
	values, rejectedValues, _ := entry.schema.Resolve(settings.Sources{Env: entry.env, Saved: savedValues})
	for _, report := range rejectedValues {
		s.logRejectedValue(id, report)
	}
	return values
}

// logRejectedValue logs at warn level that the default applies in place of plugin id's saved value, once per key.
func (s *Set) logRejectedValue(id string, report settings.RejectedSavedValue) {
	logKey := rejectedValueKey{plugin: id, key: report.Key}
	if _, isLogged := s.loggedMessages.LoadOrStore(logKey, true); isLogged {
		return
	}
	rejection := new(settings.ValueError)
	errors.As(report.Err, &rejection)
	s.logger.Warn(rejectedValueMessage, "plugin", id, "key", report.Key, "reason", rejection.Reason)
}
