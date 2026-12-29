// SPDX-License-Identifier: Apache-2.0

package pluginbuild

import (
	"fmt"
	"os"
	"strings"
)

// memoryFile is where Linux says how much memory is free, and no other system has it.
const memoryFile = "/proc/meminfo"

// checkFreeMemory rejects a machine with less than minFree bytes of memory and swap free, as the file memoryFile says.
func checkFreeMemory(memoryFile string, minFree int64, settingName string) error {
	free, isKnown := freeMemory(memoryFile)
	if !isKnown || free >= minFree {
		return nil
	}
	return fmt.Errorf("pluginbuild: a link needs the %d MB that %s names, and this machine has %d MB of memory and swap "+
		"free, so stop a program or add swap", minFree>>20, settingName, free>>20)
}

// freeMemory returns how many bytes of memory and swap are free, and whether memoryFile names the free memory.
func freeMemory(memoryFile string) (int64, bool) {
	data, _ := os.ReadFile(memoryFile)
	var free int64
	isKnown := false
	for line := range strings.Lines(string(data)) {
		var name string
		var kilobytes int64
		_, _ = fmt.Sscanf(line, "%s %d", &name, &kilobytes)
		switch name {
		case "MemAvailable:":
			free, isKnown = free+kilobytes<<10, true
		case "SwapFree:":
			free += kilobytes << 10
		}
	}
	return free, isKnown
}
