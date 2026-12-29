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
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// kubeconfig writes a kubeconfig with these contexts, an address and a
// credential that must never be seen again, and returns its path.
func (s *sandbox) kubeconfig(current string, contexts ...string) string {
	s.t.Helper()
	var b strings.Builder
	fmt.Fprintf(&b, "apiVersion: v1\nkind: Config\ncurrent-context: %q\ncontexts:\n", current)
	for _, c := range contexts {
		fmt.Fprintf(&b, "- name: %q\n  context: {cluster: c, user: u}\n", c)
	}
	b.WriteString("clusters:\n- name: c\n  cluster: {server: 'http://10.9.8.7:6443'}\n")
	b.WriteString("users:\n- name: u\n  user: {token: hunter2-token}\n")
	path := filepath.Join(s.dir, "kubeconfig-"+current)
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		s.t.Fatal(err)
	}
	return path
}

func in(c *Cluster, context string, after time.Duration, args ...string) []string {
	c.Context, c.Known, c.Now = context, true, c.Now.Add(after)
	said := c.whoIsShe(args)
	c.visit(args)
	return said
}

func TestWhoIsShe(t *testing.T) {
	c := cluster(3)
	last := t0.Local().Format("15:04")
	if said := in(c, "staging-eu", 0, "get", "pods"); said != nil {
		t.Fatalf("first command: %q", said)
	}
	if said := in(c, "prod", 5*time.Minute, "config", "view"); said != nil {
		t.Errorf("config goes to no cluster: %q", said)
	}
	said := strings.Join(in(c, "prod", 0, "get", "pods"), "\n")
	if !strings.Contains(said, "staging-eu") || !strings.Contains(said, last) || !strings.Contains(said, "you are in prod now; your last command went to staging-eu") {
		t.Errorf("switched: %q", said)
	}
	if said := in(c, "prod", time.Second, "get", "pods"); said != nil {
		t.Errorf("said it twice: %q", said)
	}
	// The first change after a switch is warned about again, once. The last
	// command was here by then, and she does not claim otherwise.
	said = strings.Join(in(c, "prod", time.Minute, "delete", "pod", "x"), "\n")
	if !strings.Contains(said, "careful: this `delete` is for prod, not for staging-eu") {
		t.Errorf("before a change: %q", said)
	}
	if said := in(c, "prod", time.Second, "rollout", "restart", "deploy/x"); said != nil {
		t.Errorf("warned twice: %q", said)
	}
	// Back within whoIsSheGap: a read passes, a change never does.
	if said := in(c, "staging-eu", time.Second, "get", "pods"); said != nil {
		t.Errorf("a scene over every read: %q", said)
	}
	if said := in(c, "prod", time.Second, "rollout", "restart", "deploy/x"); len(said) != 2 || !strings.Contains(said[1], "`rollout restart` is for prod; your last command went to staging-eu") {
		t.Errorf("a change right after a switch: %q", said)
	}
	in(c, "staging-eu", 0, "get", "pods")
	in(c, "prod", 0, "get", "pods")
	if said := in(c, "prod", switchFresh, "delete", "pod", "x"); said != nil {
		t.Errorf("an hour after the switch: %q", said)
	}
	// A context the kubeconfig does not have is a typo, not another cluster.
	c.Known, c.Context = false, "prdo"
	if said := c.whoIsShe([]string{"delete", "pod", "x"}); said != nil {
		t.Errorf("a typo: %q", said)
	}
}

// A refusal is not a visit: she warns again when the command does run.
func TestRefusedChangeStillGetsItsWarning(t *testing.T) {
	c := cluster(3)
	in(c, "staging", 0, "get", "pods")
	c.Context = "prod"
	c.Observe(getPods, crashTable)
	for i := range 2 {
		p := c.Before(delWeb)
		if p.Run != (i == 1) || !contains(p.Say, "is for prod; your last command went to staging") {
			t.Errorf("try %d: %+v", i, p)
		}
	}
}

func TestNick(t *testing.T) {
	for in, want := range map[string]string{
		"staging-eu":           "staging-eu",
		"admin@workshop":       "admin@workshop",
		"admin@10.0.0.5":       "admin@…",
		"https://1.2.3.4:6443": "https://…",
		"arn:aws:eks:eu-west-1:123456789012:cluster/shop": "shop",
		"default/api-ocp-example-com:6443/kube:admin":     "default/api-ocp-example-com",
		"abcdef.0123456789abcdef":                         "somebody",
	} {
		if got := nick(in); got != want {
			t.Errorf("nick(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSwitchEndToEnd(t *testing.T) {
	s := newSandbox(t, echoKubectl)
	staging, prod := "KUBECONFIG="+s.kubeconfig("staging-eu", "staging-eu", "prod"), "KUBECONFIG="+s.kubeconfig("prod", "staging-eu", "prod")
	s.acting([]string{staging}, "get", "pods")
	out, said, code := s.acting([]string{prod}, "delete", "pod", "x")
	if out != "kubectl ran: delete pod x\n" || code != 0 {
		t.Errorf("stdout %q code %d", out, code)
	}
	if !strings.Contains(said, "careful: this `delete` is for prod; your last command went to staging-eu") {
		t.Errorf("said %q", said)
	}
	state := read(s.statePath())
	for _, secret := range []string{"10.9.8.7", "hunter2"} {
		if strings.Contains(said+state, secret) {
			t.Errorf("%s leaked: %q %s", secret, said, state)
		}
	}
	// With another server on the command line the context says nothing about
	// where the command goes, and neither does she.
	if _, said, _ := s.acting([]string{staging}, "delete", "pod", "x", "--server=http://10.9.8.7:1"); strings.Contains(said, "is for") {
		t.Errorf("--server: %q", said)
	}
	if read(s.statePath()) == "" || !strings.Contains(read(s.statePath()), `"with"`) {
		t.Error("no visit in the state")
	}
	state = read(s.statePath())
	// A pipe says nothing and remembers nothing.
	if out, said, _ := s.run([]string{staging, "MISOGYNETES="}, "delete", "pod", "x"); out != "kubectl ran: delete pod x\n" || said != "" {
		t.Errorf("pipe: %q %q", out, said)
	}
	if read(s.statePath()) != state {
		t.Error("a pipe changed the state")
	}
}

func TestLoadKubeconfigMergesLikeKubectl(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := write("a", "contexts:\n- context:\n    cluster: ca\n  name: a\nclusters:\n- name: ca\n  cluster: {server: 'https://a:1', tls-server-name: api}\n")
	b := write("b", `{"current-context":"b","contexts":[{"name":"b","context":{"cluster":"cb"}},{"name":"a","context":{"cluster":"cb"}}],"clusters":[{"name":"cb","cluster":{"server":"https://b:2"}}]}`)
	broken := write("broken", "{{{")
	t.Setenv("KUBECONFIG", strings.Join([]string{"", "/nope", broken, a, b}, string(filepath.ListSeparator)))
	k := loadKubeconfig(nil)
	if k.CurrentContext != "b" || !k.has("a") || !k.has("b") || k.has("c") {
		t.Errorf("%+v", k)
	}
	if e, ok := k.endpoint("a"); !ok || e.server != "https://a:1" || e.serverName != "api" {
		t.Errorf("endpoint a: %+v", e)
	}
	if e, ok := k.endpoint("b"); !ok || e.server != "https://b:2" {
		t.Errorf("endpoint b: %+v", e)
	}
	if _, ok := k.endpoint("c"); ok {
		t.Error("endpoint of nothing")
	}
}

// What goes on in one cluster is not said about another.
func TestEveryContextOnItsOwn(t *testing.T) {
	c := cluster(3)
	c.Context = "prod"
	c.Observe(getPods, crashTable)
	c.updateTalk("prod", []TalkItem{{Object: "/node/node-2", Why: "node NotReady"}})
	c.noteSuitors([]FieldEntry{{Object: "shop/deployment/web", Manager: "helm", Operation: "Update", At: t0, Fields: []string{"spec.replicas"}}})

	c.Context = "staging"
	c.Observe(getPods, healthyTable)
	c.Gone([]string{"shop/pod/web-1", "/node/node-2"})
	c.Listed(listing{kind: "pod", all: true})
	c.updateTalk("staging", nil)
	c.Now = c.Now.Add(calmFor)
	if said := c.updateTalk("staging", nil); len(said) != 0 {
		t.Errorf("a calm staging about prod: %q", said)
	}
	c.noteSuitors(nil)
	if len(c.State.Shared) != 1 || c.State.Talk == nil || len(c.State.Suitors) != 1 {
		t.Fatalf("staging changed what prod is about: %+v", c.State)
	}
	if got := c.waiting(); got[0] != "pod/web-1 in shop (context prod)" {
		t.Errorf("another context is not named: %q", got)
	}
	if got := c.Who(); got[0] != nobody {
		t.Errorf("prod's admins in staging: %q", got)
	}

	// Two talks take turns.
	if said := c.updateTalk("staging", []TalkItem{{Object: "/node/s-1", Why: "node NotReady"}}); len(said) != 1 {
		t.Errorf("staging's own talk: %q", said)
	}
	for _, want := range []string{"Context prod", "Context staging"} {
		c.What()
		c.What()
		if got := c.What(); !contains(got, want) {
			t.Errorf("want the talk about %s: %q", want, got)
		}
	}
	if c.State.Talk == nil || !c.State.Talk.Done || len(c.State.OtherTalks) != 1 {
		t.Errorf("after both: %+v %+v", c.State.Talk, c.State.OtherTalks)
	}
}

// The CA to verify the API server with: inline, or a path relative to the
// kubeconfig it is in.
func TestEndpointCA(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ca.crt"), []byte("from the file"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config")
	if err := os.WriteFile(cfg, []byte(`
contexts:
- {name: file, context: {cluster: file}}
- {name: data, context: {cluster: data}}
clusters:
- {name: file, cluster: {server: 'https://a', certificate-authority: ca.crt}}
- {name: data, cluster: {server: 'https://b', certificate-authority-data: aW5saW5l, insecure-skip-tls-verify: true}}
`), 0o600); err != nil {
		t.Fatal(err)
	}
	k := loadKubeconfig([]string{"--kubeconfig", cfg})
	if e, ok := k.endpoint("file"); !ok || string(e.ca) != "from the file" || e.insecure {
		t.Errorf("file: %+v", e)
	}
	if e, ok := k.endpoint("data"); !ok || string(e.ca) != "inline" || !e.insecure {
		t.Errorf("data: %+v", e)
	}
}
