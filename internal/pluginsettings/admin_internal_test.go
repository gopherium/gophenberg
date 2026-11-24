// SPDX-License-Identifier: Apache-2.0

package pluginsettings

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/gopherium/framework/gonsole/testkit"
	"github.com/gopherium/framework/pluginkit/settings"
	"github.com/gopherium/framework/pluginkit/wire"
)

func TestARejectedSavedValueWithNoReasonIsLoggedWithAnEmptyReason(t *testing.T) {
	t.Parallel()

	logs := &bytes.Buffer{}
	set := New(map[string][]wire.Setting{"notes": titleSettings()}, testkit.Getenv(nil),
		slog.New(slog.NewTextHandler(logs, nil)))

	set.logRejectedValue("notes", settings.RejectedSavedValue{Key: "title", Err: errors.New("a rejection with no reason")})

	if line := logs.String(); !strings.Contains(line, "key=title") || !strings.Contains(line, `reason=""`) {
		t.Errorf("the log reads %q, want one line for the key title with an empty reason", line)
	}
}
