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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	deployHalfway = `{"kind":"Deployment","metadata":{"generation":4},"spec":{"replicas":3},"status":{"observedGeneration":4,"readyReplicas":3,"updatedReplicas":1}}`
	deployDone    = `{"kind":"Deployment","metadata":{"generation":4},"spec":{"replicas":3},"status":{"observedGeneration":4,"readyReplicas":3,"updatedReplicas":3}}`
	deployUnseen  = `{"kind":"Deployment","metadata":{"generation":5},"spec":{"replicas":3},"status":{"observedGeneration":4,"readyReplicas":3,"updatedReplicas":3}}`
)

func TestParseProgress(t *testing.T) {
	for _, tc := range []struct {
		json string
		want rolloutProgress
		done bool
	}{
		{deployHalfway, rolloutProgress{3, 3, 1}, false},
		{deployDone, rolloutProgress{3, 3, 3}, true},
		{deployUnseen, rolloutProgress{3, 3, 0}, false},
		{`{"kind":"StatefulSet","metadata":{"generation":1},"spec":{},"status":{"observedGeneration":1}}`, rolloutProgress{1, 0, 0}, false},
		{`{"kind":"DaemonSet","metadata":{"generation":1},"status":{"observedGeneration":1,"desiredNumberScheduled":2,"numberReady":2,"updatedNumberScheduled":2}}`, rolloutProgress{2, 2, 2}, true},
	} {
		if got, ok := parseProgress(tc.json); !ok || got != tc.want || got.done() != tc.done {
			t.Errorf("%s: %+v %v", tc.json, got, ok)
		}
	}
	for _, bad := range []string{"", "{", `{"kind":"Pod"}`} {
		if _, ok := parseProgress(bad); ok {
			t.Errorf("progress of %q", bad)
		}
	}
}

func TestRolloutTarget(t *testing.T) {
	for args, want := range map[string]string{
		"rollout status deploy/web -n shop": "shop/deployment/web",
		"rollout status deployment web":     "/deployment/web",
		"rollout status sts/db --timeout 5": "/statefulset/db",
		"rollout status -f web.yaml":        "",
		"rollout status deploy -l app=web":  "",
		"rollout status pod/x":              "",
		"get deploy/web":                    "",
	} {
		if got := rolloutTarget(strings.Fields(args)); got != want {
			t.Errorf("%s: %q, want %q", args, got, want)
		}
	}
	out := "deployment.apps/web restarted\ndaemonset.apps/log restarted\ndeployment.apps/no restarted (dry run)\n"
	if got := strings.Join(restartedInOutput([]string{"rollout", "restart", "-n", "shop"}, out), " "); got != "shop/deployment/web shop/daemonset/log" {
		t.Errorf("restarted: %q", got)
	}
}

// She never looks as somebody else than you are.
func TestProgressOnlyWithYourOwnIdentity(t *testing.T) {
	calls := 0
	r := Rollout{Context: "prod", Run: func(args []string) (string, string, int) {
		calls++
		if !foregroundCall(args) || !strings.HasPrefix(strings.Join(args, " "), "--context prod ") {
			t.Errorf("call %q", args)
		}
		return deployDone, "", 0
	}}
	for args, want := range map[string]int{
		"rollout status deploy/web": 1, "--kubeconfig x -n shop rollout status deploy/web": 1,
		"--as bob rollout status deploy/web": 0, "--token=t rollout status deploy/web": 0, "-s x rollout status deploy/web": 0,
	} {
		calls = 0
		r.Args = strings.Fields(args)
		if p := r.progress(rolloutTarget(r.Args)); calls != want || (p != nil) != (want == 1) {
			t.Errorf("%s: %d calls, %v", args, calls, p)
		}
	}
}

// rolloutKubectl answers her looks from $PROGRESS and is otherwise the
// kubectl you typed.
const rolloutKubectl = `echo "$*" >> "$0.log"
case "$*" in
*"-o json"*) cat "$PROGRESS"; exit ;;
"rollout restart"*) echo "deployment.apps/web restarted" ;;
"rollout status"*)
  echo 'Waiting for deployment "web" rollout to finish: 1 out of 3 new replicas have been updated...'
  sleep 1
  [ "${EXIT:-0}" = 0 ] || { echo "error: timed out waiting for the condition" >&2; exit "$EXIT"; }
  [ -z "$THEN" ] || cp "$THEN" "$PROGRESS"
  echo 'deployment "web" successfully rolled out' ;;
esac
`

func TestFiveMinutes(t *testing.T) {
	s := newSandbox(t, rolloutKubectl)
	file := func(name, content string) string {
		p := filepath.Join(s.dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	progress, then := file("progress", deployUnseen), file("then", deployDone)
	env := []string{"KUBECONFIG=" + s.kubeconfig("prod", "prod"), "PROGRESS=" + progress}

	out, said, code := s.acting(env, "rollout", "restart", "deploy/web")
	if out != "deployment.apps/web restarted\n" || code != 0 || !strings.Contains(said, "Five minutes. 💄 (deployment/web: 3 of 3 replicas ready, 0 of 3 on the new version, just restarted)") {
		t.Errorf("restart: stdout %q stderr %q code %d", out, said, code)
	}

	file("progress", deployHalfway)
	const waiting = "Waiting for deployment \"web\" rollout to finish: 1 out of 3 new replicas have been updated...\n"
	out, said, code = s.acting(append(env, "EXIT=1"), "rollout", "status", "deploy/web")
	if out != waiting || code != 1 || !strings.Contains(said, "1 of 3 on the new version") || !strings.Contains(said, "Don't rush me") || strings.Contains(said, "Ready.") {
		t.Errorf("timed out: stdout %q stderr %q code %d", out, said, code)
	}
	s.run([]string{"MISOGYNETES=always"}, "sorry", "for", "the", "rollout")
	out, said, code = s.acting(append(env, "THEN="+then), "rollout", "status", "deploy/web")
	if out != waiting+"deployment \"web\" successfully rolled out\n" || code != 0 {
		t.Errorf("status: stdout %q code %d", out, code)
	}
	if !strings.Contains(said, "3 of 3 replicas ready, 1 of 3 on the new version") || !strings.Contains(said, "Ready.") || !strings.Contains(said, "3 of 3 on the new version") || !strings.Contains(said, "since the restart") {
		t.Errorf("status: %q", said)
	}

	// "--watch=false" exits 0 at once; that does not make her ready.
	file("progress", deployHalfway)
	if _, said, _ = s.acting(env, "rollout", "status", "deploy/web", "--watch=false"); strings.Contains(said, "Ready.") {
		t.Errorf("not ready, and says she is: %q", said)
	}

	// In a pipe: your command and nothing else.
	_ = os.Remove(s.fake + ".log")
	if out, said, _ := s.run(append(env, "MISOGYNETES="), "rollout", "restart", "deploy/web"); out != "deployment.apps/web restarted\n" || said != "" {
		t.Errorf("pipe: %q %q", out, said)
	}
	if got := s.kubectlCalls(); len(got) != 1 {
		t.Errorf("pipe: she looked: %q", got)
	}
}

func TestReadyLate(t *testing.T) {
	var said []string
	f := &follower{
		object: "/deployment/web", since: time.Now().Add(-6 * time.Minute), suffix: " so far",
		rollout: Rollout{Context: "prod", Run: func([]string) (string, string, int) { return "", "", 1 }},
		say:     func(l string) { said = append(said, l) }, done: make(chan struct{}),
	}
	if !f.finish(0) || len(said) != 1 || !strings.HasPrefix(said[0], readyLate) || !strings.Contains(said[0], "6m0s") {
		t.Errorf("%q", said)
	}
	f.done, said = make(chan struct{}), nil
	if f.finish(130) || len(said) != 0 {
		t.Errorf("interrupted: %q", said)
	}
	f.done, f.rollout.Args = make(chan struct{}), []string{"rollout", "status", "-f", "x", "--watch=false"}
	if f.finish(0) || len(said) != 0 {
		t.Errorf("claims to be ready without knowing: %q", said)
	}
}
