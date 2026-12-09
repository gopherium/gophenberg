// SPDX-License-Identifier: Apache-2.0

package app

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gopherium/framework/gonsole/testkit"

	"github.com/gopherium/gophenberg/internal/server"
)

func TestRunConfigTrimsEverySetting(t *testing.T) {
	t.Parallel()

	tests := []struct {
		key         string
		paddedValue string
		valueOf     func(runConfig) string
		want        string
	}{
		{"GOPHENBERG_DATABASE_URL", " " + unreachableDatabaseURL + " ",
			func(c runConfig) string { return c.databaseURL }, unreachableDatabaseURL},
		{"GOPHENBERG_ADDR", " 127.0.0.1:9000 ",
			func(c runConfig) string { return c.listening.Address }, "127.0.0.1:9000"},
		{"GOPHENBERG_SITE_TITLE", " Field Notes ", func(c runConfig) string { return c.siteTitle }, "Field Notes"},
		{"GOPHENBERG_TRUSTED_PROXIES", " 192.0.2.0/24 ",
			func(c runConfig) string { return strings.Join(c.trustedProxies, ",") }, "192.0.2.0/24"},
		{"GOPHENBERG_PUBLIC_URL", " https://www.example.com ",
			func(c runConfig) string { return c.publicURL.String() }, "https://www.example.com"},
		{"GOPHENBERG_THEMES_DIR", " /srv/themes ", func(c runConfig) string { return c.themesDir }, "/srv/themes"},
		{"GOPHENBERG_THEME", " aurora ", func(c runConfig) string { return c.theme }, "aurora"},
		{"GOPHENBERG_NODE_BIN", " /usr/bin/node ", func(c runConfig) string { return c.nodeBin }, "/usr/bin/node"},
		{"GOPHENBERG_MEDIA_DIR", " /srv/media ", func(c runConfig) string { return c.mediaDir }, "/srv/media"},
		{"GOPHENBERG_THEME_READY_TIMEOUT", " 45s ",
			func(c runConfig) string { return c.themeReadyTimeout.String() }, "45s"},
		{"GOPHENBERG_THEME_START_ATTEMPTS", " 7 ",
			func(c runConfig) string { return strconv.Itoa(c.themeStartAttempts) }, "7"},
		{"GOPHENBERG_MEDIA_UPLOAD_CAP_MB", " 64 ",
			func(c runConfig) string { return strconv.FormatInt(c.mediaUploadCap, 10) }, strconv.Itoa(64 << 20)},
		{"GOPHENBERG_MEDIA_CONCURRENT_IMAGES", " 3 ",
			func(c runConfig) string { return strconv.Itoa(c.mediaConcurrentImages) }, "3"},
		{"GOPHENBERG_MEDIA_MAX_MEGAPIXELS", " 24 ",
			func(c runConfig) string { return strconv.Itoa(c.mediaMaxPixels) }, "24000000"},
		{"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB", " 512 ",
			func(c runConfig) string { return strconv.FormatInt(c.definitionsImportCap, 10) }, strconv.Itoa(512 << 10)},
		{"GOPHENBERG_FIELD_DEPTH", " 4 ", func(c runConfig) string { return strconv.Itoa(c.fieldDepth) }, "4"},
		{"GOPHENBERG_CACHE_ASSET_MAX_AGE", " 1h ",
			func(c runConfig) string { return c.cacheAssetMaxAge.String() }, "1h0m0s"},
		{"GOPHENBERG_CACHE_ADMIN_ASSET_MAX_AGE", " 720h ",
			func(c runConfig) string { return c.cacheAdminAssetMaxAge.String() }, "720h0m0s"},
		{"GOPHENBERG_SHUTDOWN_GRACE", " 20s ", func(c runConfig) string { return c.timeouts.Grace.String() }, "20s"},
		{"GOPHENBERG_PLUGIN_HOOK_BUDGET", " 5ms ",
			func(c runConfig) string { return c.pluginHookBudget.String() }, "5ms"},
		{"GOPHENBERG_PLUGIN_HOOK_TIMED_FIRINGS", " 40 ",
			func(c runConfig) string { return strconv.Itoa(c.pluginHookTimedFirings) }, "40"},
		{"GOPHENBERG_PLUGIN_HOOK_SAVE_BUDGET", " 80ms ",
			func(c runConfig) string { return c.pluginHookSaveBudget.String() }, "80ms"},
	}
	for _, testCase := range tests {
		t.Run(testCase.key, func(t *testing.T) {
			t.Parallel()

			settings, err := loadRunConfig(testkit.Getenv(map[string]string{
				"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
				testCase.key:              testCase.paddedValue,
			}))

			if err != nil {
				t.Fatalf("loadRunConfig() error = %v, want %q read trimmed", err, testCase.paddedValue)
			}
			if value := testCase.valueOf(settings); value != testCase.want {
				t.Errorf("%s = %q, want %q", testCase.key, value, testCase.want)
			}
		})
	}
}

func TestLoadRunConfigTakesTheLargestUploadCapItCanCarry(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":        unreachableDatabaseURL,
		"GOPHENBERG_MEDIA_UPLOAD_CAP_MB": strconv.FormatInt(int64(math.MaxInt64>>20), 10),
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want the largest carriable cap taken", err)
	}
	if want := int64(math.MaxInt64>>20) << 20; settings.mediaUploadCap != want {
		t.Errorf("the upload cap = %d, want %d", settings.mediaUploadCap, want)
	}
	if settings.mediaUploadCap <= 0 {
		t.Errorf("the upload cap = %d, want it above zero so the library keeps it", settings.mediaUploadCap)
	}
}

func TestLoadRunConfigTakesTheMostStartAttemptsAllowed(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":         unreachableDatabaseURL,
		"GOPHENBERG_THEME_START_ATTEMPTS": "1000",
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want the most attempts allowed taken", err)
	}
	if settings.themeStartAttempts != 1000 {
		t.Errorf("the start attempts = %d, want 1000", settings.themeStartAttempts)
	}
}

func TestLoadRunConfigTakesTheMostConcurrentImagesAllowed(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":            unreachableDatabaseURL,
		"GOPHENBERG_MEDIA_CONCURRENT_IMAGES": "64",
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want the largest image limit allowed taken", err)
	}
	if settings.mediaConcurrentImages != 64 {
		t.Errorf("the image limit = %d, want 64", settings.mediaConcurrentImages)
	}
}

func TestLoadRunConfigTakesTheLargestPixelBudgetItCanCount(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":         unreachableDatabaseURL,
		"GOPHENBERG_MEDIA_MAX_MEGAPIXELS": strconv.Itoa(math.MaxInt / 1_000_000),
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want the largest pixel budget it can count taken", err)
	}
	if want := math.MaxInt / 1_000_000 * 1_000_000; settings.mediaMaxPixels != want {
		t.Errorf("the pixel budget = %d, want %d", settings.mediaMaxPixels, want)
	}
}

func TestLoadRunConfigTakesTheDeepestFieldNestingAllowed(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
		"GOPHENBERG_FIELD_DEPTH":  "1000",
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want the deepest nesting allowed taken", err)
	}
	if settings.fieldDepth != 1000 {
		t.Errorf("the field depth = %d, want 1000", settings.fieldDepth)
	}
}

func TestLoadRunConfigDefaultsTheTimingsToTodaysValues(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	for name, timing := range map[string]struct {
		value time.Duration
		want  time.Duration
	}{
		"the ready timeout": {settings.themeReadyTimeout, 30 * time.Second},
		"the backoff":       {settings.themeBackoff, 500 * time.Millisecond},
		"the max backoff":   {settings.themeMaxBackoff, 30 * time.Second},
		"the stop grace":    {settings.themeStopGrace, 3 * time.Second},
		"the proxy timeout": {settings.themeProxyTimeout, 10 * time.Second},

		"the read header timeout":   {settings.timeouts.ReadHeader, 10 * time.Second},
		"the read timeout":          {settings.timeouts.Read, 30 * time.Second},
		"the idle timeout":          {settings.timeouts.Idle, 120 * time.Second},
		"the shutdown grace":        {settings.timeouts.Grace, 10 * time.Second},
		"the shutdown cancel grace": {settings.timeouts.CancelGrace, 5 * time.Second},
		"the plugins' stop grace":   {settings.timeouts.StopGrace, 5 * time.Second},
		"the upload timeout":        {settings.uploadTimeout, server.DefaultUploadTimeout},

		"the backup download write timeout": {settings.backupDownloadWriteTimeout, server.DefaultBackupDownloadWriteTimeout},
	} {
		if timing.value != timing.want {
			t.Errorf("%s = %v, want %v", name, timing.value, timing.want)
		}
	}
	if settings.themeStartAttempts != 5 {
		t.Errorf("the start attempts = %d, want 5", settings.themeStartAttempts)
	}
	if settings.mediaUploadCap != 128<<20 {
		t.Errorf("the upload cap = %d, want %d", settings.mediaUploadCap, 128<<20)
	}
	if settings.mediaConcurrentImages != 2 {
		t.Errorf("the image limit = %d, want 2", settings.mediaConcurrentImages)
	}
	if settings.mediaMaxPixels != 80_000_000 {
		t.Errorf("the pixel budget = %d, want 80000000", settings.mediaMaxPixels)
	}
	if settings.definitionsImportCap != server.DefaultDefinitionsImportCap {
		t.Errorf("the definitions cap = %d, want %d",
			settings.definitionsImportCap, server.DefaultDefinitionsImportCap)
	}
	if settings.fieldDepth != 32 {
		t.Errorf("the field depth = %d, want 32", settings.fieldDepth)
	}
}

func TestLoadRunConfigTakesTheLargestDefinitionsCapTheBodyReaderAllows(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":              unreachableDatabaseURL,
		"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB": strconv.FormatInt(server.MaxDefinitionsImportCap>>10, 10),
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want the largest allowed cap taken", err)
	}
	if settings.definitionsImportCap != server.MaxDefinitionsImportCap {
		t.Errorf("the definitions cap = %d, want %d", settings.definitionsImportCap, server.MaxDefinitionsImportCap)
	}
}

func TestLoadRunConfigReadsTheTimingsFromTheEnvironment(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":         unreachableDatabaseURL,
		"GOPHENBERG_THEME_READY_TIMEOUT":  "45s",
		"GOPHENBERG_THEME_BACKOFF":        "250ms",
		"GOPHENBERG_THEME_MAX_BACKOFF":    "1m",
		"GOPHENBERG_THEME_STOP_GRACE":     "5s",
		"GOPHENBERG_THEME_PROXY_TIMEOUT":  "20s",
		"GOPHENBERG_THEME_START_ATTEMPTS": "9",
		"GOPHENBERG_MEDIA_UPLOAD_CAP_MB":  "64",

		"GOPHENBERG_MEDIA_CONCURRENT_IMAGES":   "4",
		"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB": "512",
		"GOPHENBERG_FIELD_DEPTH":               "48",

		"GOPHENBERG_HTTP_READ_HEADER_TIMEOUT": "4s",
		"GOPHENBERG_HTTP_READ_TIMEOUT":        "40s",
		"GOPHENBERG_HTTP_IDLE_TIMEOUT":        "90s",
		"GOPHENBERG_SHUTDOWN_GRACE":           "4m",
		"GOPHENBERG_SHUTDOWN_CANCEL_GRACE":    "15s",
		"GOPHENBERG_SHUTDOWN_STOP_GRACE":      "20s",
		"GOPHENBERG_UPLOAD_TIMEOUT":           "7m",

		"GOPHENBERG_BACKUP_DOWNLOAD_WRITE_TIMEOUT": "90s",
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	for name, timing := range map[string]struct {
		value time.Duration
		want  time.Duration
	}{
		"the ready timeout": {settings.themeReadyTimeout, 45 * time.Second},
		"the backoff":       {settings.themeBackoff, 250 * time.Millisecond},
		"the max backoff":   {settings.themeMaxBackoff, time.Minute},
		"the stop grace":    {settings.themeStopGrace, 5 * time.Second},
		"the proxy timeout": {settings.themeProxyTimeout, 20 * time.Second},

		"the read header timeout":   {settings.timeouts.ReadHeader, 4 * time.Second},
		"the read timeout":          {settings.timeouts.Read, 40 * time.Second},
		"the idle timeout":          {settings.timeouts.Idle, 90 * time.Second},
		"the shutdown grace":        {settings.timeouts.Grace, 4 * time.Minute},
		"the shutdown cancel grace": {settings.timeouts.CancelGrace, 15 * time.Second},
		"the plugins' stop grace":   {settings.timeouts.StopGrace, 20 * time.Second},
		"the upload timeout":        {settings.uploadTimeout, 7 * time.Minute},

		"the backup download write timeout": {settings.backupDownloadWriteTimeout, 90 * time.Second},
	} {
		if timing.value != timing.want {
			t.Errorf("%s = %v, want %v", name, timing.value, timing.want)
		}
	}
	if settings.themeStartAttempts != 9 {
		t.Errorf("the start attempts = %d, want 9", settings.themeStartAttempts)
	}
	if settings.mediaUploadCap != 64<<20 {
		t.Errorf("the upload cap = %d, want %d", settings.mediaUploadCap, 64<<20)
	}
	if settings.mediaConcurrentImages != 4 {
		t.Errorf("the image limit = %d, want 4", settings.mediaConcurrentImages)
	}
	if settings.definitionsImportCap != 512<<10 {
		t.Errorf("the definitions cap = %d, want %d", settings.definitionsImportCap, 512<<10)
	}
	if settings.fieldDepth != 48 {
		t.Errorf("the field depth = %d, want 48", settings.fieldDepth)
	}
}

// wantSettingRefused fails unless loadRunConfig refuses the value and names its key.
func wantSettingRefused(t *testing.T, key, value string) {
	t.Helper()
	_, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
		key:                       value,
	}))
	if err == nil {
		t.Fatalf("loadRunConfig() error = nil, want %s refused", key)
	}
	if !strings.Contains(err.Error(), key) {
		t.Errorf("error = %v, want it to name %s", err, key)
	}
}

func TestLoadRunConfigRefusesATimingItCannotStand(t *testing.T) {
	t.Parallel()

	for name, setting := range map[string]struct {
		key   string
		value string
	}{
		"a ready timeout that is not a duration": {"GOPHENBERG_THEME_READY_TIMEOUT", "soon"},
		"a ready timeout standing at zero":       {"GOPHENBERG_THEME_READY_TIMEOUT", "0s"},
		"a ready timeout below zero":             {"GOPHENBERG_THEME_READY_TIMEOUT", "-1s"},
		"a backoff that is not a duration":       {"GOPHENBERG_THEME_BACKOFF", "quick"},
		"a backoff below zero":                   {"GOPHENBERG_THEME_BACKOFF", "-1ms"},
		"a max backoff below zero":               {"GOPHENBERG_THEME_MAX_BACKOFF", "-1s"},
		"a stop grace standing at zero":          {"GOPHENBERG_THEME_STOP_GRACE", "0s"},
		"a proxy timeout below zero":             {"GOPHENBERG_THEME_PROXY_TIMEOUT", "-5s"},
		"start attempts that are not a number":   {"GOPHENBERG_THEME_START_ATTEMPTS", "many"},
		"start attempts standing at zero":        {"GOPHENBERG_THEME_START_ATTEMPTS", "0"},
		"start attempts below zero":              {"GOPHENBERG_THEME_START_ATTEMPTS", "-2"},
		"an upload cap that is not a number":     {"GOPHENBERG_MEDIA_UPLOAD_CAP_MB", "big"},
		"an upload cap standing at zero":         {"GOPHENBERG_MEDIA_UPLOAD_CAP_MB", "0"},
		"an upload cap below zero":               {"GOPHENBERG_MEDIA_UPLOAD_CAP_MB", "-8"},
		"an image limit that is not a number":    {"GOPHENBERG_MEDIA_CONCURRENT_IMAGES", "several"},
		"an image limit standing at zero":        {"GOPHENBERG_MEDIA_CONCURRENT_IMAGES", "0"},
		"an image limit below zero":              {"GOPHENBERG_MEDIA_CONCURRENT_IMAGES", "-1"},
		"a definitions cap that is not a number": {"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB", "roomy"},
		"a definitions cap standing at zero":     {"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB", "0"},
		"a definitions cap below zero":           {"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB", "-4"},
		"a definitions cap past what the body reader allows": {
			"GOPHENBERG_DEFINITIONS_IMPORT_CAP_KB", strconv.FormatInt(server.MaxDefinitionsImportCap>>10+1, 10),
		},
		"an upload cap of more bytes than there are": {
			"GOPHENBERG_MEDIA_UPLOAD_CAP_MB", strconv.FormatInt(int64(math.MaxInt64>>20)+1, 10),
		},
		"an upload cap so large it wraps to nothing": {
			"GOPHENBERG_MEDIA_UPLOAD_CAP_MB", "17592186044416",
		},
		"start attempts of more than anyone waits for": {
			"GOPHENBERG_THEME_START_ATTEMPTS", strconv.Itoa(math.MaxInt32),
		},
		"start attempts one past the most allowed": {
			"GOPHENBERG_THEME_START_ATTEMPTS", "1001",
		},
		"an image limit one past the most allowed": {
			"GOPHENBERG_MEDIA_CONCURRENT_IMAGES", "65",
		},
		"a field depth that is not a number":    {"GOPHENBERG_FIELD_DEPTH", "deep"},
		"a field depth standing at zero":        {"GOPHENBERG_FIELD_DEPTH", "0"},
		"a field depth below zero":              {"GOPHENBERG_FIELD_DEPTH", "-3"},
		"a field depth one past the most taken": {"GOPHENBERG_FIELD_DEPTH", "1001"},

		"a read header timeout that is not a duration": {"GOPHENBERG_HTTP_READ_HEADER_TIMEOUT", "later"},
		"a read timeout below zero":                    {"GOPHENBERG_HTTP_READ_TIMEOUT", "-30s"},
		"an idle timeout standing at zero":             {"GOPHENBERG_HTTP_IDLE_TIMEOUT", "0s"},
		"a shutdown grace that is not a duration":      {"GOPHENBERG_SHUTDOWN_GRACE", "soon"},
		"a shutdown grace standing at zero":            {"GOPHENBERG_SHUTDOWN_GRACE", "0s"},
		"a shutdown cancel grace below zero":           {"GOPHENBERG_SHUTDOWN_CANCEL_GRACE", "-1s"},
		"a plugins' stop grace standing at zero":       {"GOPHENBERG_SHUTDOWN_STOP_GRACE", "0s"},
		"an upload timeout that is not a duration":     {"GOPHENBERG_UPLOAD_TIMEOUT", "slow"},
		"an upload timeout standing at zero":           {"GOPHENBERG_UPLOAD_TIMEOUT", "0s"},
		"an upload timeout below zero":                 {"GOPHENBERG_UPLOAD_TIMEOUT", "-5m"},

		"a backup download write timeout that is not a duration": {"GOPHENBERG_BACKUP_DOWNLOAD_WRITE_TIMEOUT", "long"},
		"a backup download write timeout standing at zero":       {"GOPHENBERG_BACKUP_DOWNLOAD_WRITE_TIMEOUT", "0s"},
		"a backup download write timeout below zero":             {"GOPHENBERG_BACKUP_DOWNLOAD_WRITE_TIMEOUT", "-1m"},

		"a hook budget that is not a duration":    {"GOPHENBERG_PLUGIN_HOOK_BUDGET", "brief"},
		"a hook budget standing at zero":          {"GOPHENBERG_PLUGIN_HOOK_BUDGET", "0s"},
		"a hook budget below zero":                {"GOPHENBERG_PLUGIN_HOOK_BUDGET", "-1ms"},
		"timed firings that are not a number":     {"GOPHENBERG_PLUGIN_HOOK_TIMED_FIRINGS", "plenty"},
		"timed firings standing at zero":          {"GOPHENBERG_PLUGIN_HOOK_TIMED_FIRINGS", "0"},
		"timed firings below zero":                {"GOPHENBERG_PLUGIN_HOOK_TIMED_FIRINGS", "-3"},
		"timed firings one past the most allowed": {"GOPHENBERG_PLUGIN_HOOK_TIMED_FIRINGS", "1001"},
		"a save budget that is not a duration":    {"GOPHENBERG_PLUGIN_HOOK_SAVE_BUDGET", "brief"},
		"a save budget standing at zero":          {"GOPHENBERG_PLUGIN_HOOK_SAVE_BUDGET", "0s"},
		"a save budget below zero":                {"GOPHENBERG_PLUGIN_HOOK_SAVE_BUDGET", "-1ms"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			wantSettingRefused(t, setting.key, setting.value)
		})
	}
}

func TestLoadRunConfigGivesPluginHooksTheirDefaults(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL}))

	want := runConfig{
		pluginHookBudget: 2 * time.Millisecond, pluginHookSaveBudget: 50 * time.Millisecond, pluginHookTimedFirings: 20,
	}.hookSettings()
	if err != nil || settings.hookSettings() != want {
		t.Errorf("loadRunConfig() = %+v (%v), want the hook settings %+v", settings.hookSettings(), err, want)
	}
}

func TestLoadRunConfigTakesTheMostTimedFiringsAllowed(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":              unreachableDatabaseURL,
		"GOPHENBERG_PLUGIN_HOOK_TIMED_FIRINGS": "1000",
	}))

	if err != nil || settings.pluginHookTimedFirings != 1000 {
		t.Errorf("loadRunConfig() timed firings = %d (%v), want 1000", settings.pluginHookTimedFirings, err)
	}
}

func TestLoadRunConfigRefusesAPixelBudgetItCannotCount(t *testing.T) {
	t.Parallel()

	for name, megapixels := range map[string]string{
		"a budget that is not a number":                  "lots",
		"a budget standing at zero":                      "0",
		"a budget below zero":                            "-1",
		"a budget of more pixels than the server counts": strconv.Itoa(math.MaxInt/1_000_000 + 1),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			wantSettingRefused(t, "GOPHENBERG_MEDIA_MAX_MEGAPIXELS", megapixels)
		})
	}
}

func TestLoadRunConfigRefusesAMaxBackoffUnderTheBackoff(t *testing.T) {
	t.Parallel()

	_, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":      unreachableDatabaseURL,
		"GOPHENBERG_THEME_BACKOFF":     "10s",
		"GOPHENBERG_THEME_MAX_BACKOFF": "1s",
	}))

	if err == nil {
		t.Fatalf("loadRunConfig() error = nil, want the max backoff refused")
	}
	if !strings.Contains(err.Error(), "GOPHENBERG_THEME_MAX_BACKOFF") {
		t.Errorf("error = %v, want it to name GOPHENBERG_THEME_MAX_BACKOFF", err)
	}
}

func TestLoadRunConfigDefaultsTheCacheWindows(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL": unreachableDatabaseURL,
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	for name, held := range map[string]struct {
		stood time.Duration
		want  time.Duration
	}{
		"the asset window":       {settings.cacheAssetMaxAge, time.Hour},
		"the media window":       {settings.cacheMediaMaxAge, time.Hour},
		"the shared window":      {settings.cacheContentSharedMaxAge, time.Minute},
		"the stale window":       {settings.cacheContentStaleWhileRevalidate, 5 * time.Minute},
		"the admin asset window": {settings.cacheAdminAssetMaxAge, 8760 * time.Hour},
	} {
		if held.stood != held.want {
			t.Errorf("%s = %v, want %v", name, held.stood, held.want)
		}
	}
}

func TestLoadRunConfigReadsTheCacheWindowsFromTheEnvironment(t *testing.T) {
	t.Parallel()

	settings, err := loadRunConfig(testkit.Getenv(map[string]string{
		"GOPHENBERG_DATABASE_URL":                         unreachableDatabaseURL,
		"GOPHENBERG_CACHE_ASSET_MAX_AGE":                  "2h",
		"GOPHENBERG_CACHE_MEDIA_MAX_AGE":                  "90s",
		"GOPHENBERG_CACHE_CONTENT_SHARED_MAX_AGE":         "30s",
		"GOPHENBERG_CACHE_CONTENT_STALE_WHILE_REVALIDATE": "10m",
		"GOPHENBERG_CACHE_ADMIN_ASSET_MAX_AGE":            "720h",
	}))

	if err != nil {
		t.Fatalf("loadRunConfig() error = %v, want nil", err)
	}
	for name, held := range map[string]struct {
		stood time.Duration
		want  time.Duration
	}{
		"the asset window":       {settings.cacheAssetMaxAge, 2 * time.Hour},
		"the media window":       {settings.cacheMediaMaxAge, 90 * time.Second},
		"the shared window":      {settings.cacheContentSharedMaxAge, 30 * time.Second},
		"the stale window":       {settings.cacheContentStaleWhileRevalidate, 10 * time.Minute},
		"the admin asset window": {settings.cacheAdminAssetMaxAge, 720 * time.Hour},
	} {
		if held.stood != held.want {
			t.Errorf("%s = %v, want %v", name, held.stood, held.want)
		}
	}
}

func TestLoadRunConfigRefusesACacheWindowItCannotServe(t *testing.T) {
	t.Parallel()

	for name, asked := range map[string]struct {
		key   string
		value string
	}{
		"a window that is not a duration": {"GOPHENBERG_CACHE_ASSET_MAX_AGE", "soon"},
		"a window standing at zero":       {"GOPHENBERG_CACHE_ASSET_MAX_AGE", "0s"},
		"a window below zero":             {"GOPHENBERG_CACHE_MEDIA_MAX_AGE", "-1s"},
		"a window under a second":         {"GOPHENBERG_CACHE_MEDIA_MAX_AGE", "500ms"},
		"a window of part seconds":        {"GOPHENBERG_CACHE_CONTENT_SHARED_MAX_AGE", "1500ms"},
		"a stale window under a second":   {"GOPHENBERG_CACHE_CONTENT_STALE_WHILE_REVALIDATE", "10ms"},
		"an admin window of part seconds": {"GOPHENBERG_CACHE_ADMIN_ASSET_MAX_AGE", "2500ms"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			wantSettingRefused(t, asked.key, asked.value)
		})
	}
}

func TestCachePolicyCarriesEveryWindowTheEnvironmentNamed(t *testing.T) {
	t.Parallel()

	settings := distinctTimingsConfig()

	cachePolicy := cachePolicyFrom(settings)

	for name, window := range map[string]struct {
		value time.Duration
		want  time.Duration
	}{
		"AssetMaxAge":                 {cachePolicy.AssetMaxAge, settings.cacheAssetMaxAge},
		"MediaMaxAge":                 {cachePolicy.MediaMaxAge, settings.cacheMediaMaxAge},
		"ContentSharedMaxAge":         {cachePolicy.ContentSharedMaxAge, settings.cacheContentSharedMaxAge},
		"ContentStaleWhileRevalidate": {cachePolicy.ContentStaleWhileRevalidate, settings.cacheContentStaleWhileRevalidate},
		"AdminAssetMaxAge":            {cachePolicy.AdminAssetMaxAge, settings.cacheAdminAssetMaxAge},
	} {
		if window.value != window.want {
			t.Errorf("%s = %v, want %v", name, window.value, window.want)
		}
	}
}
