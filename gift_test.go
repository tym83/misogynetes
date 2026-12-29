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
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestForegroundCall(t *testing.T) {
	for args, want := range map[string]bool{
		"--context prod get pods -o json -A":                                             true,
		"--context prod --kubeconfig k --request-timeout 5s get deployments web -o json": true,
		"--context prod get --raw /metrics":                                              true,
		"--context prod get --raw /api/v1/nodes/n-1/proxy/stats/summary":                 true,
		"get pods -o json":                         false,
		"--context prod get secrets -o json":       false,
		"--context prod get configmaps":            false,
		"--context prod get pods,secrets":          false,
		"--context prod get --raw /api/v1/secrets": false,
		"--context prod get --raw /api/v1/nodes/n-1/proxy/stats/summary/../../../secrets": false,
		"--context prod get --raw /api/v1/nodes/../proxy/stats/summary":                   false,
		"--context prod get --raw /metrics pods":                                          false,
		"--context prod delete pods web":                                                  false,
		"--context prod get pods --watch":                                                 false,
		"--context prod get pods --server=https://other":                                  false,
		"--context prod get pods -o":                                                      false,
	} {
		if got := foregroundCall(strings.Fields(args)); got != want {
			t.Errorf("foregroundCall(%s) = %v", args, got)
		}
	}
}

func TestAskThreeTimes(t *testing.T) {
	c := cluster(3)
	for i := range 2 {
		if said, ready := c.AskGift(); ready || said[0] != giftAnswers[i] {
			t.Fatalf("ask %d: %q %v", i, said, ready)
		}
	}
	// Not told (she could not look): the next ask is still the third.
	for range 2 {
		if _, ready := c.AskGift(); !ready {
			t.Fatal("no list on the third ask")
		}
	}
	c.giftTold()
	if said, ready := c.AskGift(); ready || said[0] != giftAnswers[0] {
		t.Errorf("after the list: %q %v", said, ready)
	}
	c.Now = c.Now.Add(giftPatience)
	if said, _ := c.AskGift(); said[0] != giftAnswers[0] {
		t.Errorf("an hour later: %q", said)
	}
}

func TestGiftHint(t *testing.T) {
	at := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, time.Local) }
	c := cluster(3)
	for _, tc := range []struct {
		now  time.Time
		want string
	}{
		{at(12, 19, 9), ""},
		{at(12, 29, 9), "New Year is in 3 days"},
		{at(12, 29, 23), ""}, // once a day
		{at(12, 30, 0), "New Year is in 2 days"},
		{at(12, 31, 9), "New Year is tomorrow"},
		{at(1, 1, 9), "Happy New Year"},
		{at(1, 8, 9), ""},
	} {
		c.Now = tc.now
		if got := c.giftHint(); !strings.Contains(got, tc.want) || (tc.want == "") != (got == "") {
			t.Errorf("%v: %q, want %q", tc.now, got, tc.want)
		}
	}
	c.Now = at(12, 29, 9)
	c.giftTold()
	c.Now = at(12, 30, 9)
	if got := c.giftHint(); got != "" {
		t.Errorf("hinting after you asked: %q", got)
	}
}

// messyCluster is a namespace with one of everything she could want.
var messyCluster = map[string]string{
	"deployments": `{"items":[
 {"metadata":{"name":"web","namespace":"shop"},"spec":{"replicas":1,"template":{"metadata":{"labels":{"app":"web"}},"spec":{"containers":[
   {"name":"web","image":"nginx:latest","env":[{"name":"PASSWORD","value":"hunter2"}]},
   {"name":"log","image":"busybox:1.36","resources":{"limits":{"memory":"1Mi"}},"readinessProbe":{}}]}}}},
 {"metadata":{"name":"guarded","namespace":"shop"},"spec":{"template":{"metadata":{"labels":{"app":"guarded"}},"spec":{"containers":[
   {"name":"g","image":"localhost:5000/g:v1","resources":{"limits":{"memory":"1Mi"}},"readinessProbe":{}}]}}}},
 {"metadata":{"name":"alone","namespace":"shop"},"spec":{"replicas":1,"template":{"metadata":{"labels":{"app":"alone"}},"spec":{"resources":{"limits":{"memory":"1Gi"}},"containers":[
   {"name":"a","image":"a@sha256:abc","readinessProbe":{}}]}}}},
 {"metadata":{"name":"off","namespace":"shop"},"spec":{"replicas":0,"template":{"spec":{"containers":[{"name":"o","image":"o"}]}}}},
 {"metadata":{"name":"coredns","namespace":"kube-system"},"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"c","image":"c"}]}}}}]}`,
	"statefulsets": `{"items":[]}`,
	"daemonsets":   `{"items":[{"metadata":{"name":"agent","namespace":"shop"},"spec":{"template":{"spec":{"containers":[{"name":"a","image":"registry:5000/agent","resources":{"limits":{"memory":"1Mi"}},"readinessProbe":{}}]}}}}]}`,
	"poddisruptionbudgets": `{"items":[{"metadata":{"name":"g","namespace":"shop"},"spec":{"selector":{"matchExpressions":[{"key":"app","operator":"In","values":["guarded"]}]}}},
 {"metadata":{"name":"elsewhere","namespace":"blog"},"spec":{"selector":{}}}]}`,
	"pods": `{"items":[
 {"metadata":{"name":"debug","namespace":"shop"},"spec":{"nodeName":"n-1","containers":[{"name":"d","image":"busybox"}],"volumes":[{"persistentVolumeClaim":{"claimName":"data"}}]},"status":{"phase":"Running"}},
 {"metadata":{"name":"done","namespace":"shop"},"spec":{"containers":[{"name":"d","image":"busybox"}]},"status":{"phase":"Succeeded"}},
 {"metadata":{"name":"web-1","namespace":"shop","ownerReferences":[{"kind":"ReplicaSet"}]},"spec":{"nodeName":"n-1","containers":[{"name":"d","image":"busybox"}]},"status":{"phase":"Running"}}]}`,
	"persistentvolumeclaims": `{"items":[
 {"metadata":{"name":"data","namespace":"shop"},"status":{"phase":"Bound"}},
 {"metadata":{"name":"wait","namespace":"shop","creationTimestamp":"2026-09-24T13:00:00Z"},"status":{"phase":"Pending"}}]}`,
	"certificates.cert-manager.io": `{"items":[
 {"metadata":{"name":"fine","namespace":"shop"},"status":{"notAfter":"2026-10-24T00:00:00Z","renewalTime":"2026-10-01T00:00:00Z","conditions":[{"type":"Ready","status":"True"}]}},
 {"metadata":{"name":"stuck","namespace":"shop"},"status":{"conditions":[{"type":"Ready","status":"False"}]}},
 {"metadata":{"name":"late","namespace":"shop"},"status":{"notAfter":"2026-09-26T12:00:00Z","renewalTime":"2026-09-20T12:00:00Z","conditions":[{"type":"Ready","status":"True"}]}}]}`,
	"/metrics": `# TYPE apiserver_requested_deprecated_apis gauge
apiserver_requested_deprecated_apis{group="",removed_release="",resource="endpoints",subresource="",version="v1"} 1
apiserver_requested_deprecated_apis{group="flowcontrol.apiserver.k8s.io",removed_release="1.32",resource="flowschemas",subresource="",version="v1beta3"} 1
`,
	"/api/v1/nodes/n-1/proxy/stats/summary": `{"pods":[{"volume":[{"name":"tmp","usedBytes":99,"availableBytes":1},{"usedBytes":91,"availableBytes":9,"pvcRef":{"name":"data","namespace":"shop"}}]}]}`,
}

func giftOf(t *testing.T, answers, fail map[string]string) GiftList {
	t.Helper()
	return GiftList{
		Context: "prod", Namespace: "shop", Now: t0, Endpoint: endpoint{server: "https://10.9.8.7:6443"},
		Dial: func(endpoint) (time.Time, error) { return t0.Add(20*24*time.Hour + time.Hour), nil },
		Run: func(args []string) (string, string, int) {
			if !foregroundCall(args) || args[1] != "prod" {
				t.Errorf("call %q", args)
			}
			what := flagValue(args, "--raw")
			if what == "" {
				what = Words(args)[1]
			}
			if e, ok := fail[what]; ok {
				return "", e, 1
			}
			return answers[what], "", 0
		},
	}
}

func TestTheList(t *testing.T) {
	g := giftOf(t, messyCluster, nil)
	g.Namespace, g.All = "", true
	w := g.Collect()
	var got strings.Builder
	for _, x := range w.Wants {
		fmt.Fprintf(&got, "%s: %s\n", display(x.Object), x.Why)
		if !strings.Contains(x.Look, "--context prod") {
			t.Errorf("no context in %q", x.Look)
		}
	}
	want := `persistentvolumeclaim/wait in shop: Pending for ` + span(t0.Sub(time.Date(2026, 9, 24, 13, 0, 0, 0, time.UTC))) + `
persistentvolumeclaim/data in shop: 91% full
apiserver/cluster: its certificate ends ` + day(t0.Add(20*24*time.Hour+time.Hour)) + `, in 20 days
certificate/stuck in shop: not ready
certificate/late in shop: due for renewal since ` + day(time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)) + `, ends ` + day(time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)) + `
flowschemas/flowcontrol.apiserver.k8s.io/v1beta3: somebody still asks for it, and Kubernetes 1.32 removes it
deployment/web in shop: no memory limit on web, no readiness probe on web, image nginx:latest, one replica and no PodDisruptionBudget
deployment/alone in shop: one replica and no PodDisruptionBudget
daemonset/agent in shop: image registry:5000/agent with no tag, so latest
pod/debug in shop: no owner, so nobody brings it back, no memory limit, image busybox with no tag, so latest
`
	if got.String() != want {
		t.Errorf("got\n%s\nwant\n%s", got.String(), want)
	}
	said := strings.Join(w.Lines(), "\n")
	for _, never := range []string{"10.9.8.7", "hunter2"} {
		if strings.Contains(said, never) {
			t.Errorf("%s in the list: %s", never, said)
		}
	}
	if !strings.Contains(said, "→ kubectl --context prod -n shop describe deployment web") || len(w.Unread) != 0 {
		t.Errorf("list: %s", said)
	}
}

func TestTheListIsHonestAboutWhatSheCouldNotSee(t *testing.T) {
	forbidden := `Error from server (Forbidden): is forbidden`
	calm := map[string]string{}
	for k := range messyCluster {
		calm[k] = `{"items":[]}`
	}
	calm["/metrics"] = ""
	g := giftOf(t, calm, map[string]string{"certificates.cert-manager.io": `error: the server doesn't have a resource type "certificates"`})
	g.Dial = func(endpoint) (time.Time, error) { return t0.Add(certSoon), nil }
	if got := g.Collect().Lines(); len(got) != 1 || got[0] != giftNothing {
		t.Errorf("nothing to want: %q", got)
	}

	g = giftOf(t, messyCluster, map[string]string{"poddisruptionbudgets": forbidden, "/metrics": forbidden, "/api/v1/nodes/n-1/proxy/stats/summary": forbidden})
	g.Dial = func(endpoint) (time.Time, error) { return time.Time{}, errors.New("behind a proxy") }
	said := strings.Join(g.Collect().Lines(), "\n")
	if strings.Contains(said, "no PodDisruptionBudget") {
		t.Errorf("claims there is no budget without having looked: %s", said)
	}
	for _, want := range []string{"could not check", "poddisruptionbudgets (forbidden)", "deprecated API versions (forbidden)", "volume usage on node n-1 (forbidden)", "the API server's certificate (no direct connection)"} {
		if !strings.Contains(said, want) {
			t.Errorf("without %q: %s", want, said)
		}
	}

	all := map[string]string{}
	for k := range messyCluster {
		all[k] = "Unable to connect to the server: dial tcp 10.9.8.7:6443: connection refused"
	}
	w := giftOf(t, nil, all).Collect()
	if got := w.Lines(); w.APIError == "" || len(got) != 1 || got[0] != "(no list: the API server is unreachable)" {
		t.Errorf("unreachable: %q", got)
	}
}

func TestLoose(t *testing.T) {
	for image, want := range map[string]bool{
		"nginx": true, "nginx:latest": true, "nginx:1.27": false,
		"host:5000/a": true, "host:5000/a:1": false, "a@sha256:x": false, "a:latest@sha256:x": false, "": false,
	} {
		if got := loose(image); got != want {
			t.Errorf("loose(%q) = %v", image, got)
		}
	}
}

func TestServingCertEnd(t *testing.T) {
	s := httptest.NewTLSServer(nil)
	defer s.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	for name, e := range map[string]endpoint{
		"the kubeconfig's CA":      {server: s.URL, ca: ca},
		"told not to verify":       {server: s.URL, insecure: true},
		"with another server name": {server: s.URL, ca: ca, serverName: "example.com"},
	} {
		if end, err := servingCertEnd(e); err != nil || !end.Equal(s.Certificate().NotAfter) {
			t.Errorf("%s: %v %v", name, end, err)
		}
	}
	untrusted := new(tls.CertificateVerificationError)
	if _, err := servingCertEnd(endpoint{server: s.URL}); !errors.As(err, &untrusted) {
		t.Errorf("trusted a certificate nobody vouches for: %v", err)
	}
	if _, err := servingCertEnd(endpoint{server: s.URL, proxy: "http://p:1"}); err == nil {
		t.Error("went around the proxy")
	}
}

func TestGiftFlags(t *testing.T) {
	if ns, all, bad := giftFlags([]string{"-n", "shop", "--context=prod", "--kubeconfig", "x"}); ns != "shop" || all || bad != "" {
		t.Errorf("%q %v %q", ns, all, bad)
	}
	if _, all, bad := giftFlags([]string{"-A"}); !all || bad != "" {
		t.Errorf("%v %q", all, bad)
	}
	for _, args := range [][]string{{"-n"}, {"card"}, {"--as=x"}, {"-n", "a b"}} {
		if _, _, bad := giftFlags(args); bad == "" {
			t.Errorf("%q accepted", args)
		}
	}
}

func TestGiftEndToEnd(t *testing.T) {
	s := newSandbox(t, "echo \"$*\" >> \"$0.log\"\n[ -z \"$FAIL\" ] || { echo 'Unable to connect to the server: EOF' >&2; exit 1; }\ncase \"$*\" in *raw*) ;; *) echo '{\"items\":[]}' ;; esac\n")
	env := []string{"MISOGYNETES=always", "KUBECONFIG=" + s.kubeconfig("prod", "prod")}
	for i := range 2 {
		if out, said, code := s.run(env, "gift"); out != "" || code != 0 || !strings.Contains(said, giftAnswers[i]) {
			t.Fatalf("ask %d: %q %q %d", i, out, said, code)
		}
	}
	if s.kubectlRan() {
		t.Fatal("she looked before the third time")
	}
	if _, said, code := s.run(append(env, "FAIL=1"), "gift"); code != 1 || !strings.Contains(said, "no list: the API server is unreachable") {
		t.Errorf("unreachable: %d %q", code, said)
	}
	if _, said, code := s.run(env, "gift"); code != 0 || !strings.Contains(said, giftNothing) {
		t.Errorf("third: %d %q", code, said)
	}
	for _, call := range s.kubectlCalls() {
		if !foregroundCall(strings.Fields(call)) {
			t.Errorf("call %q", call)
		}
	}
	if _, said, code := s.run(env, "gift", "card"); code != 1 || !strings.Contains(said, "misogynectl: gift takes") {
		t.Errorf("a word she does not know: %d %q", code, said)
	}
	// In a pipe "gift" is kubectl's business.
	if out, _, _ := s.run(append(env, "MISOGYNETES="), "gift"); !strings.Contains(out, "items") {
		t.Errorf("pipe: %q", out)
	}
}

// An expired certificate fails the handshake, and she still says when it
// ended.
func TestExpiredServingCert(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ended := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: ended.Add(-time.Hour), NotAfter: ended,
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(nil)
	s.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.StartTLS()
	defer s.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if end, err := servingCertEnd(endpoint{server: s.URL, ca: ca}); err != nil || !end.Equal(ended) {
		t.Errorf("%v %v, want %v", end, err, ended)
	}
}
