// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"slices"
	"strings"
	"testing"

	"github.com/gopherium/gophenberg/sdk"
)

// kitFakesOf returns the kit's share, content reader, account reader and settings deps lends, failing t on another.
func kitFakesOf(t *testing.T, deps sdk.Deps) (*DB, *Content, *Accounts, *Settings) {
	t.Helper()
	share, isKitShare := deps.DB.(*DB)
	content, isKitContent := deps.Content.(*Content)
	accounts, isKitAccounts := deps.Accounts.(*Accounts)
	reader, isKitSettings := deps.Settings.(*Settings)
	if !isKitShare || !isKitContent || !isKitAccounts || !isKitSettings {
		t.Fatalf("Deps() lends %T, %T, %T and %T, want the kit's DB, Content, Accounts and Settings",
			deps.DB, deps.Content, deps.Accounts, deps.Settings)
	}
	return share, content, accounts, reader
}

func TestDepsLendsTheKitsFakesOverTheSettingsOfThePlugin(t *testing.T) {
	t.Parallel()

	test := &recorder{}

	share, content, accounts, reader := kitFakesOf(t, Deps(test, eventsDir))

	if engine := share.Engine(); engine != sdk.Postgres {
		t.Errorf("Deps().DB.Engine() = %s, want %s", engine, sdk.Postgres)
	}
	_, shareErr := share.Exec(t.Context(), "DELETE FROM events")
	posts, contentErr := content.ListPublished(t.Context(), "post", 20)
	people, accountsErr := accounts.People(t.Context(), []sdk.ID{editorID}, 64)
	if shareErr != nil || contentErr != nil || accountsErr != nil {
		t.Errorf("the share, the content and the accounts answer %v, %v and %v, want each open with no error",
			shareErr, contentErr, accountsErr)
	}
	if len(posts) != 0 || len(people) != 0 {
		t.Errorf("Deps() lends %d items and %d people, want none of either", len(posts), len(people))
	}
	if got := valuesText(reader); got != eventsDefaults {
		t.Errorf("Deps().Settings read %s, want the defaults of the plugin %s", got, eventsDefaults)
	}
	if failures := test.failureTexts(); len(failures) != 0 {
		t.Errorf("Deps() failed the test: %q", failures)
	}
}

func TestDepsLendsADatabaseAddressOnTheRangeKeptForDocumentation(t *testing.T) {
	t.Parallel()

	deps := Deps(&recorder{}, eventsDir)

	if want := "postgres://postgres@192.0.2.1:5432/none"; deps.DatabaseURL != want {
		t.Errorf("Deps().DatabaseURL = %q, want %q, where no database answers", deps.DatabaseURL, want)
	}
}

func TestDepsLendsNewFakesOnEveryCall(t *testing.T) {
	t.Parallel()

	test := &recorder{}
	firstDeps, secondDeps := Deps(test, eventsDir), Deps(test, eventsDir)

	_, _ = firstDeps.DB.Exec(t.Context(), "DELETE FROM events")
	_, _ = firstDeps.Content.ListPublished(t.Context(), "post", 20)
	firstDeps.Settings.Text("seats")

	share, _ := secondDeps.DB.(*DB)
	content, _ := secondDeps.Content.(*Content)
	reader, _ := secondDeps.Settings.(*Settings)
	if share == nil || content == nil || reader == nil {
		t.Fatalf("Deps() lends %T, %T and %T, want the kit's DB, Content and Settings",
			secondDeps.DB, secondDeps.Content, secondDeps.Settings)
	}
	if len(share.Statements()) != 0 || len(content.Requests()) != 0 || len(reader.misreads()) != 0 {
		t.Errorf("the second Deps() holds %q, %v and %v from the first one's use, want nothing",
			share.Statements(), content.Requests(), reader.misreads())
	}
	if firstDeps.Accounts == secondDeps.Accounts {
		t.Error("two calls of Deps() lend the same accounts, want new ones on every call")
	}
}

func TestAMisreadThroughTheSettingsOfDepsFailsTheTest(t *testing.T) {
	t.Parallel()

	test := &recorder{}
	deps := Deps(test, eventsDir)

	answer := deps.Settings.Text("seats")

	want := []string{misreadText("events read seats, a count setting, with Text")}
	if failures := test.failureTexts(); answer != "" || !slices.Equal(failures, want) {
		t.Errorf("Text(seats) = %q with the failures %q, want no answer and %q", answer, failures, want)
	}
}

func TestDepsFailsTheTestOnAPluginJSONTheSiteRejects(t *testing.T) {
	t.Parallel()

	test := &recorder{}

	deps := Deps(test, "testdata/misspelled-key")

	want := []string{`NewSettings("testdata/misspelled-key"): plugin.json: the key "Name" must be spelled "name"`}
	if failures := test.failureTexts(); !slices.Equal(failures, want) {
		t.Fatalf("Deps() failed the test with %q, want %q", failures, want)
	}
	blamedFunction := test.blamedFunctions()[0]
	if !strings.HasSuffix(blamedFunction, ".TestDepsFailsTheTestOnAPluginJSONTheSiteRejects") {
		t.Errorf("the failure is blamed on %s, want this test, the caller of Deps", blamedFunction)
	}
	if deps.Settings == nil || deps.DB == nil || deps.Content == nil || deps.Accounts == nil {
		t.Errorf("Deps() = %+v, want every part lent even so, as a real test stops at the failure", deps)
	}
}
