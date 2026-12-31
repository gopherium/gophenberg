// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// answerLimit is how long a test waits for something a process does.
const answerLimit = 3 * time.Minute

// listeningLine is the line a site logs once it answers.
const listeningLine = `time=2026-03-04T10:00:00Z level=INFO msg=listening addr=127.0.0.1:8081`

// outputBuffer is an output two goroutines write to and a test reads.
type outputBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

// Write adds p to the output.
func (b *outputBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

// String returns the output so far.
func (b *outputBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// writeScript writes a shell script with the lines of body into a new folder and returns its path, ready to be run.
func writeScript(t *testing.T, body ...string) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "program")
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"+strings.Join(body, "\n")+"\n"), 0o755); err != nil {
		t.Fatalf("writing the program: %v", err)
	}
	return file
}

// startProgram starts program as the site of the plugin notes and stops it at the end of the test.
func startProgram(t *testing.T, program string, output *outputBuffer) *siteProcess {
	t.Helper()

	command := groupCommand(t.Context(), program, "serve")
	process, err := startSite(command, "notes", options{address: "localhost:8081"}, output)
	if err != nil {
		t.Fatalf("startSite() = %v, want a running site", err)
	}
	t.Cleanup(func() { _ = killGroup(process.command) })
	return process
}

// nextValue returns the next value of c, failing the test by valueName when none comes in time.
func nextValue[T any](t *testing.T, c <-chan T, valueName string) T {
	t.Helper()

	select {
	case value := <-c:
		return value
	case <-time.After(answerLimit):
		t.Fatalf("no %s within %v", valueName, answerLimit)
		panic("unreachable")
	}
}

func TestLineWriterHandsOnWholeLines(t *testing.T) {
	t.Parallel()

	var lines []string
	w := &lineWriter{handle: func(line string) { lines = append(lines, line) }}

	for _, part := range []string{"one\ntw", "o", "\n\nthr", "ee"} {
		if n, err := w.Write([]byte(part)); n != len(part) || err != nil {
			t.Errorf("Write(%q) = %d, %v, want it taken whole", part, n, err)
		}
	}
	if got := strings.Join(lines, "|"); got != "one|two|" {
		t.Errorf("the lines before the end are %q, want one, two and an empty one", got)
	}

	w.flush()
	w.flush()
	if got := strings.Join(lines, "|"); got != "one|two||three" {
		t.Errorf("the lines after the end are %q, want the unfinished one once", got)
	}
}

func TestASiteThatListensIsReportedOnceWithItsLogPassedOn(t *testing.T) {
	t.Parallel()

	var output outputBuffer
	process := startProgram(t, writeScript(t, "echo 'from the plugin'", "echo '"+listeningLine+"' >&2",
		"echo '"+listeningLine+"' >&2", "cat"), &output)

	if got := nextValue(t, process.startReports, "report of the start"); got != (startReport{}) {
		t.Errorf("the start is reported as %+v, want no pause", got)
	}
	process.stop(answerLimit)
	if got := output.String(); !strings.Contains(got, "from the plugin\n") || strings.Count(got, listeningLine) != 2 {
		t.Errorf("the output is %q, want every line of the site", got)
	}
	if count := len(process.startReports); count != 0 {
		t.Errorf("the start is reported %d times more, want one report", count)
	}
}

func TestAPausedPluginIsReportedWithItsStepAndReason(t *testing.T) {
	t.Parallel()

	pausedPrefix := `time=2026-03-04T10:00:00Z level=WARN msg="plugin paused" plugin=`
	var output outputBuffer
	process := startProgram(t, writeScript(t,
		`echo '`+pausedPrefix+`notes step=register error="plugin notes register: the \"key\" is missing"'`,
		`echo '`+pausedPrefix+`links step=start error="links: no network"'`,
		"echo '"+listeningLine+"'", "cat"), &output)

	got := nextValue(t, process.startReports, "report of the start")

	want := startReport{pausedStep: "register", reason: `plugin notes register: the "key" is missing`}
	if got != want {
		t.Errorf("the start is reported as %+v, want %+v", got, want)
	}
}

func TestOnlyTheLineOfTheSiteItselfSaysThatItListens(t *testing.T) {
	t.Parallel()

	for line, want := range map[string]int{
		listeningLine:                  1,
		"loading 100%" + listeningLine: 1,
		`time=2026-03-04T10:00:00Z level=INFO msg=listening addr=[::1]:8081`:                                          1,
		`time=2026-03-04T10:00:00Z level=INFO msg="the helper says level=INFO msg=listening addr=127.0.0.1:9000"`:     0,
		`time=2026-03-04T10:00:00Z level=INFO msg="the helper says level=INFO msg=listening addr=127.0.0.1:9000 now"`: 0,
		`time=2026-03-04T10:00:00Z level=INFO msg="the helper says" line="msg=listening addr=127.0.0.1:9000" pid=7`:   0,
		`time=2026-03-04T10:00:00Z level=INFO msg="the helper says level=INFO msg=listening addr=127.0.0.1:8081"`:     0,
		`time=2026-03-04T10:00:00Z level=INFO msg=listening addr=127.0.0.1:9000`:                                      0,
		`time=2026-03-04T10:00:00Z level=INFO msg=listening addr=127.0.0.1:18081`:                                     0,
		`time=2026-03-04T10:00:00Z level=INFO msg=listening addr=127.0.0.1:8081 pid=7`:                                0,
		`time=2026-03-04T10:00:00Z level=INFO msg=listening addr=`:                                                    0,
		`time=2026-03-04T10:00:00Z level=INFO msg=helper state=listening addr=127.0.0.1:8081`:                         0,
		`time=2026-03-04T10:00:00Z level=WARN msg=listening addr=127.0.0.1:8081`:                                      0,
	} {
		process := &siteProcess{startReports: make(chan startReport, 1)}

		process.logReader("notes", listeningPattern("localhost:8081"), io.Discard)(line)

		if got := len(process.startReports); got != want {
			t.Errorf("the line %q gives %d reports of a start, want %d", line, got, want)
		}
	}
}

func TestAReasonOfOneWordIsReportedAsItIs(t *testing.T) {
	t.Parallel()

	var output outputBuffer
	process := startProgram(t, writeScript(t,
		`echo 'level=WARN msg="plugin paused" plugin=notes step=start error=timeout'`, "echo '"+listeningLine+"'", "cat"),
		&output)

	if got := nextValue(t, process.startReports, "report of the start"); got.reason != "timeout" {
		t.Errorf("the start is reported as %+v, want the reason timeout", got)
	}
}

func TestStopEndsASiteThroughItsInputAlone(t *testing.T) {
	t.Parallel()

	var output outputBuffer
	process := startProgram(t, writeScript(t, "trap 'echo signalled' TERM INT", "echo '"+listeningLine+"'", "cat",
		"echo stopped in order"), &output)
	nextValue(t, process.startReports, "report of the start")

	if isKilled := process.stop(answerLimit); isKilled {
		t.Error("stop() = true, want a site that ended by itself")
	}

	if got := output.String(); !strings.Contains(got, "stopped in order") || strings.Contains(got, "signalled") {
		t.Errorf("the output is %q, want the site to end by itself with no signal", got)
	}
}

func TestStopKillsASiteThatDoesNotEndTogetherWithWhatItStarted(t *testing.T) {
	t.Parallel()

	var output outputBuffer
	process := startProgram(t, writeScript(t, "sleep 600 &", "echo child $!", "echo '"+listeningLine+"'", "wait"), &output)
	nextValue(t, process.startReports, "report of the start")
	child, err := strconv.Atoi(strings.Fields(output.String())[1])
	if err != nil {
		t.Fatalf("reading the child's number from %q: %v", output.String(), err)
	}

	if isKilled := process.stop(10 * time.Millisecond); !isKilled {
		t.Error("stop() = false, want a site that had to be killed")
	}

	awaitGone(t, child)
}

func TestASiteThatAnotherSignalEndedWasNotKilled(t *testing.T) {
	t.Parallel()

	process := startProgram(t, writeScript(t, "echo '"+listeningLine+"'", "cat", "kill -TERM $$"), &outputBuffer{})
	nextValue(t, process.startReports, "report of the start")

	if isKilled := process.stop(answerLimit); isKilled {
		t.Error("stop() of a site that SIGTERM ended = true, want false")
	}
}

// awaitGone fails the test when the process pid does not end in time.
func awaitGone(t *testing.T, pid int) {
	t.Helper()

	for deadline := time.Now().Add(answerLimit); !isGone(pid); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the process %d still runs", pid)
		}
	}
}

// isGone reports whether the process pid has ended.
func isGone(pid int) bool {
	state, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	}
	return strings.Contains(string(state), ") Z ")
}

func TestASiteThatEndsByItselfSaysHow(t *testing.T) {
	t.Parallel()

	var output outputBuffer
	process := startProgram(t, writeScript(t, "echo 'no line end' | tr -d '\\n'", "exit 3"), &output)

	nextValue(t, process.done, "end of the site")

	if got := process.command.ProcessState.ExitCode(); got != 3 {
		t.Errorf("the site ended with the exit code %d, want 3", got)
	}
	if got := output.String(); got != "no line end\n" {
		t.Errorf("the output is %q, want the unfinished line too", got)
	}
}

func TestAProgramThatCannotStartIsNoSite(t *testing.T) {
	t.Parallel()

	command := groupCommand(t.Context(), filepath.Join(t.TempDir(), "gone"), "serve")

	process, err := startSite(command, "notes", options{address: "localhost:8081"}, io.Discard)

	if err == nil || process.isRunning() {
		t.Errorf("startSite() of a program that is not there = a running site: %t, %v, want none and an error",
			process.isRunning(), err)
	}
}
