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
	"encoding/json"
	"fmt"
	"hash/fnv"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// cluster is one simulated cluster. It is kept as a JSON file, so that every
// command starts from what the last one left, and a check can read it.
type cluster struct {
	// Seed is YAML that becomes the objects of a cluster nobody used yet.
	Seed    string   `json:"seed,omitempty"`
	Objects []object `json:"objects"`
	// Crashes are the containers that do not stay up, by namespace and the
	// name of the pod or of its Deployment: "shop/web".
	Crashes map[string]crash `json:"crashes,omitempty"`
	// Used is how many GiB are written to a claim, by namespace and name.
	Used map[string]float64 `json:"used,omitempty"`
	// Forbidden are resources the user may not touch: "kube-system/secrets".
	Forbidden []string `json:"forbidden,omitempty"`
	// Unreachable is an API server that does not answer.
	Unreachable bool `json:"unreachable,omitempty"`
	// Webhook is set when the admission webhook is installed.
	Webhook  bool `json:"webhook,omitempty"`
	Revision int  `json:"revision"`

	path   string
	loaded string
}

// crash is a container that keeps exiting from one moment to another.
type crash struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
	Log   string    `json:"log,omitempty"`
}

func openCluster(dir, context string, now time.Time) (*cluster, error) {
	c := &cluster{path: filepath.Join(dir, context+".json")}
	b, err := os.ReadFile(c.path)
	if err != nil {
		return nil, fmt.Errorf("there is no simulated cluster %q", context)
	}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("cannot read the simulated cluster %q: %w", context, err)
	}
	c.loaded = string(b)
	if c.Seed != "" {
		if c.Objects, err = decodeYAML([]byte(c.Seed)); err != nil {
			return nil, err
		}
		c.Seed = ""
	}
	for _, o := range c.Objects {
		c.birth(o, now.Add(-72*time.Hour))
	}
	c.settle(now)
	return c, nil
}

// save writes the cluster down when something in it changed.
func (c *cluster) save() error {
	b, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("cannot encode the simulated cluster: %w", err)
	}
	if string(b) == c.loaded {
		return nil
	}
	if err := os.WriteFile(c.path, b, 0o600); err != nil {
		return fmt.Errorf("cannot save the simulated cluster: %w", err)
	}
	return nil
}

func (c *cluster) next() int { c.Revision++; return c.Revision }

// birth fills in what the API server adds to every new object.
func (c *cluster) birth(o object, at time.Time) {
	if o.str(fMetadata, fUID) == "" {
		o.put(fmt.Sprintf("00000000-0000-4000-8000-%012d", c.next()), fMetadata, fUID)
	}
	if o.str(fMetadata, fCreated) == "" {
		o.put(at.UTC().Format(time.RFC3339), fMetadata, fCreated)
	}
	if o.num(fMetadata, fGeneration) == 0 {
		o.put(float64(1), fMetadata, fGeneration)
	}
	if o.kind() == kindDeployment && o.dig(fSpec, fReplicas) == nil {
		o.put(float64(1), fSpec, fReplicas)
	}
}

func (c *cluster) find(kind, ns, name string) object {
	for _, o := range c.Objects {
		if o.kind() == kind && o.name() == name && o.ns() == ns {
			return o
		}
	}
	return nil
}

// list is every object of a kind, by namespace and name; ns "" means all.
func (c *cluster) list(kind, ns string) []object {
	var out []object
	for _, o := range c.Objects {
		if o.kind() == kind && (ns == "" || o.ns() == ns) {
			out = append(out, o)
		}
	}
	slices.SortStableFunc(out, func(a, b object) int { return strings.Compare(a.ns()+"/"+a.name(), b.ns()+"/"+b.name()) })
	return out
}

func (c *cluster) store(o object) {
	for i, old := range c.Objects {
		if old.kind() == o.kind() && old.name() == o.name() && old.ns() == o.ns() {
			c.Objects[i] = o
			return
		}
	}
	c.Objects = append(c.Objects, o)
}

func (c *cluster) remove(gone func(object) bool) {
	c.Objects = slices.DeleteFunc(c.Objects, gone)
}

// settle does the work of the controllers and the kubelets: the state every
// object would have reached by now.
func (c *cluster) settle(now time.Time) {
	for _, d := range c.list(kindDeployment, "") {
		c.rollOut(d, now)
	}
	c.remove(func(o object) bool { return c.orphaned(o) })
	for _, p := range c.list(kindPod, "") {
		c.runPod(p, now)
	}
	for _, d := range c.list(kindDeployment, "") {
		c.reportDeployment(d)
	}
	c.remove(func(o object) bool { return o.kind() == kindSlice })
	for _, s := range c.list(kindService, "") {
		c.publish(s)
	}
	for _, b := range c.list(kindBudget, "") {
		c.countBudget(b)
	}
	for _, v := range c.list(kindClaim, "") {
		v.put("Bound", fStatus, "phase")
	}
}

// orphaned reports an object whose controller is gone.
func (c *cluster) orphaned(o object) bool {
	for _, owner := range items(o.dig(fMetadata, fOwners)) {
		if live := c.find(owner.str(fKind), o.ns(), owner.str(fName)); live == nil || live.str(fMetadata, fUID) != owner.str(fUID) {
			return true
		}
	}
	return false
}

func short(n int, parts ...any) string {
	const letters = "bcdfghjklmnpqrstvwxz2456789"
	h := fnv.New64a()
	b, _ := json.Marshal(parts)
	_, _ = h.Write(b)
	sum := h.Sum64()
	var out strings.Builder
	for range n {
		out.WriteByte(letters[sum%uint64(len(letters))])
		sum /= uint64(len(letters))
	}
	return out.String()
}

// tag is what the simulated registry has: versions, and the usual variants
// of them.
var tag = regexp.MustCompile(`^(latest|stable|mainline|v?\d+(\.\d+){0,3})(-(alpine|slim|perl|debian|bookworm|trixie|otel)\d*(\.\d+)?)*$`)

// pullable reports an image that the simulated registry has.
func pullable(image string) bool {
	if strings.Contains(image, "@sha256:") {
		return true
	}
	last := image[strings.LastIndex(image, "/")+1:]
	_, version, tagged := strings.Cut(last, ":")
	return last != "" && (!tagged || tag.MatchString(version))
}

func podsPullable(spec object) bool {
	for _, ctr := range items(spec[fContainers]) {
		if !pullable(ctr.str(fImage)) {
			return false
		}
	}
	return true
}

// maxUnavailable and maxSurge are the defaults of a rolling update: 25%, the
// first rounded down and the second rounded up.
func maxUnavailable(replicas int) int { return replicas / 4 }
func maxSurge(replicas int) int       { return (replicas + 3) / 4 }

// rollOut brings the ReplicaSets and pods of a Deployment to where a rolling
// update gets: to the end, or, when the new pods cannot start, to the point
// where maxUnavailable stops it.
func (c *cluster) rollOut(d object, now time.Time) {
	want := d.num(fSpec, fReplicas)
	hash := short(10, d.dig(fSpec, fTemplate))
	name := d.name() + "-" + hash
	current := c.find(kindReplicaSet, d.ns(), name)
	if current == nil {
		current = c.child(d, kindReplicaSet, name, now)
		current.put(d.dig(fSpec, fTemplate), fSpec, fTemplate)
		current.put(d.dig(fSpec, fSelector), fSpec, fSelector)
		current = current.clone()
		c.store(current)
	}
	fresh := want
	stuck := !podsPullable(d.podSpec())
	for _, rs := range c.list(kindReplicaSet, d.ns()) {
		had := rs.num(fSpec, fReplicas)
		if rs.name() == name || !owns(d, rs) || had == 0 {
			continue
		}
		kept := 0
		if stuck && podsPullable(rs.podSpec()) {
			kept = min(want-maxUnavailable(want), had)
			fresh = want + maxSurge(want) - kept
			stuck = false // only one of the old ones keeps its pods
		}
		c.scaleSet(rs, kept, now)
	}
	c.scaleSet(current, fresh, now)
}

func owns(owner, o object) bool {
	for _, r := range items(o.dig(fMetadata, fOwners)) {
		if r.str(fUID) == owner.str(fMetadata, fUID) {
			return true
		}
	}
	return false
}

// child is a new object that a controller made for its owner.
func (c *cluster) child(owner object, kind, name string, now time.Time) object {
	info, _ := findKind(kind)
	parent, _ := findKind(owner.kind())
	o := object{fAPIVersion: info.apiVersion(), fKind: kind}
	o.put(name, fMetadata, fName)
	o.put(owner.ns(), fMetadata, fNamespace)
	labels := maps.Clone(owner.dict(fSpec, fTemplate, fMetadata, fLabels))
	o.put(labels, fMetadata, fLabels)
	o.put([]any{map[string]any{
		fAPIVersion: parent.apiVersion(), fKind: owner.kind(), fName: owner.name(),
		fUID: owner.str(fMetadata, fUID), "controller": true,
	}}, fMetadata, fOwners)
	c.birth(o, now)
	return o
}

func (c *cluster) scaleSet(rs object, want int, now time.Time) {
	rs.put(float64(want), fSpec, fReplicas)
	var pods []object
	for _, p := range c.list(kindPod, rs.ns()) {
		if owns(rs, p) {
			pods = append(pods, p)
		}
	}
	for len(pods) > want {
		last := pods[len(pods)-1].name()
		pods = pods[:len(pods)-1]
		c.remove(func(o object) bool { return o.kind() == kindPod && o.ns() == rs.ns() && o.name() == last })
	}
	for i := len(pods); i < want; i++ {
		p := c.child(rs, kindPod, rs.name()+"-"+short(5, rs.name(), c.next()), now)
		p.put(rs.dig(fSpec, fTemplate, fSpec), fSpec)
		c.store(p.clone())
	}
	ready := 0
	for _, p := range c.list(kindPod, rs.ns()) {
		if owns(rs, p) {
			c.runPod(p, now)
			ready += readyCount(p)
		}
	}
	rs.put(map[string]any{fReplicas: float64(want), "readyReplicas": float64(ready)}, fStatus)
}

// readyCount is 1 for a pod that is ready, and 0 for any other.
func readyCount(p object) int {
	for _, cond := range items(p.dig(fStatus, fConditions)) {
		if cond.str("type") == condReady && cond.str(fStatus) == condTrue {
			return 1
		}
	}
	return 0
}

// script is what was planned for a pod: its own crashes, or those of the
// Deployment it belongs to.
func (c *cluster) script(p object) (crash, bool) {
	name := p.name()
	for _, owner := range items(p.dig(fMetadata, fOwners)) {
		if rs := c.find(kindReplicaSet, p.ns(), owner.str(fName)); rs != nil {
			for _, d := range items(rs.dig(fMetadata, fOwners)) {
				name = d.str(fName)
			}
		}
	}
	s, ok := c.Crashes[p.ns()+"/"+name]
	return s, ok
}

// runPod is the kubelet: what the pod's containers are doing now.
func (c *cluster) runPod(p object, now time.Time) {
	if p.str(fSpec, "nodeName") == "" {
		nodes := c.list(kindNode, "")
		if len(nodes) == 0 {
			p.put(map[string]any{"phase": "Pending"}, fStatus)
			return
		}
		h := 0
		for _, r := range p.name() {
			h += int(r)
		}
		p.put(nodes[h%len(nodes)].name(), fSpec, "nodeName")
	}
	started := p.time(fMetadata, fCreated)
	script, crashing := c.script(p)
	phase, ready := "Running", true
	var statuses []any
	for _, ctr := range items(p.dig(fSpec, fContainers)) {
		st := map[string]any{
			fName: ctr.str(fName), fImage: ctr.str(fImage), fRestarts: 0, "ready": true,
			"state": map[string]any{"running": map[string]any{fStartedAt: stamp(started)}},
		}
		switch {
		case !pullable(ctr.str(fImage)):
			phase = "Pending"
			st["ready"] = false
			st["state"] = waiting("ImagePullBackOff", "Back-off pulling image \""+ctr.str(fImage)+"\"")
		case crashing:
			script.play(st, started, now)
		}
		ready = ready && st["ready"] == true
		statuses = append(statuses, st)
	}
	condition := "False"
	if ready {
		condition = condTrue
	}
	p.put(normal(map[string]any{
		"phase": phase, "startTime": stamp(started), "containerStatuses": statuses,
		"podIP":     fmt.Sprintf("10.244.0.%d", 10+len(p.name())+p.num(fMetadata, fGeneration)),
		fConditions: []any{map[string]any{"type": condReady, fStatus: condition}},
	}), fStatus)
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func waiting(reason, message string) map[string]any {
	return map[string]any{"waiting": map[string]any{fReason: reason, "message": message}}
}

// play is a container that exits a moment after every start, with the
// kubelet's back-off in between: 10 seconds, doubling, at most five minutes.
func (s crash) play(st map[string]any, created, now time.Time) {
	const run = 2 * time.Second
	start := s.From
	if created.After(start) {
		start = created
	}
	if start.After(s.Until) {
		return
	}
	restarts, delay := 0, 10*time.Second
	last := start.Add(run)
	for next := last.Add(delay); next.Before(now) && next.Before(s.Until); next = last.Add(delay) {
		restarts, last, delay = restarts+1, next.Add(run), min(2*delay, 5*time.Minute)
	}
	ended := map[string]any{"terminated": map[string]any{"exitCode": 1, fReason: "Error", fStartedAt: stamp(last.Add(-run)), "finishedAt": stamp(last)}}
	st["lastState"] = ended
	if back := last.Add(delay); !back.Before(s.Until) && !back.After(now) {
		st[fRestarts] = restarts + 1
		st["state"] = map[string]any{"running": map[string]any{fStartedAt: stamp(back)}}
		return
	}
	st[fRestarts], st["ready"] = restarts, false
	st["state"] = waiting("CrashLoopBackOff", "back-off "+delay.String()+" restarting failed container")
}

// reportDeployment writes the status of a Deployment from its pods.
func (c *cluster) reportDeployment(d object) {
	total, ready, updated := 0, 0, 0
	for _, rs := range c.list(kindReplicaSet, d.ns()) {
		if !owns(d, rs) {
			continue
		}
		n := rs.num(fSpec, fReplicas)
		total, ready = total+n, ready+rs.num(fStatus, "readyReplicas")
		if rs.name() == d.name()+"-"+short(10, d.dig(fSpec, fTemplate)) {
			updated = n
		}
	}
	want := d.num(fSpec, fReplicas)
	available, reason := condTrue, "MinimumReplicasAvailable"
	if ready < want-maxUnavailable(want) {
		available, reason = "False", "MinimumReplicasUnavailable"
	}
	d.put(normal(map[string]any{
		"observedGeneration": d.num(fMetadata, fGeneration), fReplicas: total, "updatedReplicas": min(updated, want),
		"readyReplicas": ready, "availableReplicas": ready,
		fConditions: []any{map[string]any{"type": "Available", fStatus: available, fReason: reason}},
	}), fStatus)
}

// publish writes the EndpointSlice of a Service.
func (c *cluster) publish(s object) {
	selector := s.dict(fSpec, fSelector)
	if len(selector) == 0 {
		return
	}
	var endpoints []any
	for _, p := range c.list(kindPod, s.ns()) {
		if selects(selector, p.dict(fMetadata, fLabels)) {
			endpoints = append(endpoints, map[string]any{
				"addresses": []any{p.str(fStatus, "podIP")},
				fConditions: map[string]any{"ready": readyCount(p) == 1},
				"targetRef": map[string]any{fKind: kindPod, fName: p.name(), fUID: p.str(fMetadata, fUID)},
			})
		}
	}
	o := object{fAPIVersion: "discovery.k8s.io/v1", fKind: kindSlice, "endpoints": endpoints}
	o.put(s.name()+"-"+short(5, s.name()), fMetadata, fName)
	o.put(s.ns(), fMetadata, fNamespace)
	o.put(map[string]any{"kubernetes.io/service-name": s.name()}, fMetadata, fLabels)
	o.put(s.str(fMetadata, fCreated), fMetadata, fCreated)
	c.store(o.clone())
}

// countBudget writes the status of a PodDisruptionBudget.
func (c *cluster) countBudget(b object) {
	expected, healthy := 0, 0
	for _, p := range c.list(kindPod, b.ns()) {
		if selects(b.dict(fSpec, fSelector, fMatchLabels), p.dict(fMetadata, fLabels)) {
			expected++
			healthy += readyCount(p)
		}
	}
	desired := expected - scaled(b.dig(fSpec, "maxUnavailable"), expected)
	if least := b.dig(fSpec, "minAvailable"); least != nil {
		desired = scaled(least, expected)
	}
	b.put(normal(map[string]any{
		"expectedPods": expected, "currentHealthy": healthy, "desiredHealthy": desired,
		"disruptionsAllowed": max(healthy-desired, 0),
	}), fStatus)
}

// scaled is a number, or a percentage of total, rounded up.
func scaled(v any, total int) int {
	if n, ok := v.(float64); ok {
		return int(n)
	}
	s, _ := v.(string)
	n, _ := strconv.Atoi(strings.TrimSuffix(s, "%"))
	if strings.HasSuffix(s, "%") {
		return (n*total + 99) / 100
	}
	return n
}
