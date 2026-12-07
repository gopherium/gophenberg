// SPDX-License-Identifier: Apache-2.0

package events

import "github.com/gopherium/gophenberg/sdk"

// testSettings is a settings reader the plugin's tests build for themselves.
type testSettings struct {
	sdk.HostOnly
}
