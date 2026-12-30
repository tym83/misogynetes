/*
Copyright 2026 The Misogynetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// waitDelay bounds how long she waits for kubectl's output to close after
// kubectl itself has exited (a background child may hold it open).
const waitDelay = 2 * time.Second

// depthVar counts how deep misogynectl is running inside itself, in case
// "kubectl" on the PATH is a script that calls misogynectl again.
const (
	depthVar = "MISOGYNETES_DEPTH"
	maxDepth = 2
)

// kubectlCommand prepares kubectl with the given arguments, passing its
// own depth on so a loop through the PATH is caught.
func kubectlCommand(kubectl string, args []string) *exec.Cmd {
	cmd := exec.Command(kubectl, args...)
	d, _ := strconv.Atoi(os.Getenv(depthVar))
	cmd.Env = append(os.Environ(), depthVar+"="+strconv.Itoa(d+1))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.WaitDelay = waitDelay
	return cmd
}

// wrapperError reports a problem of misogynectl itself, as it is: never
// hidden behind "Everything's fine".
func wrapperError(err error) int {
	fmt.Fprintf(os.Stderr, "misogynectl: %v\n", err)
	return 1
}
