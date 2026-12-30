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
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	lastApplied   = "kubectl.kubernetes.io/last-applied-configuration"
	opCreate      = "CREATE"
	opUpdate      = "UPDATE"
	opDelete      = "DELETE"
	restartedAt   = "kubectl.kubernetes.io/restartedAt"
	subScale      = "scale"
	managerApply  = "kubectl-client-side-apply"
	managerCreate = "kubectl-create"
)

// change is one write on its way to the API server.
type change struct {
	op, manager, sub string
	old, obj         object
}

// write sends a change through admission and stores it. With --dry-run it
// goes as far as kubectl's own dry run would.
func (k *kubectl) write(ch change) error {
	subject := ch.obj
	if subject == nil {
		subject = ch.old
	}
	kind, ok := findKind(subject.kind())
	if !ok {
		return failf("error: resource mapping not found for name: %q: no matches for kind %q", subject.name(), subject.kind())
	}
	if err := k.allowed(strings.ToLower(ch.op), kind, subject.ns(), subject.name()); err != nil {
		return err
	}
	if k.dryRun() == "client" || k.dryRun() == set {
		return nil
	}
	if ch.op != opDelete {
		if err := k.valid(kind, ch); err != nil {
			return err
		}
		k.manage(ch)
	}
	k.admit(kind, ch)
	if k.dryRun() != "" {
		return nil
	}
	if ch.op == opDelete {
		k.c.remove(func(o object) bool {
			return o.kind() == ch.old.kind() && o.name() == ch.old.name() && o.ns() == ch.old.ns() ||
				ch.old.kind() == kindNamespace && o.ns() == ch.old.name()
		})
	} else {
		k.c.store(ch.obj)
	}
	k.c.settle(k.Now)
	return nil
}

// valid is the part of the API server's validation that a hand-edited
// manifest runs into most often.
func (k *kubectl) valid(kind kindInfo, ch change) error {
	o := ch.obj
	if o.name() == "" {
		return failf("error: resource name may not be empty")
	}
	if !kind.cluster && k.c.find(kindNamespace, "", o.ns()) == nil {
		return failf("Error from server (NotFound): namespaces %q not found", o.ns())
	}
	invalid := func(field, why string) error {
		return failf("The %s %q is invalid: %s: %s", o.kind(), o.name(), field, why)
	}
	spec := o.podSpec()
	if spec == nil {
		return nil
	}
	if len(items(spec[fContainers])) == 0 {
		return invalid("spec.template.spec.containers", "Required value")
	}
	for i, ctr := range items(spec[fContainers]) {
		if ctr.str(fName) == "" {
			return invalid(fmt.Sprintf("spec.containers[%d].name", i), "Required value")
		}
		if ctr.str(fImage) == "" {
			return invalid(fmt.Sprintf("spec.containers[%d].image", i), "Required value")
		}
	}
	if o.kind() != kindDeployment {
		return nil
	}
	selector := o.dict(fSpec, fSelector, fMatchLabels)
	if len(selector) == 0 {
		return invalid("spec.selector", "Required value")
	}
	if !selects(selector, o.dict(fSpec, fTemplate, fMetadata, fLabels)) {
		return invalid("spec.template.metadata.labels", "Invalid value: `selector` does not match template `labels`")
	}
	if ch.old != nil && !reflect.DeepEqual(selector, ch.old.dict(fSpec, fSelector, fMatchLabels)) {
		return invalid("spec.selector", "Invalid value: field is immutable")
	}
	return nil
}

// manage writes down who changed what, as the API server does.
func (k *kubectl) manage(ch change) {
	o := ch.obj
	k.c.birth(o, k.Now)
	fields := changed(ch.old, o)
	if len(fields) == 0 {
		return
	}
	if ch.old != nil && fields["f:"+fSpec] != nil {
		o.put(float64(ch.old.num(fMetadata, fGeneration)+1), fMetadata, fGeneration)
	}
	entry := map[string]any{
		"manager": ch.manager, "operation": "Update", fAPIVersion: o.str(fAPIVersion),
		"time": k.Now.UTC().Format(time.RFC3339), "fieldsType": "FieldsV1", "fieldsV1": fields,
	}
	if ch.sub != "" {
		entry["subresource"] = ch.sub
	}
	entries, _ := o.dig(fMetadata, fManaged).([]any)
	entries = slices.DeleteFunc(slices.Clone(entries), func(e any) bool {
		m, _ := e.(map[string]any)
		if m["manager"] != ch.manager {
			return false
		}
		// Within one manager the old fields stay owned next to the new ones.
		for top, sub := range object(m).dict("fieldsV1") {
			was, _ := sub.(map[string]any)
			if now, ok := fields[top].(map[string]any); ok {
				maps.Copy(now, was)
			} else {
				fields[top] = sub
			}
		}
		return true
	})
	o.put(append(entries, normal(entry)), fMetadata, fManaged)
}

// admit asks the webhook about a change and prints its warnings.
func (k *kubectl) admit(kind kindInfo, ch change) {
	hook := k.Webhook
	subject := ch.obj
	if subject == nil {
		subject = ch.old
	}
	ns := k.c.find(kindNamespace, "", subject.ns())
	if hook == nil || !k.c.Webhook || ns == nil || ns.str(fMetadata, fLabels, hook.Label) != hook.Value {
		return
	}
	resource := kind.resource
	if !slices.Contains(hook.Resources, resource) {
		return
	}
	review := map[string]any{fAPIVersion: "admission.k8s.io/v1", fKind: "AdmissionReview", "request": map[string]any{
		fUID: strconv.Itoa(k.c.next()), fKind: map[string]any{"group": kind.group, "version": kind.version, fKind: kind.kind},
		"resource":    map[string]any{"group": kind.group, "version": kind.version, "resource": resource},
		"subResource": ch.sub, fName: subject.name(), fNamespace: subject.ns(), "operation": ch.op,
		"userInfo": map[string]any{"username": k.flags.get("--as", "you"), "groups": []string{"system:authenticated"}},
		"object":   ch.obj, "oldObject": ch.old, "dryRun": k.dryRun() != "",
	}}
	b, err := json.Marshal(review)
	if err != nil {
		return
	}
	var answer object
	if json.Unmarshal(hook.Review(b), &answer) != nil {
		return // failurePolicy: Ignore
	}
	warnings, _ := answer.dig("response", "warnings").([]any)
	for _, w := range warnings {
		_, _ = fmt.Fprintf(k.Stderr, "Warning: %v\n", w)
	}
}

// manifests are the objects of -f, with the namespace filled in.
func (k *kubectl) manifests() ([]object, error) {
	files := k.flags["--filename"]
	if len(files) == 0 {
		return nil, errors.New("must specify one of -f and -k")
	}
	objects, from, err := readManifests(files, k.Stdin)
	if err != nil {
		return nil, err
	}
	for i, o := range objects {
		kind, ok := findKind(o.kind())
		if !ok || kind.apiVersion() != o.str(fAPIVersion) {
			return nil, failf("error: resource mapping not found for name: %q namespace: %q from %q: no matches for kind %q in version %q\n"+
				"ensure CRDs are installed first", o.name(), o.ns(), from[i], o.kind(), o.str(fAPIVersion))
		}
		if !kind.cluster && o.ns() == "" {
			o.put(k.ns, fMetadata, fNamespace)
		}
		if o.kind() == kindSecret {
			hideStrings(o)
		}
	}
	if len(objects) == 0 {
		return nil, errors.New("no objects passed to apply")
	}
	return objects, nil
}

func (k *kubectl) apply() error {
	objects, err := k.manifests()
	if err != nil {
		return err
	}
	var shown []object
	for _, o := range objects {
		kind, _ := findKind(o.kind())
		live := k.c.find(o.kind(), o.ns(), o.name())
		merged, said := k.merge(live, o)
		if said != "unchanged" {
			op := opUpdate
			if live == nil {
				op = opCreate
			}
			if err := k.write(change{op: op, manager: managerApply, old: live, obj: merged}); err != nil {
				return err
			}
		}
		if k.flags.get("--output", "") != "" {
			shown = append(shown, merged)
			continue
		}
		k.printf("%s %s\n", kind.ref(o.name()), k.done(said))
	}
	if len(shown) > 0 {
		return k.print(shown)
	}
	return nil
}

// merge is what "kubectl apply" makes of the live object and the manifest,
// and whether that changes anything.
func (k *kubectl) merge(live, manifest object) (object, string) {
	raw, _ := json.Marshal(manifest)
	out := manifest.clone()
	out.put(string(raw), fMetadata, fAnnotations, lastApplied)
	if live == nil {
		return out, "created"
	}
	var last object
	_ = json.Unmarshal([]byte(live.str(fMetadata, fAnnotations, lastApplied)), &last)
	for _, field := range []string{fLabels, fAnnotations} {
		merged := map[string]any{}
		for key, v := range live.dict(fMetadata, field) {
			if last.dict(fMetadata, field)[key] == nil {
				merged[key] = v // somebody else's
			}
		}
		maps.Copy(merged, out.dict(fMetadata, field))
		if len(merged) > 0 {
			out.put(merged, fMetadata, field)
		}
	}
	for _, field := range []string{fUID, fCreated, fGeneration, fManaged, fOwners} {
		if v := live.dig(fMetadata, field); v != nil {
			out.put(v, fMetadata, field)
		}
	}
	if out.dig(fSpec, fReplicas) == nil && live.dig(fSpec, fReplicas) != nil {
		out.put(live.dig(fSpec, fReplicas), fSpec, fReplicas)
	}
	if status := live[fStatus]; status != nil {
		out[fStatus] = status
	}
	before, after := live.clone(), out.clone()
	before.drop(fMetadata, fAnnotations, lastApplied)
	after.drop(fMetadata, fAnnotations, lastApplied)
	if len(changed(before, after)) == 0 {
		return out, "unchanged"
	}
	return out, "configured"
}

func hideStrings(o object) {
	for key, v := range o.dict(fStringData) {
		b, _ := json.Marshal([]byte(fmt.Sprint(v))) // base64, as the API server stores it
		o.put(strings.Trim(string(b), `"`), fData, key)
	}
	delete(o, fStringData)
}

func (k *kubectl) create() error {
	var objects []object
	var err error
	switch {
	case len(k.words) == 0:
		objects, err = k.manifests()
	case len(k.words) == 2 && (k.words[0] == fNamespace || k.words[0] == "ns"):
		objects = []object{{fAPIVersion: "v1", fKind: kindNamespace, fMetadata: map[string]any{fName: k.words[1]}}}
	default:
		return failf("error: the lab's cluster has no %q; write a manifest and use apply", "kubectl create "+k.words[0])
	}
	if err != nil {
		return err
	}
	for _, o := range objects {
		kind, _ := findKind(o.kind())
		if k.c.find(o.kind(), o.ns(), o.name()) != nil {
			return failf("Error from server (AlreadyExists): %s %q already exists", kind.qualified(), o.name())
		}
		if err := k.write(change{op: opCreate, manager: managerCreate, obj: o}); err != nil {
			return err
		}
		k.printf("%s %s\n", kind.ref(o.name()), k.done("created"))
	}
	return nil
}

func (k *kubectl) del() error {
	targets, err := k.doomed()
	if err != nil {
		return err
	}
	for _, o := range targets {
		kind, _ := findKind(o.kind())
		if err := k.write(change{op: opDelete, old: o}); err != nil {
			return err
		}
		from := ""
		if !kind.cluster {
			from = " from " + o.ns() + " namespace"
		}
		k.printf("%s %q %s%s\n", kind.singular(), o.name(), k.done("deleted"), from)
	}
	return nil
}

// doomed are the objects that a delete command names.
func (k *kubectl) doomed() ([]object, error) {
	if len(k.flags["--filename"]) == 0 {
		if len(k.words) == 1 && !strings.Contains(k.words[0], "/") && !k.flags.on("--all") && k.flags.get("--selector", "") == "" {
			return nil, errors.New("resource(s) were provided, but no name was specified")
		}
		found, _, err := k.targets("delete")
		return found, err
	}
	objects, err := k.manifests()
	if err != nil {
		return nil, err
	}
	for i, o := range objects {
		if objects[i] = k.c.find(o.kind(), o.ns(), o.name()); objects[i] == nil {
			kind, _ := findKind(o.kind())
			return nil, notFound(kind, o.name())
		}
	}
	return objects, nil
}

func notFound(kind kindInfo, name string) error {
	return failf("Error from server (NotFound): %s %q not found", kind.qualified(), name)
}

// edit changes the targets of a command one by one.
func (k *kubectl) edit(manager, sub, said string, targets []object, do func(object) error) error {
	for _, live := range targets {
		kind, _ := findKind(live.kind())
		if err := k.allowed("patch", kind, live.ns(), live.name()); err != nil {
			return err
		}
		o := live.clone()
		if err := do(o); err != nil {
			return err
		}
		if err := k.write(change{op: opUpdate, manager: manager, sub: sub, old: live.clone(), obj: o}); err != nil {
			return err
		}
		k.printf("%s %s\n", kind.ref(o.name()), k.done(said))
	}
	return nil
}

func (k *kubectl) scale() error {
	n, err := strconv.Atoi(k.flags.get("--replicas", ""))
	if err != nil || n < 0 {
		return errors.New("the --replicas=COUNT flag is required, and COUNT must be greater than or equal to 0")
	}
	targets, _, err := k.targets("patch")
	if err != nil {
		return err
	}
	return k.edit("kubectl", subScale, "scaled", targets, func(o object) error {
		if o.dig(fSpec, fReplicas) == nil {
			return failf("error: %s %q cannot be scaled", strings.ToLower(o.kind()), o.name())
		}
		o.put(float64(n), fSpec, fReplicas)
		return nil
	})
}

// set is "kubectl set image".
func (k *kubectl) set() error {
	if len(k.words) < 3 || k.words[0] != fImage {
		return failf("error: the lab's cluster has only \"kubectl set image TYPE/NAME CONTAINER=IMAGE\"")
	}
	var pairs []string
	words := k.words[1:]
	for len(words) > 0 && strings.Contains(words[len(words)-1], "=") {
		pairs, words = append(pairs, words[len(words)-1]), words[:len(words)-1]
	}
	k.words = words
	targets, _, err := k.targets("patch")
	if err != nil {
		return err
	}
	return k.edit("kubectl-set", "", "image updated", targets, func(o object) error {
		for _, pair := range pairs {
			name, image, _ := strings.Cut(pair, "=")
			found := false
			for _, ctr := range items(o.podSpec()[fContainers]) {
				if ctr.str(fName) == name || name == "*" {
					ctr[fImage], found = image, true
				}
			}
			if !found {
				return failf("error: unable to find container named %q", name)
			}
		}
		return nil
	})
}

func (k *kubectl) rollout() error {
	if len(k.words) < 2 {
		return errors.New("rollout needs status or restart, and one resource")
	}
	what := k.words[0]
	k.words = k.words[1:]
	targets, _, err := k.targets("get")
	if err != nil {
		return err
	}
	switch what {
	case "restart":
		return k.edit("kubectl-rollout", "", "restarted", targets, func(o object) error {
			o.put(k.Now.UTC().Format(time.RFC3339), fSpec, fTemplate, fMetadata, fAnnotations, restartedAt)
			return nil
		})
	case "status":
		for _, d := range targets {
			want, updated := d.num(fSpec, fReplicas), d.num(fStatus, "updatedReplicas")
			if d.num(fStatus, "readyReplicas") < want || d.num(fStatus, fReplicas) > want {
				k.printf("Waiting for deployment %q rollout to finish: %d out of %d new replicas have been updated...\n", d.name(), updated, want)
				return errors.New("timed out waiting for the condition")
			}
			k.printf("deployment %q successfully rolled out\n", d.name())
		}
		return nil
	}
	return failf("error: the lab's cluster has no %q", "kubectl rollout "+what)
}

func (k *kubectl) label() error    { return k.mark("kubectl-label", fLabels, "labeled") }
func (k *kubectl) annotate() error { return k.mark("kubectl-annotate", fAnnotations, "annotated") }

// mark sets and removes labels or annotations: KEY=VALUE and KEY-.
func (k *kubectl) mark(manager, field, said string) error {
	var marks, words []string
	for i, w := range k.words {
		if i > 0 && (strings.Contains(w, "=") || strings.HasSuffix(w, "-")) {
			marks = append(marks, w)
		} else {
			words = append(words, w)
		}
	}
	if len(marks) == 0 {
		return failf("error: at least one %s update is required", strings.TrimSuffix(field, "s"))
	}
	k.words = words
	targets, _, err := k.targets("patch")
	if err != nil {
		return err
	}
	return k.edit(manager, "", said, targets, func(o object) error {
		for _, m := range marks {
			key, value, set := strings.Cut(m, "=")
			if !set {
				o.drop(fMetadata, field, strings.TrimSuffix(key, "-"))
				continue
			}
			if was := o.dict(fMetadata, field)[key]; was != nil && was != value && !k.flags.on("--overwrite") {
				return failf("error: '%s' already has a value (%v), and --overwrite is false", key, was)
			}
			o.put(value, fMetadata, field, key)
		}
		return nil
	})
}
