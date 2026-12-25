// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package app

import (
	"testing"

	"github.com/gopherium/framework/gonsole/testkit"
)

// reservedAddress returns a loopback address nothing listens on.
func reservedAddress(t *testing.T) string {
	t.Helper()
	return testkit.FreeAddr(t)
}
