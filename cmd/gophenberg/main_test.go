// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/app"
	"github.com/gopherium/gophenberg/sdk"
)

const unreachableDatabaseURL = "postgres://postgres:gophenberg@localhost:9/postgres?sslmode=disable&connect_timeout=1"

// registrationOutcome registers every compiled plugin over empty dependencies, answering the outcome.
func registrationOutcome() pluginkit.RegisterOutcome[sdk.Plugin] {
	return pluginkit.RegisterEach(pluginRegistrations, func(string) sdk.Deps {
		return sdk.Deps{}
	})
}

// idsOf returns the id of each plugin.
func idsOf(plugins []sdk.Plugin) []string {
	ids := make([]string, 0, len(plugins))
	for _, plugin := range plugins {
		ids = append(ids, plugin.ID())
	}
	return ids
}

// topLevelNames returns every name the package's own files declare, imports aside, sorted.
func topLevelNames(t *testing.T) []string {
	t.Helper()
	fileNames, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("listing the package files: %v", err)
	}
	var names []string
	for _, fileName := range fileNames {
		if strings.HasSuffix(fileName, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), fileName, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s: %v", fileName, err)
		}
		for _, decl := range file.Decls {
			names = append(names, namesOf(decl)...)
		}
	}
	slices.Sort(names)
	return names
}

// namesOf returns the names one declaration brings in, imports aside.
func namesOf(decl ast.Decl) []string {
	if funcDecl, ok := decl.(*ast.FuncDecl); ok {
		return []string{funcDecl.Name.Name}
	}
	genDecl, ok := decl.(*ast.GenDecl)
	if !ok {
		return nil
	}
	var names []string
	for _, spec := range genDecl.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			names = append(names, spec.Name.Name)
		case *ast.ValueSpec:
			for _, name := range spec.Names {
				names = append(names, name.Name)
			}
		}
	}
	return names
}

func TestTheMainPackageHoldsOnlyTheWiring(t *testing.T) {
	t.Parallel()

	names := topLevelNames(t)

	if want := []string{"main", "pluginIndex", "pluginRegistrations"}; !slices.Equal(names, want) {
		t.Errorf("package main declares %v, want only %v, the rest belongs in internal/app", names, want)
	}
}

func TestPluginIndexHoldsTheManifestOfEveryCompiledPluginInWiringOrder(t *testing.T) {
	t.Parallel()

	var manifests []wire.Manifest
	if err := json.Unmarshal(pluginIndex, &manifests); err != nil {
		t.Fatalf("reading the plugin index: %v", err)
	}

	indexIDs := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		indexIDs = append(indexIDs, manifest.ID)
	}
	wiringIDs := make([]string, 0, len(pluginRegistrations))
	for _, registration := range pluginRegistrations {
		wiringIDs = append(wiringIDs, registration.ID)
	}
	if !slices.Equal(indexIDs, wiringIDs) {
		t.Errorf("the plugin index holds %v, want the compiled plugins %v in wiring order", indexIDs, wiringIDs)
	}
}

func TestPluginRegistrationsWireEveryManifestedPlugin(t *testing.T) {
	t.Parallel()

	outcome := registrationOutcome()

	if len(outcome.Failed) != 0 {
		t.Fatalf("RegisterEach() failed %+v, want none", outcome.Failed)
	}
	if ids := idsOf(outcome.Registered); !slices.Contains(ids, "feed") {
		t.Errorf("RegisterEach() registered %v, want the feed plugin among them", ids)
	}
}

func TestPluginRegistrationsOfferCommands(t *testing.T) {
	t.Parallel()

	program := app.Program(testkit.Getenv(nil), pluginRegistrations)
	call := gonsole.Call{Env: program.Env, Describe: true}

	loaded, err := program.Plugins(t.Context(), call)

	if err != nil || loaded.Failed != nil {
		t.Fatalf("Plugins() = %v with %v failed, want every compiled plugin registered", err, loaded.Failed)
	}
	defer func() { _ = loaded.Release(context.WithoutCancel(t.Context())) }()
	for _, group := range loaded.Groups {
		for _, command := range group.Commands {
			if !strings.HasPrefix(command.Name, group.Namespace+":") {
				t.Errorf("plugin %s offers %q, want every command under its id", group.Namespace, command.Name)
			}
		}
	}
}

func TestAFeedWhoseSettingsAreRejectedShowsUnderNotLoaded(t *testing.T) {
	t.Parallel()

	env := testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":       unreachableDatabaseURL,
		"GOPHENBERG_PLUGIN_FEED__ITEMS": "banana",
	})

	listResult := testkit.Run(t, app.ProgramWithIndex(env, pluginRegistrations, pluginIndex), "", "list")
	checkResult := testkit.Run(t, app.ProgramWithIndex(env, pluginRegistrations, pluginIndex), "", "check")

	_, notLoadedPart, hasNotLoadedPart := strings.Cut(listResult.Stdout, "\nNot loaded:\n")
	if listResult.Code != gonsole.ExitDone || !hasNotLoadedPart {
		t.Errorf("list = %d, stdout %q, want 0 and a Not loaded part", listResult.Code, listResult.Stdout)
	}
	if !strings.Contains(notLoadedPart, "GOPHENBERG_PLUGIN_FEED__ITEMS") {
		t.Errorf("Not loaded part %q, want the feed under it naming its rejected setting", notLoadedPart)
	}
	if checkResult.Code != gonsole.ExitFailed ||
		!strings.Contains(checkResult.Stderr, "GOPHENBERG_PLUGIN_FEED__ITEMS") {
		t.Errorf("check = %d with stderr %q, want 1 and the feed setting named", checkResult.Code, checkResult.Stderr)
	}
}
