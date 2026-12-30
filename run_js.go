//go:build js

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
	"cmp"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/tym83/misogynetes/lab/kubesim"
)

// In the browser lab there is no kubectl to start and no cluster to reach,
// so a simulated one answers. Everything around it is the code that runs in
// a terminal.

func resolveKubectl() (string, error) { return "kubectl", nil }

func execute(cmd *exec.Cmd) (int, error) { return finish(cmd), nil }

func finish(cmd *exec.Cmd) int {
	home, _ := os.UserHomeDir()
	return kubesim.Run(kubesim.Options{
		Args: cmd.Args[1:], Stdin: cmd.Stdin, Stdout: cmd.Stdout, Stderr: cmd.Stderr, Now: clock(),
		Dir:        cmp.Or(os.Getenv("LAB_CLUSTERS"), "/clusters"),
		Kubeconfig: cmp.Or(os.Getenv("KUBECONFIG"), filepath.Join(home, ".kube", "config")),
	})
}
