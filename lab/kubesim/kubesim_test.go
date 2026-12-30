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

package kubesim

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testConfig = `apiVersion: v1
kind: Config
current-context: lab
contexts:
- name: lab
  context: {cluster: lab, namespace: shop}
- name: laptop
  context: {cluster: laptop}
clusters:
- name: lab
  cluster: {server: "https://lab.example:6443"}
- name: laptop
  cluster: {server: "https://laptop.local:6443"}
`

const testCluster = `{"seed": "apiVersion: v1\nkind: Namespace\nmetadata: {name: shop}\n---\napiVersion: v1\nkind: Node\nmetadata: {name: node-1}", "objects": null,
"forbidden": ["kube-system/secrets"], "webhook": true, "revision": 0}`

const web = `apiVersion: apps/v1
kind: Deployment
metadata: {name: web}
spec:
  replicas: 4
  selector: {matchLabels: {app: web}}
  template:
    metadata: {labels: {app: web}}
    spec:
      containers: [{name: web, image: "nginx:1.29-alpine"}]
---
apiVersion: v1
kind: Service
metadata: {name: web}
spec: {selector: {app: web}, ports: [{port: 80}]}
`

// lab is a simulated cluster in a directory of the test.
type lab struct {
	t    *testing.T
	dir  string
	now  time.Time
	hook *Webhook
}

func newLab(t *testing.T) *lab {
	t.Helper()
	l := &lab{t: t, dir: t.TempDir(), now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)}
	for name, text := range map[string]string{
		"config": testConfig, "lab.json": testCluster, "laptop.json": `{"unreachable": true, "objects": []}`, "web.yaml": web,
	} {
		if err := os.WriteFile(filepath.Join(l.dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// run runs a command and compares the exit code.
func (l *lab) run(want int, line string) string {
	l.t.Helper()
	var out bytes.Buffer
	args := strings.Fields(strings.ReplaceAll(line, "web.yaml", filepath.Join(l.dir, "web.yaml")))
	code := Run(Options{
		Args: args, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out, Dir: l.dir,
		Kubeconfig: filepath.Join(l.dir, "config"), Now: l.now, Webhook: l.hook,
	})
	if code != want {
		l.t.Errorf("kubectl %s: exit code %d, want %d\n%s", line, code, want, out.String())
	}
	return out.String()
}

func contains(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("no %q in:\n%s", w, out)
		}
	}
}

// The messages are the ones kubectl prints, because the commands under test
// and the people who use the lab both read them.
func TestMessages(t *testing.T) {
	l := newLab(t)
	for _, c := range []struct {
		line string
		code int
		want string
	}{
		{"apply -f web.yaml", 0, "deployment.apps/web created\nservice/web created\n"},
		{"apply -f web.yaml", 0, "deployment.apps/web unchanged\nservice/web unchanged\n"},
		{"scale deploy/web --replicas=2", 0, "deployment.apps/web scaled\n"},
		{"apply -f web.yaml", 0, "deployment.apps/web configured\nservice/web unchanged\n"},
		{"get deploy nope", 1, "Error from server (NotFound): deployments.apps \"nope\" not found\n"},
		{"get secrets -n kube-system", 1, "Error from server (Forbidden): secrets is forbidden: User \"you\" cannot list resource \"secrets\" in API group \"\" in the namespace \"kube-system\"\n"},
		{"get pods --context laptop", 1, "The connection to the server laptop.local:6443 was refused - did you specify the right host or port?\n"},
		{"gte pods", 1, "error: unknown command \"gte\" for \"kubectl\"\n"},
		{"get certificates", 1, "error: the server doesn't have a resource type \"certificates\"\n"},
		{"get pods -n empty", 0, "No resources found in empty namespace.\n"},
		{"label ns shop a=b", 0, "namespace/shop labeled\n"},
		{"label ns shop a=c", 1, "error: 'a' already has a value (b), and --overwrite is false\n"},
		{"config current-context", 0, "lab\n"},
		{"delete svc web --dry-run=server", 0, "service \"web\" deleted (server dry run) from shop namespace\n"},
		{"delete svc web", 0, "service \"web\" deleted from shop namespace\n"},
		{"delete svc web", 1, "Error from server (NotFound): services \"web\" not found\n"},
	} {
		if got := l.run(c.code, c.line); got != c.want {
			t.Errorf("kubectl %s:\n got %q\nwant %q", c.line, got, c.want)
		}
	}
}

// A rolling update to an image that does not exist keeps the old pods that
// it may keep, and a repair ends it.
func TestStuckRollout(t *testing.T) {
	l := newLab(t)
	l.run(0, "apply -f web.yaml")
	contains(t, l.run(0, "get deploy web"), "4/4     4            4")
	l.run(0, "set image deploy/web web=nginx:1.29-alpin")
	contains(t, l.run(0, "get deploy web"), "3/4     2            3")
	contains(t, l.run(0, "get pods"), "ImagePullBackOff")
	l.run(1, "rollout status deploy/web")
	l.run(0, "set image deploy/web web=nginx:1.29-alpine")
	contains(t, l.run(0, "get deploy web"), "4/4     4            4")
	contains(t, l.run(0, "rollout status deploy/web"), "successfully rolled out")
	contains(t, l.run(0, "get deploy web -o json --show-managed-fields"), `"manager": "kubectl-set"`)
	if out := l.run(0, "get deploy web -o json"); strings.Contains(out, "managedFields") {
		t.Error("managedFields are shown without --show-managed-fields")
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	l := newLab(t)
	l.run(0, "apply -f web.yaml --dry-run=server")
	l.run(0, "apply -f web.yaml --dry-run=client")
	contains(t, l.run(0, "get deploy"), "No resources found")
}

func TestInvalidObjects(t *testing.T) {
	l := newLab(t)
	for old, change := range map[string][2]string{
		"labels: {app: web}":    {"labels: {app: x}", "`selector` does not match template `labels`"},
		"kind: Service":         {"kind: Servce", `no matches for kind "Servce"`},
		"metadata: {name: web}": {"metadata: {name: web, namespace: nope}", `namespaces "nope" not found`},
	} {
		if err := os.WriteFile(filepath.Join(l.dir, "web.yaml"), []byte(strings.ReplaceAll(web, old, change[0])), 0o600); err != nil {
			t.Fatal(err)
		}
		contains(t, l.run(1, "apply -f web.yaml"), change[1])
	}
}

// The webhook is asked about its resources in labelled namespaces, and its
// warnings reach the client.
func TestWebhook(t *testing.T) {
	l := newLab(t)
	var asked []string
	l.hook = &Webhook{Label: "mode", Value: "on", Resources: []string{"deployments"}, Review: func(review []byte) []byte {
		asked = append(asked, string(review))
		return []byte(`{"response": {"allowed": true, "warnings": ["hello"]}}`)
	}}
	l.run(0, "apply -f web.yaml")
	if len(asked) != 0 {
		t.Fatal("asked about a namespace that has not opted in")
	}
	l.run(0, "label ns shop mode=on")
	contains(t, l.run(0, "scale deploy web --replicas=1"), "Warning: hello\n")
	l.run(0, "delete svc web")
	if len(asked) != 1 {
		t.Fatalf("asked %d times, want 1", len(asked))
	}
	contains(t, asked[0], `"subResource":"scale"`, `"operation":"UPDATE"`)
}
