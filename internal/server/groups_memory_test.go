// SPDX-License-Identifier: Apache-2.0

package server_test

import (
	"net/http"
	"runtime"
	"strings"
	"testing"
)

func TestGroupDeleteRejectsALongIDWithinItsMemoryBudget(t *testing.T) {
	handler, _, _, _ := typedPostServer(t)
	longIDPath := "/api/groups/" + strings.Repeat("9", 100_000)
	runtime.GC()
	var memoryBefore, memoryAfter runtime.MemStats
	runtime.ReadMemStats(&memoryBefore)

	recorder := doRequest(t, handler, http.MethodDelete, longIDPath, "")

	runtime.ReadMemStats(&memoryAfter)
	if code := errorCode(t, recorder); code != "group_not_found" {
		t.Errorf("code = %q, want group_not_found", code)
	}
	if allocatedBytes := memoryAfter.TotalAlloc - memoryBefore.TotalAlloc; allocatedBytes > 4<<20 {
		t.Errorf("the request allocated %d MiB, want at most 4", allocatedBytes>>20)
	}
}
