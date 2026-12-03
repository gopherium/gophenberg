// SPDX-License-Identifier: Apache-2.0

package events

import (
	"example.com/seal"

	_ "github.com/gopherium/gophenberg/sdk"
)

// otherSealValue is a value of another package's seal, in a file that imports the SDK for its side effects alone.
var otherSealValue = seal.HostOnly{}
