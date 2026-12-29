// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// pausedPattern matches the line a site logs for a plugin it pauses: the plugin, the step and the reason.
var pausedPattern = regexp.MustCompile(`msg="plugin paused" plugin=(\S+) step=(\S+) error=(.+)$`)

// listeningMark is in the line a site logs once it answers.
const listeningMark = "msg=listening addr="

// startReport is how a start went for the plugin: the step it was paused at and why, both empty when it is active.
type startReport struct {
	pausedStep string
	reason     string
}

// siteProcess is a site that runs, with one report once it answers and done closed once it ended. An empty one is none.
type siteProcess struct {
	command      *exec.Cmd
	input        io.Closer
	startReports chan startReport
	done         chan struct{}
}

// isRunning reports whether p is a site at all.
func (p *siteProcess) isRunning() bool {
	return p.command != nil
}

// groupCommand returns the command that runs program with args in a process group of its own, killed once ctx ends.
func groupCommand(ctx context.Context, program string, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, program, args...)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return killGroup(command) }
	return command
}

// killGroup kills the process group of command, if command was started.
func killGroup(command *exec.Cmd) error {
	if command.Process == nil {
		return nil
	}
	return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
}

// startSite starts command, one of groupCommand, as the site of the plugin id, passing its log on to output.
func startSite(command *exec.Cmd, id string, output io.Writer) (*siteProcess, error) {
	input, _ := command.StdinPipe()
	process := &siteProcess{
		command: command, input: input, startReports: make(chan startReport, 1), done: make(chan struct{}),
	}
	log := &lineWriter{handle: process.logReader(id, output)}
	command.Stdout, command.Stderr = log, log
	if err := command.Start(); err != nil {
		return &siteProcess{}, err
	}
	go func() {
		defer close(process.done)
		_ = command.Wait()
		_ = killGroup(command)
		log.flush()
	}()
	return process, nil
}

// logReader returns what passes each line of the site's log on to output and reports the start of the plugin id.
func (p *siteProcess) logReader(id string, output io.Writer) func(string) {
	var report startReport
	isReported := false
	return func(line string) {
		_, _ = fmt.Fprintln(output, line)
		if match := pausedPattern.FindStringSubmatch(line); match != nil && match[1] == id {
			reason, _ := strconv.Unquote(match[3])
			report = startReport{pausedStep: match[2], reason: cmp.Or(reason, match[3])}
		}
		if strings.Contains(line, listeningMark) && !isReported {
			isReported = true
			p.startReports <- report
		}
	}
}

// stop ends the site and all it started within limit, reporting whether the site had to be killed.
func (p *siteProcess) stop(limit time.Duration) bool {
	_ = p.input.Close()
	select {
	case <-p.done:
	case <-time.After(limit):
		_ = killGroup(p.command)
		<-p.done
	}
	status, _ := p.command.ProcessState.Sys().(syscall.WaitStatus)
	return status.Signaled() && status.Signal() == syscall.SIGKILL
}

// lineWriter hands each whole line written to it on to handle.
type lineWriter struct {
	handle func(line string)
	rest   []byte
}

// Write hands on every line p ends and keeps the rest.
func (w *lineWriter) Write(p []byte) (int, error) {
	w.rest = append(w.rest, p...)
	for {
		line, rest, isWhole := bytes.Cut(w.rest, []byte("\n"))
		if !isWhole {
			return len(p), nil
		}
		w.handle(string(line))
		w.rest = rest
	}
}

// flush hands on the line no line end followed.
func (w *lineWriter) flush() {
	if len(w.rest) > 0 {
		w.handle(string(w.rest))
		w.rest = nil
	}
}
