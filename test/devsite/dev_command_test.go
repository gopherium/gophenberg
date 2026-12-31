// SPDX-License-Identifier: Apache-2.0

package devsite_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sync"
	"time"
)

// answerLimit is how long a scenario waits for something the command or its site does.
const answerLimit = 3 * time.Minute

// lookInterval is the time between two looks at what a scenario waits for.
const lookInterval = 20 * time.Millisecond

// commandOutput is what a command printed so far, and where the part since the last change to the plugin starts.
type commandOutput struct {
	mu          sync.Mutex
	text        bytes.Buffer
	changeStart int
}

// Write adds p to the output.
func (o *commandOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(p)
}

// markChange starts the part of the output that belongs to the next change.
func (o *commandOutput) markChange() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.changeStart = o.text.Len()
}

// textSinceChange returns what the command printed since the last change.
func (o *commandOutput) textSinceChange() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return string(o.text.Bytes()[o.changeStart:])
}

// devCommand is one run of gophenberg dev, its done closed once it ended.
type devCommand struct {
	cmd    *exec.Cmd
	output *commandOutput
	done   chan struct{}
}

// startDevCommand runs gophenberg dev of program with flags in folder, under this process's environment and settings.
func startDevCommand(program, folder string, settings []string, flags ...string) (*devCommand, error) {
	command := &devCommand{output: &commandOutput{}, done: make(chan struct{})}
	command.cmd = exec.Command(program, append([]string{"dev"}, flags...)...)
	command.cmd.Dir, command.cmd.Env = folder, append(os.Environ(), settings...)
	command.cmd.Stdout, command.cmd.Stderr = command.output, command.output
	if err := command.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		defer close(command.done)
		_ = command.cmd.Wait()
	}()
	return command, nil
}

// awaitOutput waits until the command printed a text that textPattern matches since the last change.
func (c *devCommand) awaitOutput(textPattern string) error {
	pattern, limit := regexp.MustCompile(textPattern), time.After(answerLimit)
	for !pattern.MatchString(c.output.textSinceChange()) {
		select {
		case <-c.done:
			if !pattern.MatchString(c.output.textSinceChange()) {
				return fmt.Errorf("the command ended before it said %q, printing\n%s", textPattern,
					c.output.textSinceChange())
			}
		case <-limit:
			return fmt.Errorf("the command does not say %q, but\n%s", textPattern, c.output.textSinceChange())
		case <-time.After(lookInterval):
		}
	}
	return nil
}

// awaitEnd waits until the command ended and returns its exit code.
func (c *devCommand) awaitEnd() (int, error) {
	select {
	case <-c.done:
		return c.cmd.ProcessState.ExitCode(), nil
	case <-time.After(answerLimit):
		return 0, errors.New("the command does not end")
	}
}

// interrupt ends the command as Ctrl+C does.
func (c *devCommand) interrupt() error {
	if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
		return err
	}
	code, err := c.awaitEnd()
	if err == nil && code != 0 {
		err = fmt.Errorf("the command ended with code %d after Ctrl+C, printing\n%s", code, c.output.textSinceChange())
	}
	return err
}

// kill ends the command with no chance to stop its site.
func (c *devCommand) kill() error {
	if err := c.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	<-c.done
	return nil
}
