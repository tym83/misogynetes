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
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// "I don't need anything." Ask her what she wants for New Year and she
// needs nothing; ask again, really nothing; ask a third time and there is a
// list, and every line of it is something her cluster has been doing
// without: limits, probes, a second replica, a volume with room in it. She
// reads the cluster only for the third answer.

const (
	// giftPatience is how soon you have to ask again.
	giftPatience = time.Hour
	// giftEnough is how long after the list she drops no more hints.
	giftEnough = 20 * 24 * time.Hour
	// maxGiftRows is how much of the list she says out loud.
	maxGiftRows = 25
	// volumeFull is how full a claim is worth mentioning, in percent.
	volumeFull = 80
	// certSoon is how close a certificate's end is worth mentioning.
	certSoon = 30 * 24 * time.Hour
	// maxStatsNodes is how many nodes she asks about volumes.
	maxStatsNodes = 20
	// maxGiftOutput is how much of one call's output she reads.
	maxGiftOutput = 64 << 20
	dialTimeout   = 5 * time.Second
)

// Gift is how far the asking has got.
type Gift struct {
	Asked   int        `json:"asked,omitempty"`
	AskedAt *time.Time `json:"askedAt,omitempty"`
	ToldAt  *time.Time `json:"toldAt,omitempty"` // when you got the list
	HintAt  *time.Time `json:"hintAt,omitempty"` // when she last hinted
}

// AskGift is you, asking what she wants. It returns what she says, and
// whether it is time for the real list.
func (c *Cluster) AskGift() ([]string, bool) {
	g := &c.State.Gift
	if g.AskedAt == nil || !c.recent(*g.AskedAt, giftPatience) {
		g.Asked = 0
	}
	g.AskedAt = c.nowPtr()
	if g.Asked < len(giftAnswers) {
		g.Asked++
		return []string{giftAnswers[g.Asked-1]}, false
	}
	return nil, true
}

// giftTold remembers that you got the list.
func (c *Cluster) giftTold() {
	c.State.Gift.Asked, c.State.Gift.AskedAt = 0, nil
	c.State.Gift.ToldAt = c.nowPtr()
}

// giftHint is her bringing it up herself: around New Year, once a day, and
// not after you have asked.
func (c *Cluster) giftHint() string {
	now := c.Now.Local()
	g := &c.State.Gift
	if c.today(g.HintAt) || (g.ToldAt != nil && c.recent(*g.ToldAt, giftEnough)) {
		return ""
	}
	var line string
	switch {
	case now.Month() == time.December && now.Day() == 31:
		line = giftTomorrow
	case now.Month() == time.December && now.Day() >= 20:
		line = fmt.Sprintf(giftInDays, 32-now.Day())
	case now.Month() == time.January && now.Day() <= 7:
		line = giftAfter
	default:
		return ""
	}
	g.HintAt = c.nowPtr()
	return line
}

// Want is one line of the list: what, what it is missing, where to look.
type Want struct {
	Object string
	Why    string
	Look   string
}

// Wishes is the list, and what she could not check.
type Wishes struct {
	Wants    []Want
	Unread   []string // "volume usage (forbidden)"
	APIError string   // nothing could be read at all
}

// GiftList reads the cluster for the list.
type GiftList struct {
	Context    string
	Kubeconfig string // as typed, or ""
	Namespace  string // as typed, or "" for the context's own
	All        bool
	Endpoint   endpoint
	Now        time.Time
	Run        func(args []string) (stdout, stderr string, code int)
	// Dial returns when the certificate the API server presents ends.
	Dial func(endpoint) (time.Time, error)
}

// foregroundResources are what she reads when you ask her something: for
// the list and for a rollout. Never secrets, never configmaps.
var foregroundResources = map[string]bool{
	pods: true, deployments: true, statefulsets: true, daemonsets: true,
	"poddisruptionbudgets": true, "persistentvolumeclaims": true, "certificates.cert-manager.io": true,
}

// rawFlag asks the API server for a path as it is.
const rawFlag = "--raw"

// foregroundFlags are the flags with a value she uses in those calls.
var foregroundFlags = map[string]bool{flagKubeconfig: true, flagTimeout: true, "-n": true, "-o": true, rawFlag: true}

var statsPath = regexp.MustCompile(`^/api/v1/nodes/[a-z0-9]([a-z0-9.-]*[a-z0-9])?/proxy/stats/summary$`)

// foregroundCall is the guard on every call she makes because you asked:
// "get" of one of foregroundResources, or of the API server's metrics or a
// kubelet's volume statistics, pinned to an explicit context. Every flag is
// accounted for; anything else is never run.
func foregroundCall(args []string) bool {
	if len(args) < 4 || args[0] != flagContext || args[1] == "" {
		return false
	}
	words, raw, ok := foregroundWords(args[2:])
	if !ok || len(words) == 0 || words[0] != verbGet {
		return false
	}
	if raw != "" {
		return len(words) == 1 && (raw == "/metrics" || statsPath.MatchString(raw))
	}
	return (len(words) == 2 || len(words) == 3) && foregroundResources[words[1]]
}

// foregroundWords are the words of such a call and the path after "--raw".
// It is not ok with a flag she never uses or one without its value.
func foregroundWords(args []string) (words []string, raw string, ok bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case foregroundFlags[a]:
			i++
			if i >= len(args) || args[i] == "" {
				return nil, "", false
			}
			if a == rawFlag {
				raw = args[i]
			}
		case a == "-A":
		case strings.HasPrefix(a, "-"):
			return nil, "", false
		default:
			words = append(words, a)
		}
	}
	return words, raw, true
}

// --- what she reads; anything not named here is not decoded ---

type metaLite struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	Labels            map[string]string `json:"labels"`
	CreationTimestamp time.Time         `json:"creationTimestamp"`
	OwnerReferences   []struct{}        `json:"ownerReferences"`
}

type resourcesLite struct {
	Limits map[string]json.RawMessage `json:"limits"`
}

type containerLite struct {
	Name           string        `json:"name"`
	Image          string        `json:"image"`
	Resources      resourcesLite `json:"resources"`
	ReadinessProbe *struct{}     `json:"readinessProbe"`
}

type podSpecLite struct {
	NodeName       string          `json:"nodeName"`
	Resources      resourcesLite   `json:"resources"`
	Containers     []containerLite `json:"containers"`
	InitContainers []containerLite `json:"initContainers"`
	Volumes        []struct {
		PersistentVolumeClaim *struct{} `json:"persistentVolumeClaim"`
	} `json:"volumes"`
}

type podLite struct {
	Metadata metaLite    `json:"metadata"`
	Spec     podSpecLite `json:"spec"`
	Status   struct {
		Phase string `json:"phase"`
	} `json:"status"`
}

type workloadLite struct {
	Metadata metaLite `json:"metadata"`
	Spec     struct {
		Replicas *int `json:"replicas"`
		Template struct {
			Metadata metaLite    `json:"metadata"`
			Spec     podSpecLite `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
}

type pdbLite struct {
	Metadata metaLite `json:"metadata"`
	Spec     struct {
		Selector *selectorLite `json:"selector"`
	} `json:"spec"`
}

type selectorLite struct {
	MatchLabels      map[string]string `json:"matchLabels"`
	MatchExpressions []struct {
		Key      string   `json:"key"`
		Operator string   `json:"operator"`
		Values   []string `json:"values"`
	} `json:"matchExpressions"`
}

type claimLite struct {
	Metadata metaLite `json:"metadata"`
	Status   struct {
		Phase string `json:"phase"`
	} `json:"status"`
}

type certificateLite struct {
	Metadata metaLite `json:"metadata"`
	Status   struct {
		NotAfter    *time.Time `json:"notAfter"`
		RenewalTime *time.Time `json:"renewalTime"`
		Conditions  []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
		} `json:"conditions"`
	} `json:"status"`
}

type list[T any] struct {
	Items []T `json:"items"`
}

// matches reports a selector that selects these labels. As in policy/v1, no
// selector selects nothing and an empty one selects everything.
func (s *selectorLite) matches(labels map[string]string) bool {
	if s == nil {
		return false
	}
	for k, v := range s.MatchLabels {
		if got, ok := labels[k]; !ok || got != v {
			return false
		}
	}
	for _, e := range s.MatchExpressions {
		got, ok := labels[e.Key]
		in := false
		for _, v := range e.Values {
			in = in || (ok && v == got)
		}
		switch e.Operator {
		case "In":
			ok = in
		case "NotIn":
			ok = !in
		case "Exists":
		case "DoesNotExist":
			ok = !ok
		default:
			ok = false
		}
		if !ok {
			return false
		}
	}
	return true
}

// systemNamespaces belong to the cluster itself. With -A she leaves them
// out; name one with -n to hear about it.
var systemNamespaces = map[string]bool{"kube-system": true, "kube-public": true, "kube-node-lease": true}

// findings is everything one list is made from.
type findings struct {
	mu     sync.Mutex
	wishes Wishes
	pods   []podLite
	loads  map[string][]workloadLite // by kind
	pdbs   []pdbLite
	pdbsOK bool
	claims []claimLite
	certs  []certificateLite
	ok     int
}

// notRead records a check she could not make, and why, in one word.
func (r *findings) notRead(what, stderr string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reason := "kubectl failed"
	switch e := apiError(stderr); {
	case e != "":
		reason = "the API server is " + e
		if r.wishes.APIError == "" {
			r.wishes.APIError = reason
		}
	case strings.Contains(stderr, "(Forbidden)"):
		reason = "forbidden"
	}
	r.wishes.Unread = append(r.wishes.Unread, what+" ("+reason+")")
}

func (g GiftList) call(what ...string) (string, string, int) {
	args := []string{flagContext, g.Context}
	if g.Kubeconfig != "" {
		args = append(args, flagKubeconfig, g.Kubeconfig)
	}
	args = append(append(args, flagTimeout, "15s", verbGet), what...)
	return g.Run(args)
}

// items lists one resource in the namespaces you asked about.
func items[T any](g GiftList, r *findings, resource string) ([]T, bool) {
	what := []string{resource, "-o", "json"}
	switch {
	case g.All:
		what = append(what, "-A")
	case g.Namespace != "":
		what = append(what, "-n", g.Namespace)
	}
	out, errOut, code := g.call(what...)
	if code != 0 && strings.Contains(errOut, "doesn't have a resource type") {
		return nil, true // not installed, so there is nothing of it
	}
	var l list[T]
	if code != 0 || json.Unmarshal([]byte(out), &l) != nil {
		r.notRead(resource, errOut)
		return nil, false
	}
	r.mu.Lock()
	r.ok++
	r.mu.Unlock()
	return l.Items, true
}

// skip leaves out the system namespaces when you asked about all of them.
func (g GiftList) skip(m metaLite) bool { return g.All && systemNamespaces[m.Namespace] }

// Collect reads the cluster and makes the list.
func (g GiftList) Collect() Wishes {
	r := &findings{loads: map[string][]workloadLite{}}
	var deprecated, serving []Want
	var deploys, stateful, daemons []workloadLite
	parallel(
		func() { r.pods, _ = items[podLite](g, r, pods) },
		func() { deploys, _ = items[workloadLite](g, r, deployments) },
		func() { stateful, _ = items[workloadLite](g, r, statefulsets) },
		func() { daemons, _ = items[workloadLite](g, r, daemonsets) },
		func() { r.pdbs, r.pdbsOK = items[pdbLite](g, r, "poddisruptionbudgets") },
		func() { r.claims, _ = items[claimLite](g, r, "persistentvolumeclaims") },
		func() { r.certs, _ = items[certificateLite](g, r, "certificates.cert-manager.io") },
		func() { deprecated = g.deprecatedAPIs(r) },
		func() { serving = g.servingCertificate(r) },
	)
	if r.ok == 0 {
		if r.wishes.APIError == "" {
			r.wishes.APIError = "nothing could be read in this context"
		}
		return Wishes{APIError: r.wishes.APIError}
	}
	r.loads[deployment], r.loads[statefulset], r.loads[daemonset] = deploys, stateful, daemons

	w := &r.wishes
	w.Wants = append(w.Wants, g.volumes(r)...)
	w.Wants = append(w.Wants, serving...)
	w.Wants = append(w.Wants, g.certificates(r)...)
	w.Wants = append(w.Wants, deprecated...)
	for _, kind := range []string{deployment, statefulset, daemonset} {
		for _, l := range r.loads[kind] {
			w.Wants = append(w.Wants, g.workload(r, kind, l)...)
		}
	}
	for _, p := range r.pods {
		w.Wants = append(w.Wants, g.barePod(p)...)
	}
	return *w
}

func parallel(fs ...func()) {
	var wg sync.WaitGroup
	for _, f := range fs {
		wg.Go(f)
	}
	wg.Wait()
}

// kubectl is the start of a command to look with: the same context, always.
func (g GiftList) kubectl(ns string) string {
	cmd := kubectlName
	if g.Kubeconfig != "" {
		cmd += " --kubeconfig " + shellQuote(g.Kubeconfig)
	}
	cmd += " --context " + shellQuote(g.Context)
	if ns != "" {
		cmd += " -n " + ns
	}
	return cmd
}

// want is a line about one object. A name Kubernetes would not allow, or
// one that looks like a credential, gets none.
func (g GiftList) want(kind string, m metaLite, why, look string) []Want {
	o := objectOf(m.Namespace, kind, m.Name)
	if o == "" {
		return nil
	}
	if look == "" {
		look = g.kubectl(m.Namespace) + " " + verbDescribe + " " + kind + " " + m.Name
	}
	return []Want{{Object: o, Why: why, Look: look}}
}

// workload is what a Deployment, StatefulSet or DaemonSet does without.
func (g GiftList) workload(r *findings, kind string, l workloadLite) []Want {
	replicas := 1
	if l.Spec.Replicas != nil {
		replicas = *l.Spec.Replicas
	}
	if g.skip(l.Metadata) || (kind != daemonset && replicas == 0) {
		return nil
	}
	spec := l.Spec.Template.Spec
	why := missingLimits(spec)
	var unprobed []string
	for _, c := range spec.Containers {
		if c.ReadinessProbe == nil {
			unprobed = append(unprobed, c.Name)
		}
	}
	if len(unprobed) > 0 {
		why = append(why, "no readiness probe"+ofContainers(unprobed, len(spec.Containers)))
	}
	why = append(why, looseImages(spec)...)
	rest := len(why)
	if kind != daemonset && replicas == 1 && r.pdbsOK && !budgeted(r.pdbs, l) {
		why = append(why, "one replica and no PodDisruptionBudget")
	}
	if len(why) == 0 {
		return nil
	}
	look := ""
	if rest == 0 {
		look = g.kubectl(l.Metadata.Namespace) + " " + verbGet + " " + kind + "s,poddisruptionbudgets"
	}
	return g.want(kind, l.Metadata, strings.Join(why, ", "), look)
}

func budgeted(pdbs []pdbLite, l workloadLite) bool {
	for _, p := range pdbs {
		if p.Metadata.Namespace == l.Metadata.Namespace && p.Spec.Selector.matches(l.Spec.Template.Metadata.Labels) {
			return true
		}
	}
	return false
}

// missingLimits are the containers without a memory limit, unless the pod
// as a whole has one.
func missingLimits(spec podSpecLite) []string {
	if _, ok := spec.Resources.Limits["memory"]; ok {
		return nil
	}
	var names []string
	for _, c := range spec.Containers {
		if _, ok := c.Resources.Limits["memory"]; !ok {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return []string{"no memory limit" + ofContainers(names, len(spec.Containers))}
}

// ofContainers names the containers, when it is not all there is.
func ofContainers(names []string, of int) string {
	if of <= 1 || len(names) == of {
		return ""
	}
	return " on " + strings.Join(names, " and ")
}

var plainImage = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]{0,255}$`)

// looseImages are the images that may be another one tomorrow.
func looseImages(spec podSpecLite) []string {
	var why []string
	seen := map[string]bool{}
	for _, c := range append(append([]containerLite(nil), spec.Containers...), spec.InitContainers...) {
		if !loose(c.Image) || !plainImage.MatchString(c.Image) || seen[c.Image] {
			continue
		}
		seen[c.Image] = true
		if strings.HasSuffix(c.Image, ":latest") {
			why = append(why, "image "+c.Image)
		} else {
			why = append(why, "image "+c.Image+" with no tag, so latest")
		}
	}
	return why
}

// loose reports an image with the tag "latest", or none, and no digest.
func loose(image string) bool {
	if image == "" || strings.Contains(image, "@") {
		return false
	}
	name := image[strings.LastIndex(image, "/")+1:]
	_, tag, ok := strings.Cut(name, ":")
	return !ok || tag == "latest"
}

// barePod is a pod nobody would bring back.
func (g GiftList) barePod(p podLite) []Want {
	if g.skip(p.Metadata) || len(p.Metadata.OwnerReferences) > 0 || (p.Status.Phase != "Running" && p.Status.Phase != phasePending) {
		return nil
	}
	why := append([]string{"no owner, so nobody brings it back"}, missingLimits(p.Spec)...)
	why = append(why, looseImages(p.Spec)...)
	return g.want("pod", p.Metadata, strings.Join(why, ", "), "")
}

// volumes are the claims that wait, and the ones that are nearly full.
func (g GiftList) volumes(r *findings) []Want {
	var wants []Want
	for _, c := range r.claims {
		if g.skip(c.Metadata) {
			continue
		}
		switch c.Status.Phase {
		case phasePending:
			wants = append(wants, g.want("persistentvolumeclaim", c.Metadata, "Pending for "+span(g.Now.Sub(c.Metadata.CreationTimestamp)), "")...)
		case "Lost":
			wants = append(wants, g.want("persistentvolumeclaim", c.Metadata, "Lost: its volume is gone", "")...)
		}
	}
	return append(wants, g.fullVolumes(r)...)
}

// statsSummary is the volume part of a kubelet's /stats/summary.
type statsSummary struct {
	Pods []struct {
		Volume []volumeStats `json:"volume"`
	} `json:"pods"`
}

type volumeStats struct {
	UsedBytes      *uint64 `json:"usedBytes"`
	AvailableBytes *uint64 `json:"availableBytes"`
	PVCRef         *struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	} `json:"pvcRef"`
}

// full is how full a claim's volume is, in percent. It is not known for a
// volume without a claim or without numbers.
func (v volumeStats) full() (percent uint64, known bool) {
	if v.PVCRef == nil || v.UsedBytes == nil || v.AvailableBytes == nil || *v.UsedBytes+*v.AvailableBytes == 0 {
		return 0, false
	}
	return *v.UsedBytes * 100 / (*v.UsedBytes + *v.AvailableBytes), true
}

// fullVolumes asks the kubelets of the pods with claims how full those are.
func (g GiftList) fullVolumes(r *findings) []Want {
	mine := map[string]metaLite{}
	for _, c := range r.claims {
		if !g.skip(c.Metadata) {
			mine[c.Metadata.Namespace+"/"+c.Metadata.Name] = c.Metadata
		}
	}
	nodes := g.claimNodes(r.pods)
	if over := len(nodes) - maxStatsNodes; over > 0 {
		nodes = nodes[:maxStatsNodes]
		r.wishes.Unread = append(r.wishes.Unread, fmt.Sprintf("volume usage on %s (too many)", plural(over, "more node")))
	}
	found := make([][]Want, len(nodes))
	failed := make([]string, len(nodes))
	slots := make(chan struct{}, 4)
	asks := make([]func(), len(nodes))
	for i, node := range nodes {
		asks[i] = func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			found[i], failed[i] = g.fullOnNode(node, mine)
		}
	}
	parallel(asks...)
	var wants []Want
	seen := map[string]bool{} // a shared claim is mounted more than once
	for i, node := range nodes {
		if failed[i] != "" {
			r.notRead("volume usage on node "+node, failed[i])
		}
		for _, w := range found[i] {
			if !seen[w.Object] {
				seen[w.Object] = true
				wants = append(wants, w)
			}
		}
	}
	return wants
}

// claimNodes are the nodes of the pods that mount a claim.
func (g GiftList) claimNodes(pods []podLite) []string {
	nodes := map[string]bool{}
	for _, p := range pods {
		if p.Spec.NodeName == "" || g.skip(p.Metadata) {
			continue
		}
		for _, v := range p.Spec.Volumes {
			if v.PersistentVolumeClaim != nil {
				nodes[p.Spec.NodeName] = true
			}
		}
	}
	return sortedKeys(nodes)
}

// fullOnNode are the claims of mine that are nearly full on one node, or
// what kubectl said when they could not be read.
func (g GiftList) fullOnNode(node string, mine map[string]metaLite) (wants []Want, failed string) {
	path := "/api/v1/nodes/" + node + "/proxy/stats/summary"
	out, errOut, code := g.call(rawFlag, path)
	var s statsSummary
	if code != 0 || json.Unmarshal([]byte(out), &s) != nil {
		return nil, errOut + " "
	}
	look := g.kubectl("") + " " + verbGet + " " + rawFlag + " " + path
	for _, p := range s.Pods {
		for _, v := range p.Volume {
			percent, known := v.full()
			if !known || percent < volumeFull {
				continue
			}
			if m, ok := mine[v.PVCRef.Namespace+"/"+v.PVCRef.Name]; ok {
				wants = append(wants, g.want("persistentvolumeclaim", m, fmt.Sprintf("%d%% full", percent), look)...)
			}
		}
	}
	return wants, ""
}

// certificates are the cert-manager Certificates that are not all right.
// The secrets they are stored in are never read.
func (g GiftList) certificates(r *findings) []Want {
	var wants []Want
	for _, c := range r.certs {
		if g.skip(c.Metadata) {
			continue
		}
		ready := false
		for _, cond := range c.Status.Conditions {
			ready = ready || (cond.Type == conditionReady && cond.Status == "True")
		}
		var why string
		switch s := c.Status; {
		case s.NotAfter != nil && !g.Now.Before(*s.NotAfter):
			why = "expired " + day(*s.NotAfter)
		case !ready:
			why = "not ready"
		case s.NotAfter != nil && s.RenewalTime != nil && g.Now.Sub(*s.RenewalTime) > time.Hour:
			why = fmt.Sprintf("due for renewal since %s, ends %s", day(*s.RenewalTime), day(*s.NotAfter))
		default:
			continue
		}
		wants = append(wants, g.want("certificate", c.Metadata, why, "")...)
	}
	return wants
}

func day(t time.Time) string { return t.Local().Format("January 2, 2006") }

// lookAtServing shows when the API server's certificate ends without her
// having to say the server's address.
const lookAtServing = `openssl s_client -connect "$(%s config view --minify -o jsonpath='{.clusters[0].cluster.server}' | cut -d/ -f3)" </dev/null 2>/dev/null | openssl x509 -noout -enddate`

// servingCertificate looks at the certificate the API server presents to
// anyone who connects. No request and no credentials are sent.
func (g GiftList) servingCertificate(r *findings) []Want {
	if g.Dial == nil || !strings.HasPrefix(g.Endpoint.server, "https://") {
		return nil
	}
	ends, err := g.Dial(g.Endpoint)
	if err != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		// Not the error itself: it has the address in it.
		reason := "no direct connection"
		if untrusted := new(tls.CertificateVerificationError); errors.As(err, &untrusted) {
			reason = "not trusted by the kubeconfig"
		}
		r.wishes.Unread = append(r.wishes.Unread, "the API server's certificate ("+reason+")")
		return nil
	}
	left := ends.Sub(g.Now)
	if left >= certSoon {
		return nil
	}
	why := fmt.Sprintf("its certificate ends %s, in %s", day(ends), span(left))
	if left <= 0 {
		why = "its certificate expired " + day(ends)
	}
	return []Want{{Object: apiserver, Why: why, Look: fmt.Sprintf(lookAtServing, g.kubectl(""))}}
}

var (
	errProxied       = errors.New("behind a proxy")
	errNoCertificate = errors.New("no certificate")
)

// servingCertEnd connects, looks at the certificate and hangs up: no request
// and no credentials are sent. The certificate is verified the way kubectl
// would, with the CA of the kubeconfig.
func servingCertEnd(e endpoint) (time.Time, error) {
	u, err := url.Parse(e.server)
	if err != nil {
		return time.Time{}, fmt.Errorf("server address: %w", err)
	}
	if p, err := http.ProxyFromEnvironment(&http.Request{URL: u}); e.proxy != "" || p != nil || err != nil {
		return time.Time{}, errProxied
	}
	config := &tls.Config{ServerName: e.serverName, MinVersion: tls.VersionTLS12}
	if config.ServerName == "" {
		config.ServerName = u.Hostname()
	}
	if len(e.ca) > 0 {
		config.RootCAs = x509.NewCertPool()
		config.RootCAs.AppendCertsFromPEM(e.ca)
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return time.Time{}, fmt.Errorf("connect: %w", err)
	}
	defer func() { _ = raw.Close() }()
	conn := tls.Client(raw, config)
	certs, err := e.presented(conn.HandshakeContext(ctx), conn.ConnectionState)
	if err != nil {
		return time.Time{}, err
	}
	if len(certs) == 0 {
		return time.Time{}, errNoCertificate
	}
	return certs[0].NotAfter, nil
}

// presented are the certificates the server showed. A handshake that failed
// because the certificate has expired still has them, and that is the case
// she most wants to tell you about. So does one the kubeconfig itself says
// not to verify. Any other certificate that does not verify tells nothing.
func (e endpoint) presented(handshake error, state func() tls.ConnectionState) ([]*x509.Certificate, error) {
	if handshake == nil {
		return state().PeerCertificates, nil
	}
	untrusted := new(tls.CertificateVerificationError)
	if errors.As(handshake, &untrusted) {
		var invalid x509.CertificateInvalidError
		if e.insecure || (errors.As(handshake, &invalid) && invalid.Reason == x509.Expired) {
			return untrusted.UnverifiedCertificates, nil
		}
	}
	return nil, fmt.Errorf("handshake: %w", handshake)
}

var (
	deprecatedMetric = regexp.MustCompile(`(?m)^apiserver_requested_deprecated_apis\{([^}]*)\} 1$`)
	metricLabel      = regexp.MustCompile(`([a-z_]+)="([A-Za-z0-9./_-]*)"`)
)

// deprecatedAPIs are the API versions something has asked this API server
// for since it started and that a coming release removes. Deprecated
// versions nobody plans to remove (v1 Endpoints, which the cluster's own
// controllers still write) are left out.
func (g GiftList) deprecatedAPIs(r *findings) []Want {
	out, errOut, code := g.call(rawFlag, "/metrics")
	if code != 0 {
		r.notRead("deprecated API versions", errOut)
		return nil
	}
	var wants []Want
	for _, m := range deprecatedMetric.FindAllStringSubmatch(out, -1) {
		l := map[string]string{}
		for _, kv := range metricLabel.FindAllStringSubmatch(m[1], -1) {
			l[kv[1]] = kv[2]
		}
		if l["removed_release"] == "" || l["resource"] == "" || l["subresource"] != "" {
			continue
		}
		version := strings.TrimPrefix(l["group"]+"/"+l["version"], "/")
		wants = append(wants, Want{
			Object: "/" + l["resource"] + "/" + version,
			Why:    "somebody still asks for it, and Kubernetes " + l["removed_release"] + " removes it",
			Look:   g.kubectl("") + " get --raw /metrics | grep apiserver_requested_deprecated_apis",
		})
	}
	return wants
}

// span is a duration in its largest unit: "12 minutes", "3 days".
func span(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return plural(int(d/(24*time.Hour)), "day")
	case d >= time.Hour:
		return plural(int(d/time.Hour), "hour")
	case d >= time.Minute:
		return plural(int(d/time.Minute), "minute")
	}
	return plural(max(int(d/time.Second), 0), "second")
}

// Lines is the list the way she says it.
func (w Wishes) Lines() []string {
	if w.APIError != "" {
		return []string{fmt.Sprintf(giftUnreadable, w.APIError)}
	}
	var lines []string
	switch {
	case len(w.Wants) == 0 && len(w.Unread) == 0:
		return []string{giftNothing}
	case len(w.Wants) == 0:
		lines = append(lines, giftNothingSeen)
	default:
		lines = append(lines, giftHead)
		for i, x := range w.Wants {
			if i == maxGiftRows {
				lines = append(lines, "  • …"+strings.TrimSpace(fmt.Sprintf(andOthers, len(w.Wants)-i))+giftNarrow)
				break
			}
			name := display(x.Object)
			if x.Object == apiserver {
				name = "the API server"
			}
			lines = append(lines, "  • "+name+": "+x.Why, "      → "+x.Look)
		}
		lines = append(lines, giftTail)
	}
	if len(w.Unread) > 0 {
		lines = append(lines, "(could not check: "+strings.Join(w.Unread, "; ")+")")
	}
	return lines
}

// giftFlags reads what "gift" understands: -n, -A, --context, --kubeconfig.
// It returns the first word it does not, so a typo is not ignored.
func giftFlags(args []string) (ns string, all bool, unknown string) {
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "-A", "--all-namespaces":
			all = !hasValue || value == "true"
		case "-n", flagNamespace, flagContext, flagKubeconfig:
			if !hasValue {
				if len(args) == 0 {
					return "", false, strconv.Quote(name) + " needs a value"
				}
				value, args = args[0], args[1:]
			}
			if name == "-n" || name == flagNamespace {
				ns = value
			}
		default:
			return "", false, "gift takes -n, -A, --context and --kubeconfig, not " + strconv.Quote(arg)
		}
	}
	if ns != "" && !safeName.MatchString(ns) {
		return "", false, strconv.Quote(ns) + " is not a namespace"
	}
	return ns, all, ""
}
