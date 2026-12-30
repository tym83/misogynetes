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
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// targets are the objects that the words of a command name: TYPE,
// TYPE NAME..., TYPE/NAME... and TYPE,TYPE. named is false for a list.
func (k *kubectl) targets(verb string) (found []object, named bool, err error) {
	if len(k.words) == 0 {
		return nil, false, errors.New("you must specify the type of resource to work with")
	}
	if strings.Contains(k.words[0], "/") {
		for _, w := range k.words {
			resource, name, _ := strings.Cut(w, "/")
			o, err := k.one(verb, resource, name)
			if err != nil {
				return nil, true, err
			}
			found = append(found, o)
		}
		return found, true, nil
	}
	if len(k.words) > 1 {
		for _, name := range k.words[1:] {
			o, err := k.one(verb, k.words[0], name)
			if err != nil {
				return nil, true, err
			}
			found = append(found, o)
		}
		return found, true, nil
	}
	for resource := range strings.SplitSeq(k.words[0], ",") {
		some, err := k.many(verb, resource)
		if err != nil {
			return nil, false, err
		}
		found = append(found, some...)
	}
	return found, false, nil
}

func (k *kubectl) kindOf(resource string) (kindInfo, string, error) {
	kind, ok := findKind(resource)
	if !ok {
		return kind, "", failf("error: the server doesn't have a resource type %q", resource)
	}
	ns := k.ns
	if kind.cluster {
		ns = ""
	}
	return kind, ns, nil
}

func (k *kubectl) one(verb, resource, name string) (object, error) {
	kind, ns, err := k.kindOf(resource)
	if err != nil {
		return nil, err
	}
	if err := k.allowed(verb, kind, ns, name); err != nil {
		return nil, err
	}
	if o := k.c.find(kind.kind, ns, name); o != nil {
		return o, nil
	}
	return nil, notFound(kind, name)
}

func (k *kubectl) many(verb, resource string) ([]object, error) {
	kind, ns, err := k.kindOf(resource)
	if err != nil {
		return nil, err
	}
	if verb == "get" {
		verb = "list"
	}
	if err := k.allowed(verb, kind, ns, ""); err != nil {
		return nil, err
	}
	if k.flags.on("--all-namespaces") {
		ns = ""
	}
	selector, err := parseSelector(k.flags.get("--selector", ""))
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(k.c.list(kind.kind, ns), func(o object) bool {
		return len(selector) > 0 && !selects(selector, o.dict(fMetadata, fLabels))
	}), nil
}

// parseSelector reads "a=b,c=d".
func parseSelector(s string) (map[string]any, error) {
	out := map[string]any{}
	if s == "" {
		return out, nil
	}
	for pair := range strings.SplitSeq(s, ",") {
		key, value, ok := strings.Cut(strings.Replace(pair, "==", "=", 1), "=")
		if !ok || strings.ContainsAny(pair, "!() ") {
			return nil, failf("error: the lab's cluster selects by KEY=VALUE only, not by %q", pair)
		}
		out[key] = value
	}
	return out, nil
}

func (k *kubectl) get() error {
	if path := k.flags.get("--raw", ""); path != "" {
		return k.raw(path)
	}
	found, named, err := k.targets("get")
	if err != nil {
		return err
	}
	if k.flags.get("--output", "") == "" && len(found) == 0 {
		where := "No resources found"
		if kind, _ := findKind(k.words[0]); !k.flags.on("--all-namespaces") && !kind.cluster {
			where += " in " + k.ns + " namespace."
		}
		_, _ = fmt.Fprintln(k.Stderr, where)
		return nil
	}
	if named && len(found) == 1 {
		return k.print(found)
	}
	return k.printList(found)
}

// print writes objects in the format of -o. One object is written as itself.
func (k *kubectl) print(found []object) error {
	if len(found) != 1 {
		return k.printList(found)
	}
	return k.encode(found, func(shown []any) any { return shown[0] })
}

func (k *kubectl) printList(found []object) error {
	return k.encode(found, func(shown []any) any {
		return map[string]any{fAPIVersion: "v1", fKind: "List", "items": shown}
	})
}

func (k *kubectl) encode(found []object, wrap func([]any) any) error {
	format := k.flags.get("--output", "")
	if format == "" || format == formatWide {
		k.tables(found)
		return nil
	}
	shown := make([]any, 0, len(found))
	for _, o := range found {
		c := o.clone()
		if !k.flags.on("--show-managed-fields") {
			c.drop(fMetadata, fManaged)
		}
		shown = append(shown, map[string]any(c))
	}
	doc := wrap(shown)
	switch format {
	case "json":
		b, err := json.MarshalIndent(doc, "", "    ")
		if err != nil {
			return fmt.Errorf("cannot encode the answer: %w", err)
		}
		k.printf("%s\n", b)
	case "yaml":
		b, err := yaml.Marshal(doc)
		if err != nil {
			return fmt.Errorf("cannot encode the answer: %w", err)
		}
		k.printf("%s", b)
	case fName:
		for _, o := range found {
			kind, _ := findKind(o.kind())
			k.printf("%s\n", kind.ref(o.name()))
		}
	default:
		return failf("error: the lab's cluster prints json, yaml, name and wide, not %q", format)
	}
	return nil
}

// tables prints one table for each kind.
func (k *kubectl) tables(found []object) {
	mixed := false
	for _, o := range found {
		mixed = mixed || o.kind() != found[0].kind()
	}
	for len(found) > 0 {
		n := 0
		for n < len(found) && found[n].kind() == found[0].kind() {
			n++
		}
		k.oneKind(found[:n], mixed)
		if found = found[n:]; len(found) > 0 {
			k.printf("\n")
		}
	}
}

// oneKind prints the table of one kind; in a mixed list the names say it.
func (k *kubectl) oneKind(found []object, mixed bool) { //nolint:revive // the flag is a column format, not a mode
	kind, _ := findKind(found[0].kind())
	rows := [][]string{k.columns(kind.kind)}
	for _, o := range found {
		row := k.row(o)
		if mixed {
			row[0] = kind.ref(row[0])
		}
		rows = append(rows, row)
	}
	if k.flags.on("--all-namespaces") && !kind.cluster {
		rows[0] = append([]string{"NAMESPACE"}, rows[0]...)
		for i, o := range found {
			rows[i+1] = append([]string{o.ns()}, rows[i+1]...)
		}
	}
	if k.flags.on("--no-headers") {
		rows = rows[1:]
	}
	k.table(rows)
}

// table pads the columns with three spaces, as kubectl does.
func (k *kubectl) table(rows [][]string) {
	var width []int
	for _, r := range rows {
		for i, cell := range r {
			if i == len(width) {
				width = append(width, 0)
			}
			width[i] = max(width[i], len(cell))
		}
	}
	for _, r := range rows {
		var line strings.Builder
		for i, cell := range r {
			line.WriteString(cell)
			if i < len(r)-1 {
				line.WriteString(strings.Repeat(" ", width[i]-len(cell)+3))
			}
		}
		k.printf("%s\n", line.String())
	}
}

// heads are the columns of kubectl's tables. Other kinds have a name and an age.
var heads = map[string]string{
	kindDeployment: "NAME|READY|UP-TO-DATE|AVAILABLE|AGE",
	kindReplicaSet: "NAME|DESIRED|CURRENT|READY|AGE",
	kindService:    "NAME|TYPE|CLUSTER-IP|EXTERNAL-IP|PORT(S)|AGE",
	kindNamespace:  "NAME|STATUS|AGE",
	kindNode:       "NAME|STATUS|ROLES|AGE|VERSION",
	kindClaim:      "NAME|STATUS|VOLUME|CAPACITY|ACCESS MODES|STORAGECLASS|AGE",
	kindBudget:     "NAME|MIN AVAILABLE|MAX UNAVAILABLE|ALLOWED DISRUPTIONS|AGE",
	kindConfigMap:  "NAME|DATA|AGE",
	kindSecret:     "NAME|DATA|AGE",
}

func (k *kubectl) columns(kind string) []string {
	head := cmp.Or(heads[kind], "NAME|AGE")
	if kind == kindPod {
		head = "NAME|READY|STATUS|RESTARTS|AGE"
		if k.flags.get("--output", "") == formatWide {
			head += "|IP|NODE"
		}
	}
	return strings.Split(head, "|")
}

// row is an object in the table of its kind.
func (k *kubectl) row(o object) []string {
	age := humanAge(k.Now.Sub(o.time(fMetadata, fCreated)))
	count := func(path ...string) string { return strconv.Itoa(o.num(path...)) }
	switch o.kind() {
	case kindPod:
		ready, status, restarts := k.podColumns(o)
		row := []string{o.name(), ready, status, restarts, age}
		if k.flags.get("--output", "") == formatWide {
			row = append(row, o.str(fStatus, "podIP"), o.str(fSpec, "nodeName"))
		}
		return row
	case kindDeployment:
		return []string{
			o.name(), count(fStatus, "readyReplicas") + "/" + count(fSpec, fReplicas),
			count(fStatus, "updatedReplicas"), count(fStatus, "availableReplicas"), age,
		}
	case kindReplicaSet:
		return []string{o.name(), count(fSpec, fReplicas), count(fSpec, fReplicas), count(fStatus, "readyReplicas"), age}
	case kindService:
		var ports []string
		for _, p := range items(o.dig(fSpec, "ports")) {
			ports = append(ports, strconv.Itoa(p.num("port"))+"/TCP")
		}
		return []string{o.name(), "ClusterIP", "10.96.0." + strconv.Itoa(20+len(o.name())), none, strings.Join(ports, ","), age}
	case kindNamespace:
		return []string{o.name(), "Active", age}
	case kindNode:
		return []string{o.name(), condReady, none, age, simVersion}
	case kindClaim:
		return []string{o.name(), o.str(fStatus, "phase"), "pvc-" + o.name(), o.str(fSpec, "resources", "requests", "storage"), "RWO", "replicated", age}
	case kindBudget:
		return []string{o.name(), orNA(o.dig(fSpec, "minAvailable")), orNA(o.dig(fSpec, "maxUnavailable")), count(fStatus, "disruptionsAllowed"), age}
	case kindConfigMap, kindSecret:
		return []string{o.name(), strconv.Itoa(len(o.dict(fData))), age}
	}
	return []string{o.name(), age}
}

func orNA(v any) string {
	if v == nil {
		return "N/A"
	}
	return fmt.Sprint(v)
}

// podColumns are READY, STATUS and RESTARTS.
func (k *kubectl) podColumns(p object) (ready, status, restarts string) {
	statuses := items(p.dig(fStatus, "containerStatuses"))
	up, count, status := 0, 0, p.str(fStatus, "phase")
	var last time.Time
	for _, st := range statuses {
		if st["ready"] == true {
			up++
		}
		if reason := st.str("state", "waiting", fReason); reason != "" {
			status = reason
		}
		count += st.num(fRestarts)
		if at := st.time("lastState", "terminated", "finishedAt"); at.After(last) {
			last = at
		}
	}
	restarts = strconv.Itoa(count)
	if count > 0 && !last.IsZero() {
		restarts += " (" + humanAge(k.Now.Sub(last)) + " ago)"
	}
	return fmt.Sprintf("%d/%d", up, len(items(p.dig(fSpec, fContainers)))), status, restarts
}

// humanAge is a duration the way kubectl shortens it.
func humanAge(d time.Duration) string {
	s, m, h := int(d.Seconds()), int(d.Minutes()), int(d.Hours())
	switch {
	case s < 120:
		return fmt.Sprintf("%ds", max(s, 0))
	case m < 10:
		return trimZero("%dm%ds", m, s%60)
	case h < 3:
		return fmt.Sprintf("%dm", m)
	case h < 8:
		return trimZero("%dh%dm", h, m%60)
	case h < 48:
		return fmt.Sprintf("%dh", h)
	case h < 192:
		return trimZero("%dd%dh", h/24, h%24)
	}
	return fmt.Sprintf("%dd", h/24)
}

// trimZero leaves out a second unit of 0.
func trimZero(format string, a, b int) string {
	if b == 0 {
		format = format[:3]
		return fmt.Sprintf(format, a)
	}
	return fmt.Sprintf(format, a, b)
}

func (k *kubectl) describe() error {
	found, _, err := k.targets("get")
	if err != nil {
		return err
	}
	for i, o := range found {
		if i > 0 {
			k.printf("\n\n")
		}
		k.describeOne(o)
	}
	return nil
}

func (k *kubectl) describeOne(o object) {
	line := func(label, format string, a ...any) { k.printf("%-18s %s\n", label+":", fmt.Sprintf(format, a...)) }
	line("Name", "%s", o.name())
	if o.ns() != "" {
		line("Namespace", "%s", o.ns())
	}
	line("Labels", "%s", pairs(o.dict(fMetadata, fLabels)))
	switch o.kind() {
	case kindPod:
		line(kindNode, "%s", o.str(fSpec, "nodeName"))
		line("Status", "%s", o.str(fStatus, "phase"))
	case kindDeployment:
		line("Selector", "%s", pairs(o.dict(fSpec, fSelector, fMatchLabels)))
		line("Replicas", "%d desired | %d updated | %d total | %d available", o.num(fSpec, fReplicas), o.num(fStatus, "updatedReplicas"),
			o.num(fStatus, fReplicas), o.num(fStatus, "availableReplicas"))
	case kindClaim:
		key := o.ns() + "/" + o.name()
		line("Status", "%s", o.str(fStatus, "phase"))
		line("Capacity", "%s", o.str(fSpec, "resources", "requests", "storage"))
		line("Used", "%.1fGi", k.c.Used[key])
	}
	for _, ctr := range items(o.podSpec()[fContainers]) {
		k.printf("Containers:\n  %s:\n    Image:          %s\n", ctr.str(fName), ctr.str(fImage))
		limit := ctr.str("resources", "limits", "memory")
		if limit != "" {
			k.printf("    Limits:\n      memory:  %s\n", limit)
		}
	}
	for _, st := range items(o.dig(fStatus, "containerStatuses")) {
		state := "Running"
		if reason := st.str("state", "waiting", fReason); reason != "" {
			state = "Waiting\n      Reason:       " + reason
		}
		k.printf("    State:          %s\n    Ready:          %v\n    Restart Count:  %d\n", state, st["ready"], st.num(fRestarts))
		if code := st.num("lastState", "terminated", "exitCode"); code > 0 {
			k.printf("    Last State:     Terminated\n      Exit Code:    %d\n", code)
		}
	}
}

func pairs(m map[string]any) string {
	if len(m) == 0 {
		return none
	}
	var out []string
	for _, key := range sortedKeys(m) {
		out = append(out, fmt.Sprintf("%s=%v", key, m[key]))
	}
	return strings.Join(out, ",")
}

func (k *kubectl) logs() error {
	if len(k.words) == 0 {
		return errors.New("expected 'logs POD' or 'logs TYPE/NAME'")
	}
	name := k.words[0]
	resource, rest, typed := strings.Cut(name, "/")
	if !typed {
		resource, rest = resPods, name
	}
	o, err := k.one("get", resource, rest)
	if err != nil {
		return err
	}
	if o.kind() == kindDeployment {
		for _, p := range k.c.list(kindPod, o.ns()) {
			if selects(o.dict(fSpec, fSelector, fMatchLabels), p.dict(fMetadata, fLabels)) {
				o = p
			}
		}
	}
	script, crashes := k.c.script(o)
	switch st := items(o.dig(fStatus, "containerStatuses")); {
	case len(st) > 0 && st[0].str("state", "waiting", fReason) == "ImagePullBackOff":
		return failf("Error from server (BadRequest): container %q in pod %q is waiting to start: trying and failing to pull image", st[0].str(fName), o.name())
	case crashes && readyCount(o) == 0:
		k.printf("%s\n", script.Log)
	default:
		k.printf("listening on :8080\n")
	}
	return nil
}

func (k *kubectl) events() error {
	_, _ = fmt.Fprintf(k.Stderr, "No events found in %s namespace.\n", k.ns)
	return nil
}

func (k *kubectl) auth() error {
	if len(k.words) != 3 || k.words[0] != "can-i" {
		return failf("error: the lab's cluster has only \"kubectl auth can-i VERB RESOURCE\"")
	}
	kind, ns, err := k.kindOf(k.words[2])
	if err != nil {
		return err
	}
	if k.allowed(k.words[1], kind, ns, "") != nil {
		k.printf("no\n")
		return &codeError{code: 1}
	}
	k.printf("yes\n")
	return nil
}

// formatWide is the table with more columns.
const formatWide = "wide"

// simVersion is the Kubernetes release whose messages the simulation copies.
const simVersion = "v1.38.0"

func (k *kubectl) version() error {
	k.printf("Client Version: %s\nServer Version: %s\n", simVersion, simVersion)
	return nil
}

// raw answers the two paths that are asked for with "get --raw".
func (k *kubectl) raw(path string) error {
	node, isStats := strings.CutPrefix(path, "/api/v1/nodes/")
	node, ok := strings.CutSuffix(node, "/proxy/stats/summary")
	switch {
	case path == "/metrics":
		return nil
	case !isStats || !ok:
		return failf("Error from server (NotFound): the server could not find the requested resource")
	}
	pods := []any{}
	for _, p := range k.c.list(kindPod, "") {
		if p.str(fSpec, "nodeName") != node {
			continue
		}
		volumes := []any{}
		for _, v := range items(p.dig(fSpec, "volumes")) {
			claim := v.str("persistentVolumeClaim", "claimName")
			o := k.c.find(kindClaim, p.ns(), claim)
			if o == nil {
				continue
			}
			size, _ := strconv.ParseFloat(strings.TrimSuffix(o.str(fSpec, "resources", "requests", "storage"), "Gi"), 64)
			used := min(k.c.Used[p.ns()+"/"+claim], size)
			volumes = append(volumes, map[string]any{
				fName: v.str(fName), "usedBytes": int64(used * (1 << 30)), "availableBytes": int64((size - used) * (1 << 30)),
				"pvcRef": map[string]any{fName: claim, fNamespace: p.ns()},
			})
		}
		pods = append(pods, map[string]any{"podRef": map[string]any{fName: p.name(), fNamespace: p.ns()}, "volume": volumes})
	}
	b, err := json.Marshal(map[string]any{"node": map[string]any{"nodeName": node}, resPods: pods})
	if err != nil {
		return fmt.Errorf("cannot encode the answer: %w", err)
	}
	k.printf("%s\n", b)
	return nil
}
