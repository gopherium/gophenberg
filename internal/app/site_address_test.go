// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"regexp"
	"testing"
	"time"
)

// kernelPickedAddress is the address a test site serves on, its port picked by the kernel when the site binds it.
const kernelPickedAddress = "127.0.0.1:0"

// listeningAddressPattern matches the line a site logs once it listens and captures the address it bound.
var listeningAddressPattern = regexp.MustCompile(`msg=listening addr=(\S+)`)

// listeningBaseIn returns the base address of the site whose log is siteLog, and whether the log says it listens yet.
func listeningBaseIn(siteLog string) (string, bool) {
	match := listeningAddressPattern.FindStringSubmatch(siteLog)
	if match == nil {
		return "", false
	}
	return "http://" + match[1], true
}

// listeningBaseOf returns the base address the site logs in siteLog once it listens, failing t if it never does.
func listeningBaseOf(t *testing.T, siteLog fmt.Stringer) string {
	t.Helper()
	deadline := time.Now().Add(siteStartLimit)
	for time.Now().Before(deadline) {
		if base, isListening := listeningBaseIn(siteLog.String()); isListening {
			return base
		}
		time.Sleep(askPause)
	}
	t.Fatalf("the site never logged that it listens within %v, its log %q", siteStartLimit, siteLog.String())
	return ""
}
