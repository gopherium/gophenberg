// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"context"
	"fmt"
	"runtime/pprof"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gopherium/gophenberg/sdk"
)

const (
	// ruleNoStandingGoroutines is the rule that no goroutine started from Start still runs after Start.
	ruleNoStandingGoroutines = "no-standing-goroutines"
	// fixNoStandingGoroutines is the fix of goroutines Start left running.
	fixNoStandingGoroutines = "Let each goroutine Start launches end soon after Start returns, " +
		"and do the plugin's work inside its requests and its hook methods."
)

const (
	// goroutineChecksPerWait is how many times the kit looks for the plugin's goroutines over the goroutine wait.
	goroutineChecksPerWait = 100
	// goroutineGroupsDebugLevel is the debug level at which runtime/pprof writes goroutines in groups with their labels.
	goroutineGroupsDebugLevel = 1
	// startLabelKey is the key of the pprof label the kit gives Start and each goroutine started from it.
	startLabelKey = "gophenberg-sdktest-start"
)

// startLabelCount counts the start labels the kit gave out.
var startLabelCount atomic.Uint64

// newStartLabelValue returns a value of the start label that no other Start got.
func newStartLabelValue() string {
	return strconv.FormatUint(startLabelCount.Add(1), 10)
}

// startWithLabel calls Start of plugin with ctx under the start label labelValue, which its goroutines inherit.
func startWithLabel(ctx context.Context, plugin sdk.Plugin, labelValue string) error {
	var err error
	pprof.Do(ctx, pprof.Labels(startLabelKey, labelValue), func(labeledCtx context.Context) {
		err = plugin.Start(labeledCtx)
	})
	return err
}

// standingGoroutineFindings returns the finding of the goroutines Start left running once the goroutine wait passed.
func (r *pluginRun) standingGoroutineFindings(labelValue string) []Finding {
	wait := r.kitSettings.goroutineWait
	count := standingGoroutineCount(labelValue, wait)
	if count == 0 {
		return nil
	}
	return []Finding{{
		Rule:    ruleNoStandingGoroutines,
		Problem: fmt.Sprintf("%s left %s running %s after Start returned", r.manifest.ID, goroutinesText(count), wait),
		Fix:     fixNoStandingGoroutines,
	}}
}

// goroutinesText returns count with the word goroutine, as in 1 goroutine or 2 goroutines.
func goroutinesText(count int) string {
	if count == 1 {
		return "1 goroutine"
	}
	return fmt.Sprintf("%d goroutines", count)
}

// standingGoroutineCount returns how many goroutines carrying the start label labelValue still run after wait.
func standingGoroutineCount(labelValue string, wait time.Duration) int {
	deadline := time.Now().Add(wait)
	ticker := time.NewTicker(max(wait/goroutineChecksPerWait, time.Nanosecond))
	defer ticker.Stop()
	for {
		isPastDeadline := !time.Now().Before(deadline)
		count := labeledGoroutineCount(goroutineProfile(), labelValue)
		if count == 0 || isPastDeadline {
			return count
		}
		<-ticker.C
	}
}

// goroutineProfile returns every goroutine running now as runtime/pprof writes them in groups with their labels.
func goroutineProfile() string {
	var profile strings.Builder
	_ = pprof.Lookup("goroutine").WriteTo(&profile, goroutineGroupsDebugLevel)
	return profile.String()
}

// labeledGoroutineCount returns how many goroutines of profile carry the start label labelValue.
func labeledGoroutineCount(profile, labelValue string) int {
	labelText := fmt.Sprintf("%q:%q", startLabelKey, labelValue)
	count, groupCount := 0, 0
	for line := range strings.Lines(profile) {
		if labels, isLabelsLine := strings.CutPrefix(line, "# labels: "); isLabelsLine {
			if strings.Contains(labels, labelText) {
				count += groupCount
			}
		} else if countText, _, isGroupStart := strings.Cut(line, " @ "); isGroupStart {
			groupCount, _ = strconv.Atoi(countText)
		}
	}
	return count
}
