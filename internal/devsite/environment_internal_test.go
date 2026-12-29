// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// siteVariable returns the value a site started with environ reads under name, and whether environ sets it.
func siteVariable(environ []string, name string) (string, bool) {
	for _, variable := range slices.Backward(environ) {
		if value, isNamed := strings.CutPrefix(variable, name+"="); isNamed {
			return value, true
		}
	}
	return "", false
}

func TestTheSiteGetsThePluginsSettingsAndNoOtherSettingOfTheAuthor(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{".env": "GOPHENBERG_PLUGIN_NOTES__TITLE=from the file\n" +
		"GOPHENBERG_PLUGIN_NOTES__ITEMS=5\nGOPHENBERG_DATABASE_URL=postgres://db.example.com/site\nMAPS_KEY=abc\n"})
	authorEnvironment, err := environmentOf([]string{
		"HOME=/home/maria", "PORT=80", "GOPHENBERG_INSTALL_ROOT=/opt/gophenberg", "GOPHENBERG_PLUGIN_NOTES__TITLE=typed",
	}, folder)
	if err != nil {
		t.Fatalf("environmentOf() = %v, want the settings", err)
	}

	got := authorEnvironment.siteEnviron(map[string]string{"GOPHENBERG_DATABASE_URL": "sqlite:/site.db"})

	for name, want := range map[string]string{
		"HOME": "/home/maria", "MAPS_KEY": "abc", "GOPHENBERG_PLUGIN_NOTES__TITLE": "typed",
		"GOPHENBERG_PLUGIN_NOTES__ITEMS": "5", "GOPHENBERG_DATABASE_URL": "sqlite:/site.db",
	} {
		if value, _ := siteVariable(got, name); value != want {
			t.Errorf("the site reads %s as %q, want %q", name, value, want)
		}
	}
	for _, name := range []string{"PORT", "GOPHENBERG_INSTALL_ROOT"} {
		if value, isSet := siteVariable(got, name); isSet {
			t.Errorf("the site reads %s as %q, want it left out", name, value)
		}
	}
}

func TestAFolderWithNoEnvFileLeavesTheEnvironmentAsTyped(t *testing.T) {
	t.Parallel()

	got, err := environmentOf([]string{"HOME=/home/maria", "no variable"}, t.TempDir())

	if err != nil || len(got) != 1 || got["HOME"] != "/home/maria" {
		t.Errorf("environmentOf() = %v, %v, want HOME alone", got, err)
	}
}

func TestABrokenEnvFileIsNamedWithNothingOfItsText(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"GOPHENBERG_PLUGIN_NOTES__TITLE\nMAPS_KEY=abc\n", "GOPHENBERG_PLUGIN_NOTES__TITLE='My notes\nMAPS_KEY=abc\n",
	} {
		folder := t.TempDir()
		writeFiles(t, folder, map[string]string{".env": text})

		_, err := environmentOf(nil, folder)

		if want := ".env: a line is not NAME=value, or a quote is not closed"; err == nil || err.Error() != want {
			t.Errorf("environmentOf() with the file %q = %v, want %q", text, err, want)
		}
	}
}

func TestOptionsFallBackToTheDocumentedDefaults(t *testing.T) {
	t.Parallel()

	got, err := optionsOf(environment{"HOME": "/home/maria"})

	want := options{
		sitesFolder: filepath.Join("/home/maria", ".gophenberg", "dev"), address: "localhost:8081",
		watchInterval: 500 * time.Millisecond, stopGrace: 500 * time.Millisecond, startNotice: 10 * time.Second,
	}
	if err != nil || got != want {
		t.Errorf("optionsOf() = %+v, %v, want %+v", got, err, want)
	}
}

func TestOptionsReadEveryValueOfTheAuthor(t *testing.T) {
	t.Parallel()

	got, err := optionsOf(environment{
		"GOPHENBERG_DEV_DIR": "/srv/sites", "GOPHENBERG_ADDR": "[::1]:9000", "GOPHENBERG_DEV_WATCH_INTERVAL": "2s",
		"GOPHENBERG_DEV_STOP_GRACE": "3s", "GOPHENBERG_DEV_START_NOTICE": "4s",
	})

	want := options{
		sitesFolder: "/srv/sites", address: "[::1]:9000", watchInterval: 2 * time.Second, stopGrace: 3 * time.Second,
		startNotice: 4 * time.Second,
	}
	if err != nil || got != want {
		t.Errorf("optionsOf() = %+v, %v, want %+v", got, err, want)
	}
}

func TestOptionsTakeEveryLoopbackAddress(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"localhost:8082", "127.0.0.1:8082", "127.8.8.8:8082", "[::1]:8082"} {
		if _, err := optionsOf(environment{"HOME": "/home/maria", "GOPHENBERG_ADDR": address}); err != nil {
			t.Errorf("optionsOf() with the address %s = %v, want it taken", address, err)
		}
	}
}

func TestOptionsRejectAValueByItsName(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		authorEnvironment environment
		want              string
	}{
		"every network card": {environment{"GOPHENBERG_ADDR": ":8081"}, "GOPHENBERG_ADDR: \":8081\" can be reached from"},
		"a server's address": {environment{"GOPHENBERG_ADDR": "0.0.0.0:8081"}, "such as localhost:8082"},
		"a name":             {environment{"GOPHENBERG_ADDR": "example.com:8081"}, "GOPHENBERG_ADDR: "},
		"no port":            {environment{"GOPHENBERG_ADDR": "localhost"}, "GOPHENBERG_ADDR: address localhost: missing"},
		"no home":            {environment{}, "HOME is not set, so name the folder that holds the sites in GOPHENBERG_DEV"},
		"a relative folder": {environment{"GOPHENBERG_DEV_DIR": "sites"},
			"GOPHENBERG_DEV_DIR: must be an absolute path, got \"sites\""},
		"a wrong interval": {environment{"GOPHENBERG_DEV_WATCH_INTERVAL": "soon"}, "GOPHENBERG_DEV_WATCH_INTERVAL: "},
		"a wrong grace":    {environment{"GOPHENBERG_DEV_STOP_GRACE": "0"}, "GOPHENBERG_DEV_STOP_GRACE: "},
		"a wrong notice":   {environment{"GOPHENBERG_DEV_START_NOTICE": "-1s"}, "GOPHENBERG_DEV_START_NOTICE: "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := optionsOf(tc.authorEnvironment); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("optionsOf(%v) = %v, want an error holding %q", tc.authorEnvironment, err, tc.want)
			}
		})
	}
}

func TestAnEnvFileThatIsAFolderIsNamed(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, ".env"), 0o755); err != nil {
		t.Fatalf("making the folder .env: %v", err)
	}

	if _, err := environmentOf(nil, folder); err == nil || !strings.Contains(err.Error(), ".env") {
		t.Errorf("environmentOf() = %v, want an error naming .env", err)
	}
}
