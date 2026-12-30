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

// Package kubesim is a small simulated cluster with a kubectl in front of
// it. The browser lab runs the real command on top of it, where a real
// kubectl and a real cluster cannot be. It knows the kinds, the messages and
// the exit codes the lab needs, and says so when asked for anything else.
//
// What is simulated: an API server that stores objects, the Deployment
// controller with a rolling update, the kubelet's image pulls and crash-loop
// back-off, endpoints, disruption budgets, and the call to an admission
// webhook. Nothing is scheduled, no container runs and no time has to pass:
// every object is always where it would have got by now.
package kubesim

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
)

// Options are one run of the simulated kubectl.
type Options struct {
	Args       []string
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Dir        string // the clusters, one JSON file for each context
	Kubeconfig string // path of the kubeconfig
	Now        time.Time
	Webhook    *Webhook
}

// Webhook is an admission webhook installed in the simulated clusters. It is
// asked the way its own configuration says.
type Webhook struct {
	Label, Value string   // the label that opts a namespace in
	Resources    []string // the resources it is asked about
	// Review answers an AdmissionReview with an AdmissionReview.
	Review func(review []byte) []byte
}

// kubectl is one command being run.
type kubectl struct {
	Options

	flags   flagSet
	words   []string
	config  config
	context string
	ns      string
	c       *cluster
}

// codeError is an error that kubectl prints as it is.
type codeError struct {
	text string
	code int
}

func (e *codeError) Error() string { return e.text }

func failf(format string, a ...any) error {
	return &codeError{text: fmt.Sprintf(format, a...), code: 1}
}

// oneAtATime keeps commands that run in parallel from losing each other's
// changes to a cluster.
var oneAtATime sync.Mutex

// Run runs one kubectl command and returns its exit code.
func Run(o Options) int {
	oneAtATime.Lock()
	defer oneAtATime.Unlock()
	k := &kubectl{Options: o}
	err := k.run()
	if err == nil {
		return 0
	}
	text, code := "error: "+err.Error(), 1
	if own := (*codeError)(nil); errors.As(err, &own) {
		text, code = own.text, own.code
	}
	if text != "" {
		_, _ = fmt.Fprintln(k.Stderr, text)
	}
	return code
}

// verbs are the commands of kubectl that the simulation knows.
var verbs = map[string]func(*kubectl) error{}

func init() {
	verbs = map[string]func(*kubectl) error{
		"get": (*kubectl).get, "describe": (*kubectl).describe, "logs": (*kubectl).logs, "events": (*kubectl).events,
		"apply": (*kubectl).apply, "create": (*kubectl).create, "delete": (*kubectl).del,
		"scale": (*kubectl).scale, "set": (*kubectl).set, "rollout": (*kubectl).rollout,
		"label": (*kubectl).label, "annotate": (*kubectl).annotate,
		"config": (*kubectl).configure, "auth": (*kubectl).auth, "version": (*kubectl).version,
	}
}

// realVerbs are commands that kubectl has and the simulation does not.
var realVerbs = strings.Fields(`edit patch replace exec run attach debug cp port-forward proxy top drain cordon uncordon
	taint expose autoscale wait diff explain api-resources api-versions cluster-info certificate kustomize completion plugin options`)

func (k *kubectl) run() error {
	words, flags, err := parse(k.Args)
	if err != nil {
		return err
	}
	k.flags = flags
	if len(words) == 0 {
		_, _ = fmt.Fprintln(k.Stdout, "kubectl controls the Kubernetes cluster manager.\n\nCommands of the lab's cluster: "+strings.Join(sortedKeys(verbs), ", "))
		return nil
	}
	verb, known := verbs[words[0]]
	switch {
	case !known && slices.Contains(realVerbs, words[0]):
		return failf("error: the lab's cluster has no %q; edit the file and use apply, or try another command", "kubectl "+words[0])
	case !known:
		return failf("error: unknown command %q for \"kubectl\"", words[0])
	}
	k.words = words[1:]
	if k.config, err = readConfig(k.Kubeconfig); err != nil {
		return err
	}
	if words[0] == "config" {
		return verb(k)
	}
	if err := k.connect(); err != nil {
		return err
	}
	if err := verb(k); err != nil {
		return err
	}
	return k.c.save()
}

// connect opens the cluster that the command goes to.
func (k *kubectl) connect() error {
	k.context = k.flags.get("--context", k.config.CurrentContext)
	server, ns, ok := k.config.lookup(k.context)
	if !ok {
		return failf("error: context %q does not exist", k.context)
	}
	k.ns = k.flags.get("--namespace", ns)
	refused := "The connection to the server %s was refused - did you specify the right host or port?"
	if typed := k.flags.get("--server", ""); typed != "" {
		return failf(refused, trimScheme(typed))
	}
	c, err := openCluster(k.Dir, k.context, k.Now)
	if err != nil {
		return err
	}
	if c.Unreachable {
		return failf(refused, trimScheme(server))
	}
	k.c = c
	return nil
}

func trimScheme(server string) string {
	_, host, found := strings.Cut(server, "://")
	if !found {
		return server
	}
	return host
}

// allowed is the simulated RBAC: everything except what is forbidden.
func (k *kubectl) allowed(verb string, kind kindInfo, ns, name string) error {
	if !slices.Contains(k.c.Forbidden, ns+"/"+kind.resource) {
		return nil
	}
	what := kind.qualified()
	if name != "" {
		what += fmt.Sprintf(" %q", name)
	}
	return failf("Error from server (Forbidden): %s is forbidden: User \"you\" cannot %s resource %q in API group %q in the namespace %q",
		what, verb, kind.resource, kind.group, ns)
}

func (k *kubectl) printf(format string, a ...any) { _, _ = fmt.Fprintf(k.Stdout, format, a...) }

// dryRun is what --dry-run says: "", "client" or "server".
func (k *kubectl) dryRun() string {
	v := k.flags.get("--dry-run", "")
	if v == "none" || v == "false" {
		return ""
	}
	return v
}

// done is the end of a line about a change: "created", "created (dry run)".
func (k *kubectl) done(what string) string {
	switch k.dryRun() {
	case "":
		return what
	case "server":
		return what + " (server dry run)"
	}
	return what + " (dry run)"
}
