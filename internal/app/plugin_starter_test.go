// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole"
	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/wire"

	"github.com/gopherium/gophenberg/internal/pluginstarter/noticeboard"
	"github.com/gopherium/gophenberg/internal/seed"
)

const (
	// noticesPath is the address of the starter plugin that lists the notices.
	noticesPath = "/api/plugins/notice-board/notices"
	// newNoticePath is the address of the starter plugin that stores a notice.
	newNoticePath = "/api/plugins/notice-board/notices/new"
)

// starterBinary returns a binary with the starter plugin alone.
func starterBinary(t *testing.T) binary {
	t.Helper()
	manifest, err := wire.Read(os.DirFS("../pluginstarter/noticeboard"))
	if err != nil {
		t.Fatalf("reading the manifest of the starter plugin: %v", err)
	}
	index, err := json.Marshal([]wire.Manifest{manifest})
	if err != nil {
		t.Fatal(err)
	}
	return binaryOf(listedAs(manifest.ID, noticeboard.Register), index)
}

// starterSite serves the starter plugin over databaseURL, showing two notices, its client signed in as an author.
func starterSite(t *testing.T, databaseURL string) *backgroundSite {
	t.Helper()
	settings := map[string]string{
		"GOPHENBERG_DATABASE_URL": databaseURL, "GOPHENBERG_UPDATE_CHECKS": "false",
		"GOPHENBERG_PLUGIN_NOTICE_BOARD__SHOWN_NOTICES": "2",
	}
	got := testkit.Run(t, Program(testkit.Getenv(settings), noPlugins), typedPassword+"\n", "account:create-admin",
		"-email", seed.AuthorEmail, "-name", seed.AuthorName, "-role", "author")
	if got.Code != gonsole.ExitDone {
		t.Fatalf("account:create-admin = %d with stderr %q, want 0", got.Code, got.Stderr)
	}
	site := startBackgroundSite(t, settings, starterBinary(t))
	t.Cleanup(func() { exitCodeAfterStop(site) })
	if err := awaitListening(site); err != nil {
		t.Fatal(err)
	}
	client, err := clientSignedInAs(site.base, seed.AuthorEmail)
	if err != nil {
		t.Fatal(err)
	}
	site.client = client
	return site
}

func TestTheStarterPluginAnswersItsNewestNoticesFirstOnBothEngines(t *testing.T) {
	t.Parallel()

	for name, engine := range map[string]operatorEngine{"postgres": postgresOperators(), "sqlite": sqliteOperators()} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			site := starterSite(t, engine.empty(t))

			for _, message := range []string{"The shop opens at nine", "The café closes at six", "Bread, 😀 and milk"} {
				answer, err := site.post(newNoticePath, `{"message": "`+message+`"}`)
				if err != nil || answer.status != http.StatusCreated {
					t.Fatalf("POST %s = %d and %q (%v), want 201", newNoticePath, answer.status, answer.body, err)
				}
				time.Sleep(time.Second)
			}

			answer, err := siteResponseOf(http.Get(site.base + noticesPath))
			if err != nil || answer.status != http.StatusOK {
				t.Fatalf("GET %s = %d and %q (%v), want 200", noticesPath, answer.status, answer.body, err)
			}
			var notices []struct{ Message string }
			if err := json.Unmarshal(answer.body, &notices); err != nil || len(notices) != 2 {
				t.Fatalf("GET %s = %s (%v), want the 2 notices the setting says", noticesPath, answer.body, err)
			}
			if notices[0].Message != "Bread, 😀 and milk" || notices[1].Message != "The café closes at six" {
				t.Errorf("GET %s = %q, want the newest notice first and the oldest left out", noticesPath, notices)
			}
		})
	}
}
