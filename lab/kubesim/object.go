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
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Names of fields that the simulation reads or writes in many places.
const (
	fMetadata     = "metadata"
	fSpec         = "spec"
	fStatus       = "status"
	fAPIVersion   = "apiVersion"
	fKind         = "kind"
	fUID          = "uid"
	fConditions   = "conditions"
	fReason       = "reason"
	fStartedAt    = "startedAt"
	kindConfigMap = "ConfigMap"
	kindNode      = "Node"
	condTrue      = "True"
	fVersion      = "version"
	resPods       = "pods"
	groupApps     = "apps"
	condReady     = "Ready" // a condition of pods, and the status of a node
	none          = "<none>"

	fName        = "name"
	fNamespace   = "namespace"
	fLabels      = "labels"
	fAnnotations = "annotations"
	fTemplate    = "template"
	fContainers  = "containers"
	fImage       = "image"
	fReplicas    = "replicas"
	fSelector    = "selector"
	fMatchLabels = "matchLabels"
	fCreated     = "creationTimestamp"
	fManaged     = "managedFields"
	fGeneration  = "generation"
	fOwners      = "ownerReferences"
	fData        = "data"
	fStringData  = "stringData"
	fRestarts    = "restartCount"
)

// Kinds that the simulation treats in a special way.
const (
	kindPod        = "Pod"
	kindDeployment = "Deployment"
	kindReplicaSet = "ReplicaSet"
	kindService    = "Service"
	kindNamespace  = "Namespace"
	kindSecret     = "Secret"
	kindClaim      = "PersistentVolumeClaim"
	kindBudget     = "PodDisruptionBudget"
	kindSlice      = "EndpointSlice"
)

// object is a Kubernetes object as JSON has it: maps, lists, strings,
// float64 and bool.
type object map[string]any

func (o object) kind() string { return o.str(fKind) }
func (o object) name() string { return o.str(fMetadata, fName) }
func (o object) ns() string   { return o.str(fMetadata, fNamespace) }

// dig follows map keys into the object.
func (o object) dig(path ...string) any {
	var v any = map[string]any(o)
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

func (o object) str(path ...string) string {
	s, _ := o.dig(path...).(string)
	return s
}

func (o object) num(path ...string) int {
	n, _ := o.dig(path...).(float64)
	return int(n)
}

func (o object) dict(path ...string) map[string]any {
	m, _ := o.dig(path...).(map[string]any)
	return m
}

func (o object) time(path ...string) time.Time {
	t, _ := time.Parse(time.RFC3339, o.str(path...))
	return t
}

// put writes a value at path and creates the maps on the way.
func (o object) put(v any, path ...string) {
	m := map[string]any(o)
	for _, p := range path[:len(path)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	m[path[len(path)-1]] = v
}

// drop removes the value at path.
func (o object) drop(path ...string) {
	if m := o.dict(path[:len(path)-1]...); m != nil {
		delete(m, path[len(path)-1])
	}
}

// clone is a deep copy. What went into an object as Go values comes out as
// JSON values.
func (o object) clone() object {
	out, _ := normal(map[string]any(o)).(map[string]any)
	return out
}

// normal turns any value into what encoding/json would decode it to.
func normal(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

// items are the maps in a list.
func items(v any) []object {
	l, _ := v.([]any)
	out := make([]object, 0, len(l))
	for _, i := range l {
		if m, ok := i.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// podSpec is where an object keeps the pods it describes, if it does.
func (o object) podSpec() object {
	if o.kind() == kindPod {
		return o.dict(fSpec)
	}
	return o.dict(fSpec, fTemplate, fSpec)
}

// selects reports whether the labels satisfy every pair of a selector. An
// empty selector selects nothing.
func selects(selector, labels map[string]any) bool {
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return len(selector) > 0
}

// kindInfo is what the simulated API server knows about a kind.
type kindInfo struct {
	kind, resource, group, version string
	short                          []string
	cluster                        bool // not namespaced
}

func (k kindInfo) apiVersion() string { return strings.TrimPrefix(k.group+"/"+k.version, "/") }

// qualified is the resource the way errors name it: "deployments.apps".
func (k kindInfo) qualified() string { return strings.TrimSuffix(k.resource+"."+k.group, ".") }

// ref is an object the way kubectl prints it: "deployment.apps/web".
func (k kindInfo) ref(name string) string { return k.singular() + "/" + name }

func (k kindInfo) singular() string {
	return strings.TrimSuffix(strings.ToLower(k.kind)+"."+k.group, ".")
}

var kinds = []kindInfo{
	{kind: kindPod, resource: resPods, version: "v1", short: []string{"po"}},
	{kind: kindService, resource: "services", version: "v1", short: []string{"svc"}},
	{kind: kindConfigMap, resource: "configmaps", version: "v1", short: []string{"cm"}},
	{kind: kindSecret, resource: "secrets", version: "v1"},
	{kind: "Event", resource: "events", version: "v1", short: []string{"ev"}},
	{kind: kindClaim, resource: "persistentvolumeclaims", version: "v1", short: []string{"pvc"}},
	{kind: kindNode, resource: "nodes", version: "v1", short: []string{"no"}, cluster: true},
	{kind: kindNamespace, resource: "namespaces", version: "v1", short: []string{"ns"}, cluster: true},
	{kind: kindDeployment, resource: "deployments", group: groupApps, version: "v1", short: []string{"deploy"}},
	{kind: kindReplicaSet, resource: "replicasets", group: groupApps, version: "v1", short: []string{"rs"}},
	{kind: "StatefulSet", resource: "statefulsets", group: groupApps, version: "v1", short: []string{"sts"}},
	{kind: "DaemonSet", resource: "daemonsets", group: groupApps, version: "v1", short: []string{"ds"}},
	{kind: "Job", resource: "jobs", group: "batch", version: "v1"},
	{kind: "CronJob", resource: "cronjobs", group: "batch", version: "v1", short: []string{"cj"}},
	{kind: "HorizontalPodAutoscaler", resource: "horizontalpodautoscalers", group: "autoscaling", version: "v2", short: []string{"hpa"}},
	{kind: kindBudget, resource: "poddisruptionbudgets", group: "policy", version: "v1", short: []string{"pdb"}},
	{kind: "Ingress", resource: "ingresses", group: "networking.k8s.io", version: "v1", short: []string{"ing"}},
	{kind: kindSlice, resource: "endpointslices", group: "discovery.k8s.io", version: "v1"},
}

// findKind resolves what kubectl accepts as a resource: "po", "pods",
// "Deployment", "deployments.apps", "deployment.v1.apps".
func findKind(word string) (kindInfo, bool) {
	word, _, _ = strings.Cut(strings.ToLower(word), ".")
	for _, k := range kinds {
		if word == k.resource || word == strings.ToLower(k.kind) || slices.Contains(k.short, word) {
			return k, true
		}
	}
	return kindInfo{}, false
}

// readManifests reads the objects from the files kubectl -f was given.
func readManifests(paths []string, stdin io.Reader) ([]object, []string, error) {
	var out []object
	var from []string
	for _, p := range paths {
		files, err := manifestFiles(p)
		if err != nil {
			return nil, nil, err
		}
		for _, f := range files {
			b, err := readFile(f, stdin)
			if err != nil {
				return nil, nil, err
			}
			objects, err := decodeYAML(b)
			if err != nil {
				return nil, nil, fmt.Errorf("error parsing %s: %w", f, err)
			}
			for _, o := range objects {
				out, from = append(out, o), append(from, f)
			}
		}
	}
	return out, from, nil
}

func readFile(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("cannot read stdin: %w", err)
		}
		return b, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read a manifest: %w", err)
	}
	return b, nil
}

func manifestFiles(path string) ([]string, error) {
	if path == "-" {
		return []string{path}, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("the path %q does not exist", path)
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	var out []string
	for _, e := range entries {
		if ext := filepath.Ext(e.Name()); ext == ".yaml" || ext == ".yml" || ext == ".json" {
			out = append(out, filepath.Join(path, e.Name()))
		}
	}
	return out, nil
}

// decodeYAML reads every document of a YAML stream as an object.
func decodeYAML(b []byte) ([]object, error) {
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	var out []object
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if err == io.EOF { //nolint:errorlint // yaml returns io.EOF itself
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("error converting YAML to JSON: %w", err)
		}
		if o, _ := normal(doc).(map[string]any); len(o) > 0 {
			out = append(out, o)
		}
	}
}

// changed lists the fields that differ, two levels deep, in the form of
// managedFields: {"f:spec": {"f:replicas": {}}}.
func changed(old, obj object) map[string]any {
	out := map[string]any{}
	for _, top := range []string{fMetadata, fSpec, fData} {
		before, after := old.dict(top), obj.dict(top)
		keys := maps.Clone(before)
		if keys == nil {
			keys = map[string]any{}
		}
		maps.Copy(keys, after)
		fields := map[string]any{}
		for k := range keys {
			if (top != fMetadata || k == fLabels || k == fAnnotations) && !reflect.DeepEqual(before[k], after[k]) {
				fields["f:"+k] = map[string]any{}
			}
		}
		if len(fields) > 0 {
			out["f:"+top] = fields
		}
	}
	return out
}
