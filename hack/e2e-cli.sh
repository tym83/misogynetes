#!/usr/bin/env bash
# End-to-end test of misogynectl itself on throwaway kind clusters: every
# command runs in a real pty (script(1)) and in a pipe, against a real API
# server and the real kubectl.
#
#   BIN=/path/to/misogynectl PROD=kind-a STAGING=kind-b hack/e2e-cli.sh
#
# PROD and STAGING are kubeconfig contexts of clusters nobody cares about.
# With NODE=<container name of PROD's node> a volume on it is filled up. With
# CERTS=1 STAGING's API server certificate has to end within 30 days and it
# has to serve a deprecated API version: hack/kind-staging.yaml says how.
set -uo pipefail

BIN=${BIN:?path to misogynectl}
PROD=${PROD:?context}
STAGING=${STAGING:?second context}
NS=misogynetes-cli-e2e
work=$(mktemp -d)
cp "${KUBECONFIG:-$HOME/.kube/config}" "$work/config"
export KUBECONFIG=$work/config XDG_CACHE_HOME=$work/cache HOME=$work
# Her watcher has tests of its own; here it would only talk over the others.
export MISOGYNETES_WATCH=off MISOGYNETES_DAY=3 TZ=UTC
state=$work/cache/misogynetes/state.json
failures=0

cleanup() {
  for c in "$PROD" "$STAGING"; do kubectl --context "$c" delete namespace "$NS" --wait=false >/dev/null 2>&1; done
  kubectl --context "$PROD" delete pv misogynetes-e2e >/dev/null 2>&1
  rm -rf "$work"
}
trap cleanup EXIT

pass() { echo "PASS: $*"; }
fail() { echo "FAIL: $*"; failures=$((failures + 1)); }
has() { if [[ $out == *"$2"* ]]; then pass "$1"; else fail "$1: no '$2'"; fi; }
hasnt() { if [[ $out != *"$2"* ]]; then pass "$1"; else fail "$1: '$2'"; fi; }
exits() { if [[ $code -eq $2 ]]; then pass "$1: exit $2"; else fail "$1: exit $code, want $2"; fi; }

# pty runs misogynectl at a real terminal: $out is all of it, $code its exit
# code.
pty() {
  local cmd
  cmd=$(printf '%q ' "$BIN" "$@")
  script -qec "$cmd" "$work/typescript" </dev/null >"$work/out" 2>&1
  code=$?
  out=$(tr -d '\r' <"$work/out" | sed 's/\x1b\[[0-9;]*m//g')
  printf '$ misogynectl %s\n%s\n(exit %s)\n' "$*" "$out" "$code" | sed 's/^/    /'
}
# willing is pty until she lets kubectl run: on an ordinary day she has a
# whim now and then, with exit 1 and nothing run.
willing() {
  local seed
  for seed in $(seq 40); do
    MISOGYNETES_SEED=$seed pty "$@"
    case $out in
    *"Not now."* | *"I don't feel like"* | *"Ask me nicely."* | *"say good morning first"* | *"Do what you want."*) ;;
    *) return ;;
    esac
  done
  fail "she never ran: $*"
}
# same checks that in a pipe she is kubectl, byte for byte, and quiet.
same() {
  local a b ca cb
  a=$("$BIN" "$@" 2>"$work/ea"); ca=$?
  b=$(kubectl "$@" 2>"$work/eb"); cb=$?
  if [[ $a == "$b" && $ca -eq $cb ]] && cmp -s "$work/ea" "$work/eb"; then
    pass "pipe is plain kubectl: $* (exit $ca)"
  else
    fail "pipe differs: $*"
    diff <(echo "$a"; cat "$work/ea") <(echo "$b"; cat "$work/eb")
  fi
}
prod() { kubectl --context "$PROD" -n "$NS" "$@"; }

echo "== setup"
kubectl version --context "$PROD"
for c in "$PROD" "$STAGING"; do kubectl --context "$c" create namespace "$NS" || exit 1; done
kubectl config set-context "$PROD" --namespace "$NS" >/dev/null
kubectl config set-context "$STAGING" --namespace "$NS" >/dev/null
kubectl config use-context "$PROD" >/dev/null
prod apply -f - <<Y || exit 1
apiVersion: apps/v1
kind: Deployment
metadata: {name: web}
spec:
  replicas: 3
  selector: {matchLabels: {app: web}}
  template:
    metadata: {labels: {app: web}}
    spec:
      terminationGracePeriodSeconds: 1
      containers:
        - name: web
          image: busybox:1.36
          command: [sh, -c, "touch /tmp/ok; sleep 36000"]
          readinessProbe: {exec: {command: [cat, /tmp/ok]}, initialDelaySeconds: 3, periodSeconds: 1}
          resources: {limits: {memory: 16Mi}}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: sloppy}
spec:
  selector: {matchLabels: {app: sloppy}}
  template:
    metadata: {labels: {app: sloppy}}
    spec:
      terminationGracePeriodSeconds: 1
      containers: [{name: sloppy, image: "busybox:latest", imagePullPolicy: IfNotPresent, command: [sleep, "36000"], env: [{name: PASSWORD, value: hunter2}]}]
---
apiVersion: v1
kind: Pod
metadata: {name: stray}
spec:
  terminationGracePeriodSeconds: 1
  containers: [{name: stray, image: "busybox:1.36", command: [sleep, "36000"]}]
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: waiting}
spec: {accessModes: [ReadWriteOnce], storageClassName: nobody, resources: {requests: {storage: 1Mi}}}
Y
prod rollout status deployment/web --timeout=3m && prod rollout status deployment/sloppy --timeout=3m || exit 1
pty about; has "about" "punishment for them"; has "about names gift" "gift, remember, forgive-me"

echo "== gift"
pty gift; has "gift 1" "I don't need anything."; exits "gift 1" 0
pty gift; has "gift 2" "No, really. Nothing."
pty gift
has "gift: the list" "What I've been living without"
has "gift: a loose workload" "deployment/sloppy in $NS: no memory limit, no readiness probe, image busybox:latest, one replica and no PodDisruptionBudget"
has "gift: a bare pod" "pod/stray in $NS: no owner"
has "gift: a waiting claim" "persistentvolumeclaim/waiting in $NS: Pending for"
hasnt "gift: nothing about a tidy deployment" "deployment/web"
hasnt "gift: no environment values" "hunter2"
hasnt "gift: every check was made" "could not check"
hasnt "gift: no addresses" "127.0.0.1"
exits "gift 3" 0
# Every command she suggests works as it is.
while IFS= read -r look; do
  if bash -c "$look" >/dev/null 2>&1; then pass "suggested command works: $look"; else fail "suggested command fails: $look"; fi
done < <(sed -n 's/^ *→ //p' <<<"$out")
same gift
if [[ -n ${NODE:-} ]]; then
  # A local volume on a tiny tmpfs, 90% full.
  docker exec "$NODE" sh -c 'mkdir -p /mnt/misogynetes-e2e && { mountpoint -q /mnt/misogynetes-e2e || mount -t tmpfs -o size=20m tmpfs /mnt/misogynetes-e2e; } && head -c 18M /dev/zero > /mnt/misogynetes-e2e/fill'
  kubectl --context "$PROD" apply -f - <<Y
apiVersion: v1
kind: PersistentVolume
metadata: {name: misogynetes-e2e}
spec:
  capacity: {storage: 20Mi}
  accessModes: [ReadWriteOnce]
  storageClassName: misogynetes-e2e
  local: {path: /mnt/misogynetes-e2e}
  nodeAffinity: {required: {nodeSelectorTerms: [{matchExpressions: [{key: kubernetes.io/hostname, operator: In, values: [$NODE]}]}]}}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata: {name: full, namespace: $NS}
spec: {accessModes: [ReadWriteOnce], storageClassName: misogynetes-e2e, resources: {requests: {storage: 10Mi}}}
---
apiVersion: v1
kind: Pod
metadata: {name: hoarder, namespace: $NS}
spec:
  terminationGracePeriodSeconds: 1
  containers: [{name: h, image: "busybox:1.36", command: [sleep, "36000"], volumeMounts: [{name: d, mountPath: /d}]}]
  volumes: [{name: d, persistentVolumeClaim: {claimName: full}}]
Y
  prod wait --for=condition=Ready pod/hoarder --timeout=2m
  for _ in $(seq 40); do # the kubelet measures volumes once a minute
    [[ $(kubectl --context "$PROD" get --raw "/api/v1/nodes/$NODE/proxy/stats/summary") == *'"name": "full"'* ]] && break
    sleep 5
  done
  for _ in 1 2 3; do pty gift; done
  has "gift: a volume nearly full" "persistentvolumeclaim/full in $NS: 90% full"
  docker exec "$NODE" umount -l /mnt/misogynetes-e2e
fi
if [[ ${CERTS:-} == 1 ]]; then
  kubectl --context "$STAGING" get --raw /apis/flowcontrol.apiserver.k8s.io/v1beta3/flowschemas >/dev/null 2>&1
  for _ in 1 2 3; do pty gift --context "$STAGING"; done
  has "gift: the API server's certificate" "the API server: its certificate ends"
  has "gift: a deprecated API version" "flowschemas/flowcontrol.apiserver.k8s.io/v1beta3: somebody still asks for it, and Kubernetes 1.32 removes it"
  while IFS= read -r look; do
    if [[ -n $(bash -c "$look" 2>/dev/null) ]]; then pass "suggested command works: $look"; else fail "suggested command fails: $look"; fi
  done < <(sed -n 's/^ *→ //p' <<<"$out")
fi

echo "== who is she"
willing get pods
willing --context "$STAGING" get pods
has "switch: names the other one" "you are in $STAGING now; your last command went to $PROD"
willing --context "$PROD" create configmap note --from-literal=k=v
has "switch: before a change" "careful: this \`create\` is for $PROD; your last command went to $STAGING"
has "switch: the change ran" "configmap/note created"
willing get pods
hasnt "switch: once is enough" "careful:"
hasnt "switch: no addresses" "127.0.0.1"
same get configmap note -o name

echo "== she remembers"
willing delete configmap note --dry-run=client
willing delete configmap note
has "delete: kubectl's own words" 'configmap "note" deleted'
prod create configmap note --from-literal=k=v
willing delete configmap note
has "delete again: she brings it up" "configmap/note ($PROD)"
has "delete again: with the time" "today at"
MISOGYNETES_NOW=$(date -u -d '+1 year' +%Y-%m-%dT%H:%M:%SZ) willing get pods
has "a year later" "A year ago today you deleted configmap/note"
prod run stuck --image=busybox:1.36 --restart=Never -- sleep 36000
willing delete pod stuck --force --grace-period=0
has "force delete: kubectl's own words" "force deleted"
pty remember
has "remember: a forced delete" "pod/stuck ($PROD)"
if [[ $(grep -c "configmap/note" <<<"$out") -eq 2 ]]; then pass "remember: both, and no dry run"; else fail "remember: not two"; fi
pty forgive-me
has "forgive-me" "3 deletions erased"
if grep -q -e '"deletions"' -e '"name": "note"' "$state"; then fail "forgive-me: still in $state"; else pass "forgive-me: gone from the state file"; fi
pty remember
has "remember after forgive-me" "There's nothing to remember."

echo "== five minutes"
willing rollout restart deployment/web
has "restart: kubectl's own words" "deployment.apps/web restarted"
has "restart: her words and the numbers" "I'm almost ready. Five minutes. 💄 (deployment/web: 3 of 3 replicas ready,"
willing rollout status deployment/web
has "status: kubectl's own words" 'deployment "web" successfully rolled out'
has "status: she is ready when it is" "(deployment/web: 3 of 3 replicas ready, 3 of 3 on the new version,"
has "status: counted from the restart" "since the restart"
prod patch deployment web -p '{"spec":{"template":{"spec":{"containers":[{"name":"web","command":["sleep","36000"]}]}}}}'
willing rollout status deployment/web --timeout=8s
has "status that times out" "Don't rush me."
hasnt "status that times out: not ready" "Ready."
exits "status that times out" 1
has "status that times out: kubectl's error is not hidden" "timed out waiting for the condition"
prod rollout undo deployment/web
prod rollout status deployment/web --timeout=2m
same rollout status deployment/web
same rollout status deployment/nope

echo "== what a rollout replaces is not brought up"
prod create deployment crash --image=busybox:1.36 -- sh -c 'exit 1'
for _ in $(seq 60); do [[ $(prod get pods -l app=crash) == *CrashLoopBackOff* ]] && break; sleep 2; done
old=$(prod get pods -l app=crash -o jsonpath='{.items[0].metadata.name}')
willing get pods
has "a crash loop" "pod/$old"
prod patch deployment crash --type=json -p '[{"op":"replace","path":"/spec/template/spec/containers/0/command","value":["sleep","36000"]}]'
prod rollout status deployment/crash --timeout=2m
prod wait --for=delete "pod/$old" --timeout=1m
willing get pods
willing get ns
hasnt "a replaced pod is not named" "$old"

echo "== off, and pipes"
before=$(md5sum <"$state")
same get pods -o name
same get pods nope
MISOGYNETES=off pty get pods nope
has "off: kubectl's own error" "NotFound"
hasnt "off: not a word of hers" "fine"
if [[ $(md5sum <"$state") == "$before" ]]; then pass "off and pipes leave her memory alone"; else fail "off or a pipe changed her memory"; fi
if grep -q -e hunter2 -e 127.0.0.1 "$state"; then fail "an address or a value in $state"; else pass "no address and no value in the state file"; fi

if [[ $failures -gt 0 ]]; then echo "$failures check(s) failed"; exit 1; fi
echo "all checks passed"
