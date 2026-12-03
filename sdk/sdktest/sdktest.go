// SPDX-License-Identifier: Apache-2.0

// Package sdktest checks a Gophenberg plugin against the plugin rules and lends its tests what only the site builds.
package sdktest

// docsAddress is the address of the docs page whose parts explain the rules, each part named after its rule.
const docsAddress = "https://docs.gophenberg.org/extending/test-a-plugin/"

// Finding is one rule a plugin breaks: the rule's name, what is wrong and how to fix it.
type Finding struct {
	Rule    string
	Problem string
	Fix     string
}

// String returns the finding as three lines: its problem, its fix and the address of the docs part of its rule.
func (f Finding) String() string {
	return f.Problem + "\nFix: " + f.Fix + "\nRule: " + docsAddress + "#" + f.Rule
}
