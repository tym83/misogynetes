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
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSheRecallsWithExactDates(t *testing.T) {
	c := cluster(3)
	c.Context = "prod"
	at := time.Date(2026, 3, 3, 14, 2, 0, 0, time.Local)
	c.State.Deletions = []Deletion{{Kind: "deployment", Name: "web", Context: "prod", At: at}}

	said := c.recall([]string{"delete", "deploy", "web"})
	if len(said) != 1 || !strings.Contains(said[0], "deployment/web (prod)") || !strings.Contains(said[0], "March 3 at 14:02") {
		t.Errorf("the same delete: %q", said)
	}
	if said := c.recall([]string{"delete", "deploy", "web", "--dry-run=client"}); len(said) != 0 {
		t.Errorf("a dry run: %q", said)
	}
	c.Context = "staging"
	if said := c.recall([]string{"get", "pods"}); len(said) != 0 {
		t.Errorf("a read: %q", said)
	}

	// Any other change: now and then, never twice within recallGap, and the
	// date is always the real one.
	c.State.RecalledAt = nil
	n := 0
	for i := 0; i < 100; i++ {
		for _, l := range c.recall([]string{"apply", "-f", "x.yaml"}) {
			n++
			if !strings.Contains(l, "March 3 at 14:02") || !strings.Contains(l, "deployment/web (prod)") {
				t.Fatalf("recalled without the facts: %q", l)
			}
		}
	}
	if n != 1 {
		t.Errorf("recalled %d times within %v", n, recallGap)
	}
}

func TestAnniversaries(t *testing.T) {
	now := time.Date(2027, 3, 3, 9, 0, 0, 0, time.Local)
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 3, 3, 23, 0, 0, 0, time.Local), "A year"},
		{time.Date(2025, 3, 3, 23, 0, 0, 0, time.Local), "2 years"},
		{time.Date(2027, 2, 3, 1, 0, 0, 0, time.Local), "A month"},
		{time.Date(2026, 12, 3, 1, 0, 0, 0, time.Local), "3 months"},
		{time.Date(2026, 9, 3, 1, 0, 0, 0, time.Local), "6 months"},
		{time.Date(2027, 1, 3, 1, 0, 0, 0, time.Local), ""},
		{time.Date(2026, 3, 4, 1, 0, 0, 0, time.Local), ""},
		{now, ""},
	} {
		c := cluster(3)
		c.Now = now
		c.State.Deletions = []Deletion{{Kind: "pod", Name: "x", At: tc.at}}
		if _, got, ok := c.anniversary(); got != tc.want || ok != (tc.want != "") {
			t.Errorf("%v: %q %v, want %q", tc.at, got, ok, tc.want)
		}
	}
	c := cluster(3)
	c.Now = now
	c.State.Deletions = []Deletion{{Kind: "deployment", Name: "web", At: now.AddDate(-1, 0, 0)}}
	if said := c.recall([]string{"get", "pods"}); len(said) != 1 || !strings.Contains(said[0], "A year ago today you deleted deployment/web") {
		t.Errorf("anniversary: %q", said)
	}
	if said := c.recall([]string{"get", "pods"}); len(said) != 0 {
		t.Errorf("twice in a day: %q", said)
	}
}

func TestMemoryIsBounded(t *testing.T) {
	c := cluster(3)
	c.State.Deletions = []Deletion{{Kind: "pod", Name: "old", At: t0.Add(-keepDeletions)}, {Kind: "pod", Name: "kept", At: t0.AddDate(-1, 0, 0)}}
	c.noteDeleted([]string{"shop/pod/new", "shop/pod/new"})
	if len(c.State.Deletions) != 2 || c.State.Deletions[0].Name != "kept" || c.State.Deletions[1].Name != "new" {
		t.Fatalf("kept %+v", c.State.Deletions)
	}
	for i := 0; i < maxDeletions; i++ {
		c.noteDeleted([]string{"/pod/p"})
	}
	if len(c.State.Deletions) != maxDeletions {
		t.Errorf("%d deletions", len(c.State.Deletions))
	}
	// Expired ones go on any command, not only on the next delete.
	c.Now = t0.Add(2 * keepDeletions)
	c.recall([]string{"get", "pods"})
	if len(c.State.Deletions) != 0 {
		t.Errorf("never expired: %d", len(c.State.Deletions))
	}
}

// TestForgiveMeReallyForgets goes through the binary: deletions are written
// down as kubectl reports them, with nothing but kind, name, context and
// time, and forgive-me erases them from the file.
func TestForgiveMeReallyForgets(t *testing.T) {
	s := newSandbox(t, `case "$*" in
*dry-run*) echo 'pod "pretend" deleted (dry run)' ;;
*missing*) ;;
*force*) echo 'pod "stuck" force deleted from shop namespace' ;;
delete*) echo 'deployment.apps "web" deleted from shop namespace' ;;
esac
`)
	env := []string{"KUBECONFIG=" + s.kubeconfig("prod", "prod")}
	s.acting(env, "delete", "deploy", "web", "-n", "shop", "--as", "topsecretuser")
	s.acting(env, "delete", "pod", "pretend", "--dry-run=client")
	s.acting(env, "delete", "pod", "missing", "--ignore-not-found")
	s.acting(env, "delete", "pod", "stuck", "--force")

	var raw struct{ Deletions []map[string]any }
	b, _ := os.ReadFile(s.statePath())
	if err := json.Unmarshal(b, &raw); err != nil || len(raw.Deletions) != 2 {
		t.Fatalf("deletions: %v %s", err, b)
	}
	for i, want := range []string{"deployment/web", "pod/stuck"} {
		d := raw.Deletions[i]
		if len(d) != 4 || d["kind"].(string)+"/"+d["name"].(string) != want || d["context"] != "prod" || d["at"] == nil {
			t.Errorf("deletion %d: %v", i, d)
		}
	}
	always := append(env, "MISOGYNETES=always")
	_, said, _ := s.run(always, "remember")
	if !strings.Contains(said, "deployment/web (prod)") || !strings.Contains(said, "pod/stuck") {
		t.Errorf("remember: %q", said)
	}
	_, said, code := s.run(always, "forgive-me")
	if code != 0 || !strings.Contains(said, forgiven) || !strings.Contains(said, "2 deletions erased") {
		t.Errorf("forgive-me: %d %q", code, said)
	}
	b, _ = os.ReadFile(s.statePath())
	if strings.Contains(string(b), "deletions") || strings.Contains(string(b), "stuck") || strings.Contains(string(b), "shop/") {
		t.Errorf("still in the file: %s", b)
	}
	if !strings.Contains(string(b), "askedToForget") {
		t.Errorf("she said she would remember the asking: %s", b)
	}
	if _, said, _ = s.run(always, "forgive-me"); !strings.Contains(said, "asked me to forget before: today at") || !strings.Contains(said, "0 deletions erased") {
		t.Errorf("again: %q", said)
	}
	if _, said, _ = s.run(always, "remember"); !strings.Contains(said, nothingToRemember) || !strings.Contains(said, "asked me to forget") {
		t.Errorf("remember after: %q", said)
	}
	if files, _ := filepath.Glob(filepath.Join(filepath.Dir(s.statePath()), "*")); len(files) != 2 { // state.json, its lock
		t.Errorf("other files: %q", files)
	}
}

// An apology ends the grudge and nothing else.
func TestApologyKeepsTheMemory(t *testing.T) {
	c := cluster(3)
	c.noteDeleted([]string{"/pod/x"})
	c.State.With = &Visit{Context: "prod", At: t0}
	c.Failed([]string{"delete", "pod", "y"}, "boom")
	if got := c.Sorry("for the delete"); got[0] != apologyAccepted {
		t.Fatalf("%q", got)
	}
	if len(c.State.Deletions) != 1 || c.State.With == nil || c.State.Mood != 0 || c.State.Grudge != "" || c.State.LastError != "" {
		t.Errorf("after the apology: %+v", c.State)
	}
}
