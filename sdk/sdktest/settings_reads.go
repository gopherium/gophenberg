// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"fmt"
	"slices"
	"time"

	"github.com/gopherium/framework/pluginkit/settings"

	"github.com/gopherium/gophenberg/sdk/rules"
)

const (
	// ruleSettingsReads is the rule that a plugin reads only settings it declares, each with the method for its type.
	ruleSettingsReads = "settings-reads"
	// fixSettingsReads is the fix of a read that breaks the rule settings-reads.
	fixSettingsReads = "Read only the keys plugin.json declares under settings, each with the method for its type, " +
		"and only the core settings the site lends to plugins."
)

// readerMethods names the method of Settings that reads each setting type, Text for a choice as for a text.
var readerMethods = map[string]string{
	settings.TypeText:     "Text",
	settings.TypeCount:    "Count",
	settings.TypeFlag:     "Flag",
	settings.TypeDuration: "Duration",
	settings.TypeChoice:   "Text",
	settings.TypeSecret:   "Secret",
	settings.TypeLines:    "Lines",
}

// Text returns a text or choice setting.
func (s *Settings) Text(key string) string {
	s.test.Helper()
	return s.valueOf(key, "Text").Text
}

// Count returns a count setting.
func (s *Settings) Count(key string) int {
	s.test.Helper()
	return s.valueOf(key, "Count").Count
}

// Flag returns a flag setting.
func (s *Settings) Flag(key string) bool {
	s.test.Helper()
	return s.valueOf(key, "Flag").Flag
}

// Duration returns a duration setting.
func (s *Settings) Duration(key string) time.Duration {
	s.test.Helper()
	return s.valueOf(key, "Duration").Duration
}

// Lines returns a lines setting as a new slice on every call.
func (s *Settings) Lines(key string) []string {
	s.test.Helper()
	return slices.Clone(s.valueOf(key, "Lines").Lines)
}

// Secret returns a secret setting.
func (s *Settings) Secret(key string) string {
	s.test.Helper()
	return s.valueOf(key, "Secret").Secret.Reveal()
}

// Core returns a core setting from the list the site publishes, such as TRUSTED_PROXIES.
func (s *Settings) Core(name string) string {
	s.test.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(rules.CoreSettings(), name) {
		s.noteMisread(fmt.Sprintf("%s read the core setting %s, which the site does not lend to plugins", s.pluginID, name))
	}
	return s.coreValues[name]
}

// valueOf returns the value of key when method is the method for its type, else the zero value with the misread noted.
func (s *Settings) valueOf(key, method string) settings.Value {
	s.test.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	value, isDeclared := s.values[key]
	if !isDeclared {
		s.noteMisread(fmt.Sprintf("%s read %s, a key its plugin.json does not declare", s.pluginID, key))
		return settings.Value{}
	}
	if readerMethods[value.Type] != method {
		s.noteMisread(fmt.Sprintf("%s read %s, a %s setting, with %s", s.pluginID, key, value.Type, method))
		return settings.Value{}
	}
	return value
}

// noteMisread keeps the finding of a misread with problem and fails the test with it, the first time it comes up.
func (s *Settings) noteMisread(problem string) {
	s.test.Helper()
	finding := Finding{Rule: ruleSettingsReads, Problem: problem, Fix: fixSettingsReads}
	if slices.Contains(s.misreadFindings, finding) {
		return
	}
	s.misreadFindings = append(s.misreadFindings, finding)
	s.test.Errorf("%s", finding)
}

// misreads returns the finding of each misread so far, each once, in order, as a new slice on every call.
func (s *Settings) misreads() []Finding {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.misreadFindings)
}
