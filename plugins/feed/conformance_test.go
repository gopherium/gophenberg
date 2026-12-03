// SPDX-License-Identifier: Apache-2.0

package feed_test

import (
	"testing"

	"github.com/gopherium/gophenberg/plugins/feed"
	"github.com/gopherium/gophenberg/sdk/sdktest"
)

func TestTheFeedKeepsThePluginRules(t *testing.T) {
	t.Parallel()

	sdktest.Check(t, ".", feed.Register)
}
