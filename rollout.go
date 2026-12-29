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
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// "I'm almost ready, five minutes." On "rollout status" and right after
// "rollout restart" she says what he expects her to say, and next to it is
// how far the rollout really is. kubectl's own output is not touched.

const (
	// followPoll is how often she looks while "rollout status" waits.
	followPoll = 3 * time.Second
	// followSay is the longest she keeps quiet while it waits.
	followSay = 30 * time.Second
	// maxRestarted is how many restarted objects she looks at.
	maxRestarted = 3
	// restartFresh is how long a restart is what a status is about.
	restartFresh = time.Hour
	fiveMinutes  = 5 * time.Minute
)

// Restart is the last thing you restarted through her.
type Restart struct {
	Object  string    `json:"object"` // namespace/kind/name
	Context string    `json:"context"`
	At      time.Time `json:"at"`
}

// rolloutProgress is how far a rollout is, from the object's own status.
type rolloutProgress struct {
	Want, Ready, Updated int
}

func (p rolloutProgress) done() bool { return p.Ready >= p.Want && p.Updated >= p.Want }

func (p rolloutProgress) String() string {
	return fmt.Sprintf("%d of %d replicas ready, %d of %d on the new version", p.Ready, p.Want, p.Updated, p.Want)
}

// parseProgress reads a Deployment, StatefulSet or DaemonSet. Until its
// controller has seen the new version nothing is on it, whatever the
// status still says about the old one.
func parseProgress(out string) (rolloutProgress, bool) {
	var o struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Generation int64 `json:"generation"`
		} `json:"metadata"`
		Spec struct {
			Replicas *int `json:"replicas"`
		} `json:"spec"`
		Status struct {
			ObservedGeneration     int64 `json:"observedGeneration"`
			ReadyReplicas          int   `json:"readyReplicas"`
			UpdatedReplicas        int   `json:"updatedReplicas"`
			DesiredNumberScheduled int   `json:"desiredNumberScheduled"`
			NumberReady            int   `json:"numberReady"`
			UpdatedNumberScheduled int   `json:"updatedNumberScheduled"`
		} `json:"status"`
	}
	if json.Unmarshal([]byte(out), &o) != nil {
		return rolloutProgress{}, false
	}
	var p rolloutProgress
	switch o.Kind {
	case "Deployment", "StatefulSet":
		p = rolloutProgress{Want: 1, Ready: o.Status.ReadyReplicas, Updated: o.Status.UpdatedReplicas}
		if o.Spec.Replicas != nil {
			p.Want = *o.Spec.Replicas
		}
	case "DaemonSet":
		p = rolloutProgress{Want: o.Status.DesiredNumberScheduled, Ready: o.Status.NumberReady, Updated: o.Status.UpdatedNumberScheduled}
	default:
		return p, false
	}
	if o.Status.ObservedGeneration < o.Metadata.Generation {
		p.Updated = 0
	}
	return p, true
}

// rolloutKinds are the kinds that roll out.
var rolloutKinds = map[string]string{"deployment": "deployments", "statefulset": "statefulsets", "daemonset": "daemonsets"}

// rolloutTarget is the object "rollout status" names, or "" when it is
// picked by a selector or a file.
func rolloutTarget(args []string) string {
	w := Words(args)
	if len(w) < 3 || w[0] != "rollout" {
		return ""
	}
	o := ""
	if strings.Contains(w[2], "/") {
		o = objectOf(namespaceOf(args), "", w[2])
	} else if len(w) > 3 {
		o = objectOf(namespaceOf(args), kindOf(w[2]), w[3])
	}
	if _, kind, _ := splitObject(o); rolloutKinds[kind] == "" {
		return ""
	}
	return o
}

var restartedLine = regexp.MustCompile(`^([A-Za-z0-9.-]+/[a-z0-9.-]+) restarted$`)

// restartedInOutput are the objects kubectl says it restarted.
func restartedInOutput(args []string, stdout string) []string {
	var objs []string
	for _, line := range strings.Split(stdout, "\n") {
		m := restartedLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		if o := objectOf(namespaceOf(args), "", m[1]); o != "" {
			objs = append(objs, o)
		}
	}
	return objs
}

// identityFlags change who asks or which server is asked. She does not
// repeat them, so with one of them she asks nothing.
var identityFlags = []string{"--as", "--as-group", "--as-uid", "--cluster", "--user", "--server", "-s", "--token",
	"--client-certificate", "--client-key", "--certificate-authority", "--username", "--password"}

// Rollout looks at one rollout, read-only, in one context.
type Rollout struct {
	Context string
	Args    []string // the command you typed
	Run     func(args []string) (stdout, stderr string, code int)
}

// progress reads how far an object is. It is false when she may not or
// cannot tell, and then she gives no numbers.
func (r Rollout) progress(object string) (rolloutProgress, bool) {
	ns, kind, name := splitObject(object)
	if r.Context == "" || rolloutKinds[kind] == "" || flagValue(r.Args, identityFlags...) != "" {
		return rolloutProgress{}, false
	}
	args := []string{"--context", r.Context}
	if k := flagValue(r.Args, "--kubeconfig"); k != "" {
		args = append(args, "--kubeconfig", k)
	}
	args = append(args, "--request-timeout", "5s", "get", rolloutKinds[kind], name, "-o", "json")
	if ns != "" {
		args = append(args, "-n", ns)
	}
	out, _, code := r.Run(args)
	if code != 0 {
		return rolloutProgress{}, false
	}
	return parseProgress(out)
}

// almostReady is one of her lines with the facts next to it. The numbers
// are left out when there are none.
func almostReady(line, object string, p rolloutProgress, known bool, elapsed string) string {
	facts := elapsed
	if known {
		facts = p.String() + ", " + elapsed
	}
	if object != "" {
		_, kind, name := splitObject(object)
		facts = kind + "/" + name + ": " + facts
	}
	return line + " (" + facts + ")"
}

// follower keeps you posted while "rollout status" waits.
type follower struct {
	rollout Rollout
	object  string
	since   time.Time // what the elapsed time is counted from
	suffix  string    // " so far" or " since the restart"
	say     func(string)

	mu      sync.Mutex
	stopped bool
	done    chan struct{}
	last    rolloutProgress
	saidAt  time.Time
	n       int
}

func (f *follower) elapsed() string {
	return time.Since(f.since).Round(time.Second).String() + f.suffix
}

func (f *follower) start() {
	f.done = make(chan struct{})
	go func() {
		t := time.NewTicker(followPoll)
		defer t.Stop()
		for {
			f.tick()
			select {
			case <-f.done:
				return
			case <-t.C:
			}
		}
	}()
}

// tick is one look: she speaks at first, when something moved, and when she
// has been quiet for followSay.
func (f *follower) tick() {
	p, ok := f.rollout.progress(f.object)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stopped || (ok && p.done()) || (f.n > 0 && time.Since(f.saidAt) < followSay && (!ok || p == f.last)) {
		return
	}
	line := almostReadyLines[f.n%len(almostReadyLines)]
	f.n++
	f.saidAt = time.Now()
	if ok {
		f.last = p
	}
	f.say(almostReady(line, f.object, p, ok, f.elapsed()))
}

// finish is her last word, after kubectl has exited with code. She says she
// is ready only when the object says so, or, where she could not look, when
// kubectl waited for it and vouches for it.
func (f *follower) finish(code int, waited bool) bool {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	close(f.done)
	if code >= 128 {
		return false // interrupted: nobody wants to hear it
	}
	p, ok := f.rollout.progress(f.object)
	if code == 0 && ((ok && p.done()) || (!ok && waited)) {
		line := readyLate
		if time.Since(f.since) <= fiveMinutes {
			line = readyInTime
		}
		f.say(almostReady(line, f.object, p, ok, f.elapsed()))
		return true
	}
	if ok {
		f.say(almostReady(dontRushMe, f.object, p, ok, f.elapsed()))
	}
	return false
}

// waits reports a "rollout status" that waits for the end.
func waits(args []string) bool {
	for _, a := range args {
		if a == "--watch=false" || a == "-w=false" {
			return false
		}
	}
	return true
}

// noteRestart remembers what you restarted, so that a status right after it
// counts from there.
func (c *Cluster) noteRestart(objects []string) {
	if len(objects) > 0 {
		c.State.Restart = &Restart{Object: objects[0], Context: c.Context, At: c.Now}
	}
}

// restartedAt is when you restarted this object, if that was recent.
func (c *Cluster) restartedAt(object string) (time.Time, bool) {
	r := c.State.Restart
	if r == nil || object == "" || r.Object != object || r.Context != c.Context || !c.recent(r.At, restartFresh) {
		return time.Time{}, false
	}
	return r.At, true
}

// follow gets her ready to keep you posted about a "rollout status".
func (c *Cluster) follow(look Rollout) *follower {
	f := &follower{rollout: look, object: rolloutTarget(look.Args), since: time.Now(), suffix: " so far",
		say: func(line string) { say([]string{line}) }}
	if at, ok := c.restartedAt(f.object); ok {
		f.since, f.suffix = at, " since the restart"
	}
	return f
}

// almostReadyAll is what she says right after a restart, once per object.
func almostReadyAll(look Rollout, restarted []string) []string {
	var lines []string
	for i, o := range restarted {
		if i == maxRestarted {
			break
		}
		p, ok := look.progress(o)
		lines = append(lines, almostReady(almostReadyLines[i%len(almostReadyLines)], o, p, ok, "just restarted"))
	}
	return lines
}
