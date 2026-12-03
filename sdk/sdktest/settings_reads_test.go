// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// undeclaredProblem is the problem of a read by the events plugin of max_seats, a key its plugin.json does not declare.
const undeclaredProblem = "events read max_seats, a key its plugin.json does not declare"

// misreadText returns how the finding of a misread with problem prints.
func misreadText(problem string) string {
	return problem + "\n" +
		"Fix: Read only the keys plugin.json declares under settings, each with the method for its type, " +
		"and only the core settings the site lends to plugins.\n" +
		"Rule: https://docs.gophenberg.org/extending/test-a-plugin/#settings-reads"
}

func TestAMisreadFailsTheTestWithItsFindingAndAnswersTheZeroValue(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		read    func(*Settings) any
		zero    any
		problem string
	}{
		{"Text of an undeclared key", func(s *Settings) any { return s.Text("max_seats") }, "", undeclaredProblem},
		{"Count of an undeclared key", func(s *Settings) any { return s.Count("max_seats") }, 0, undeclaredProblem},
		{"Flag of an undeclared key", func(s *Settings) any { return s.Flag("max_seats") }, false, undeclaredProblem},
		{"Duration of an undeclared key", func(s *Settings) any { return s.Duration("max_seats") }, time.Duration(0),
			undeclaredProblem},
		{"Lines of an undeclared key", func(s *Settings) any { return s.Lines("max_seats") }, []string(nil),
			undeclaredProblem},
		{"Secret of an undeclared key", func(s *Settings) any { return s.Secret("max_seats") }, "", undeclaredProblem},
		{"Text of a count", func(s *Settings) any { return s.Text("seats") }, "",
			"events read seats, a count setting, with Text"},
		{"Count of a text", func(s *Settings) any { return s.Count("title") }, 0,
			"events read title, a text setting, with Count"},
		{"Flag of a count", func(s *Settings) any { return s.Flag("seats") }, false,
			"events read seats, a count setting, with Flag"},
		{"Duration of a flag", func(s *Settings) any { return s.Duration("waitlist") }, time.Duration(0),
			"events read waitlist, a flag setting, with Duration"},
		{"Lines of a duration", func(s *Settings) any { return s.Lines("reminder") }, []string(nil),
			"events read reminder, a duration setting, with Lines"},
		{"Secret of a choice", func(s *Settings) any { return s.Secret("layout") }, "",
			"events read layout, a choice setting, with Secret"},
		{"Text of a lines", func(s *Settings) any { return s.Text("venues") }, "",
			"events read venues, a lines setting, with Text"},
		{"Text of a secret", func(s *Settings) any { return s.Text("mail_key") }, "",
			"events read mail_key, a secret setting, with Text"},
		{"Core of a name the site does not lend", func(s *Settings) any { return s.Core("SITE_NAME") }, "",
			"events read the core setting SITE_NAME, which the site does not lend to plugins"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			reader, test := eventsSettings()

			answer := testCase.read(reader)

			if got, want := fmt.Sprintf("%#v", answer), fmt.Sprintf("%#v", testCase.zero); got != want {
				t.Errorf("the misread answers %s, want the zero value %s", got, want)
			}
			want := []string{misreadText(testCase.problem)}
			if failures := test.failureTexts(); !slices.Equal(failures, want) {
				t.Errorf("the misread failed the test with %q, want %q", failures, want)
			}
		})
	}
}

func TestAMisreadOfASecretKeepsItsValueOutOfTheFailure(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()
	reader.Set("mail_key", "a secret no failure may print")

	answer := reader.Text("mail_key")

	failures := test.failureTexts()
	if len(failures) != 1 || strings.Contains(failures[0], "a secret no failure may print") {
		t.Errorf("Text(mail_key) failed the test with %q, want one failure that holds no secret", failures)
	}
	if answer != "" || reader.Secret("mail_key") != "a secret no failure may print" {
		t.Errorf("Text(mail_key) = %q, Secret(mail_key) = %q, want no answer from Text and the secret from Secret",
			answer, reader.Secret("mail_key"))
	}
}

func TestAMisreadFailsTheTestOnceHoweverOftenItRepeats(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()

	for range 3 {
		reader.Text("seats")
		reader.Core("SITE_NAME")
	}

	want := []string{
		misreadText("events read seats, a count setting, with Text"),
		misreadText("events read the core setting SITE_NAME, which the site does not lend to plugins"),
	}
	if failures := test.failureTexts(); !slices.Equal(failures, want) {
		t.Errorf("three rounds of two misreads failed the test with %q, want each once, %q", failures, want)
	}
}

func TestMisreadsAndChangesFromManyGoroutinesFailTheTestOnce(t *testing.T) {
	t.Parallel()

	reader, test := eventsSettings()
	var goroutines sync.WaitGroup
	for range 20 {
		goroutines.Go(func() {
			reader.Set("seats", "5")
			reader.SetCore("TRUSTED_PROXIES", "192.0.2.0/24")
			_, _ = reader.Count("seats"), reader.Core("TRUSTED_PROXIES")
			reader.Text("seats")
		})
	}
	goroutines.Wait()

	want := []string{misreadText("events read seats, a count setting, with Text")}
	if failures := test.failureTexts(); !slices.Equal(failures, want) {
		t.Errorf("one misread from 20 goroutines failed the test with %q, want it once, %q", failures, want)
	}
}

func TestLinesAnswersANewSliceOnEveryCall(t *testing.T) {
	t.Parallel()

	reader, _ := eventsSettings()

	earlierLines := reader.Lines("venues")
	for i := range earlierLines {
		earlierLines[i] = "changed by the caller"
	}

	if got, want := reader.Lines("venues"), []string{"Main hall", "Garden"}; !slices.Equal(got, want) {
		t.Errorf("Lines(venues) = %q, want %q, untouched by a change to an earlier answer", got, want)
	}
}

func TestAPluginThatDeclaresNoSettingsGetsAReaderWithNoKeys(t *testing.T) {
	t.Parallel()

	test := &recorder{}
	reader := NewSettings(test, "testdata/no-settings")

	answer := reader.Text("title")

	want := []string{misreadText("notes read title, a key its plugin.json does not declare")}
	if failures := test.failureTexts(); answer != "" || !slices.Equal(failures, want) {
		t.Errorf("Text(title) = %q with the failures %q, want no answer and %q", answer, failures, want)
	}
}

func TestTheKitsOwnReaderKeepsEachMisreadOnceInOrderAndFailsNoTest(t *testing.T) {
	t.Parallel()

	reader, err := newSettings(eventsManifest(t))
	if err != nil {
		t.Fatalf("newSettings() error = %v, want nil", err)
	}
	if got := valuesText(reader); got != eventsDefaults || len(reader.misreads()) != 0 {
		t.Fatalf("the settings read %s with the misreads %v, want the defaults %s and no misread",
			got, reader.misreads(), eventsDefaults)
	}

	reader.Text("seats")
	reader.Count("max_seats")
	reader.Text("seats")
	reader.Core("SITE_NAME")

	fix := "Read only the keys plugin.json declares under settings, each with the method for its type, " +
		"and only the core settings the site lends to plugins."
	want := []Finding{
		{Rule: "settings-reads", Problem: "events read seats, a count setting, with Text", Fix: fix},
		{Rule: "settings-reads", Problem: undeclaredProblem, Fix: fix},
		{Rule: "settings-reads", Fix: fix,
			Problem: "events read the core setting SITE_NAME, which the site does not lend to plugins"},
	}
	if got := reader.misreads(); !slices.Equal(got, want) {
		t.Errorf("misreads() = %v, want %v", got, want)
	}
}

func TestMisreadsAnswersANewSliceOnEveryCall(t *testing.T) {
	t.Parallel()

	reader, _ := newSettings(eventsManifest(t))
	reader.Text("seats")

	earlierMisreads := reader.misreads()
	for i := range earlierMisreads {
		earlierMisreads[i].Problem = "changed by the caller"
	}

	if got := reader.misreads(); len(got) != 1 || got[0].Problem != "events read seats, a count setting, with Text" {
		t.Errorf("misreads() = %v, want the one misread, untouched by a change to an earlier answer", got)
	}
}
