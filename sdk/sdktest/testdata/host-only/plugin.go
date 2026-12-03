// SPDX-License-Identifier: Apache-2.0

package events

import (
	"example.com/seal"

	"github.com/gopherium/gophenberg/sdk"
)

// plugin is the events plugin, which reads its settings through the reader the site lends it.
type plugin struct {
	settings sdk.Settings
	seal     seal.HostOnly
}
