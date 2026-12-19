// SPDX-License-Identifier: Apache-2.0

package events_test

import (
	"testing"

	"github.com/gopherium/gophenberg/examples/events"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

func TestTheEventsExampleKeepsThePluginRules(t *testing.T) {
	t.Parallel()

	sdktest.Check(t, ".", events.Register)
}
