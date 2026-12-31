// SPDX-License-Identifier: Apache-2.0

package devsite

import (
	"bufio"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// sleeperSource is a Go program that says its process number and never ends.
const sleeperSource = `package main

import (
	"fmt"
	"os"
	"time"
)

func main() {
	fmt.Println(os.Getpid())
	time.Sleep(time.Hour)
}
`

func TestAGoCommandEndsWithItsContextTogetherWithWhatItStarted(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	writeFiles(t, folder, map[string]string{"main.go": sleeperSource})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	command := toolchain{environ: offlineEnviron(), tempFolder: t.TempDir()}.command(ctx, folder, "run", "main.go")
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("reading the output: %v", err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("starting the go command: %v", err)
	}
	line, _ := bufio.NewReader(output).ReadString('\n')
	child, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("reading the child's number: %v", err)
	}

	cancel()

	_ = command.Wait()
	awaitGone(t, child)
}

func TestAGoCommandBuildsForThisComputerWithTheAuthorsOwnFlags(t *testing.T) {
	t.Parallel()

	environ := append(offlineEnviron(), "GOFLAGS=-tags=author", "GOOS=windows", "GOARCH=386", "GO111MODULE=off",
		"CGO_ENABLED=1", "GOWORK=/home/maria/go.work")
	tempFolder := t.TempDir()

	output, err := toolchain{environ: environ, tempFolder: tempFolder}.command(t.Context(), t.TempDir(), "env", "GOFLAGS",
		"GOOS", "GOARCH", "GO111MODULE", "CGO_ENABLED", "GOWORK", "GOTMPDIR").Output()

	if err != nil {
		t.Fatalf("go env = %v, want the settings of the go command", err)
	}
	host, err := exec.Command("go", "env", "GOHOSTOS", "GOHOSTARCH").Output()
	if err != nil {
		t.Fatalf("go env = %v, want the system of this computer", err)
	}
	want := "-tags=author\n" + string(host) + "on\n0\noff\n" + tempFolder + "\n"
	if string(output) != want {
		t.Errorf("the go command works with %q, want %q", output, want)
	}
}
