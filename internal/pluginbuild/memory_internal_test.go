// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckFreeMemoryAddsTheMemoryAndTheSwapThatAreFree(t *testing.T) {
	t.Parallel()

	memoryFile := filepath.Join(t.TempDir(), "meminfo")
	text := "MemTotal:        1024000 kB\nMemFree:           10240 kB\nMemAvailable:      61440 kB\n" +
		"SwapTotal:        102400 kB\nSwapFree:          40960 kB\nHugePages_Total:       0\n"
	if err := os.WriteFile(memoryFile, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	enough := checkFreeMemory(memoryFile, 100<<20, "THE_SETTING")
	tooLittle := checkFreeMemory(memoryFile, 101<<20, "THE_SETTING")

	if enough != nil {
		t.Errorf("checkFreeMemory() with 100 MB of 100 MB free = %v, want nil", enough)
	}
	want := "a link needs the 101 MB that THE_SETTING names, and this machine has 100 MB of memory and swap free"
	if tooLittle == nil || !strings.Contains(tooLittle.Error(), want) {
		t.Errorf("checkFreeMemory() with 101 MB of 100 MB free = %v, want it to say %q", tooLittle, want)
	}
}

func TestCheckFreeMemoryTakesASystemThatDoesNotSay(t *testing.T) {
	t.Parallel()

	memoryFile := filepath.Join(t.TempDir(), "meminfo")
	missingErr := checkFreeMemory(memoryFile, 1<<50, "THE_SETTING")
	if err := os.WriteFile(memoryFile, []byte("SwapFree: 0 kB\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	unknownErr := checkFreeMemory(memoryFile, 1<<50, "THE_SETTING")

	if missingErr != nil || unknownErr != nil {
		t.Errorf("checkFreeMemory() = %v with no file and %v with no memory named, want nil", missingErr, unknownErr)
	}
}
