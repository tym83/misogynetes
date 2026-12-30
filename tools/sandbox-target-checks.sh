# shellcheck shell=bash disable=SC2154
# What sandbox-e2e.sh checks in the target cluster. This file is sourced by it
# and uses its functions, and its variables name and work.

sandbox_ns=catalog-shop

# in_ms: how long a command takes, in milliseconds.
in_ms() {
  local start
  start=$(date +%s%3N)
  "$@" > /dev/null || return 1
  echo $(($(date +%s%3N) - start))
}

change() { t -n $sandbox_ns create configmap "x-$RANDOM" --from-literal=a=b; }

# shares: does a change come back with a warning? A dry run is not counted
# against the one warning in five minutes.
shares() {
  t -n $sandbox_ns create configmap seen --from-literal=a=b --dry-run=server > "$work/talk" 2>&1 || true
  grep -q '^Warning: ' "$work/talk"
}

refuses() {
  ! t -n $sandbox_ns create configmap seen --from-literal=a=b --dry-run=server > "$work/talk" 2>&1 \
    && grep -q 'enforce.misogynetes.dev' "$work/talk"
}

# soon: try something for up to 40 seconds. She reads a namespace again after
# a few of them, and the API server needs a moment for a new label.
soon() {
  for _ in $(seq 40); do "$@" && return; sleep 1; done
  return 1
}

quiet() { ! shares && ! refuses; }
mode() { t label --overwrite namespace $sandbox_ns "$name.dev/mode$1" > /dev/null; }

# trouble: a pod in the namespace that does not get its image.
trouble() {
  t create namespace $sandbox_ns 2> /dev/null || true
  t annotate namespace $sandbox_ns "$name.dev/heard-at-" > /dev/null
  mode -
  t -n $sandbox_ns get deployment web > /dev/null 2>&1 \
    || t -n $sandbox_ns create deployment web --image=registry.invalid/web:1 > /dev/null
  for _ in $(seq 60); do
    ! t -n $sandbox_ns get pods -l app=web | grep -q ImagePullBackOff || return 0
    sleep 2
  done
  die "the broken pod is not in ImagePullBackOff"
}

webhook_works() {
  trouble
  sleep 6
  quiet || die "she speaks up in a namespace that is not labelled"
  mode "=warn"
  soon shares || die "she shares nothing in a namespace with mode=warn"
  cat "$work/talk"
  mode "=enforce"
  soon refuses || die "she refuses nothing in a namespace with mode=enforce"
  cat "$work/talk"
  t annotate --overwrite namespace $sandbox_ns "$name.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  soon quiet || die "she was heard and still refuses"
  t annotate namespace $sandbox_ns "$name.dev/heard-at-" > /dev/null
  soon refuses || die "without the annotation she should refuse again"
  ok "quiet without a label, shares with warn, refuses with enforce until she is heard"
}

# The namespace stays in enforce mode here, with a pod in trouble: a webhook
# that worked would refuse every one of these changes.
webhook_faults() {
  local ns=$name-demo took
  # Down: the Service has no endpoint.
  t -n "$ns" scale "deployment/$ns" --replicas=0 > /dev/null
  t -n "$ns" wait --for=delete pod -l "app.kubernetes.io/instance=$ns" --timeout=60s > /dev/null
  soon change > /dev/null 2>&1 || die "a change fails while the webhook is down"
  took=$(in_ms change) || die "a change fails while the webhook is down"
  ok "down: a change goes through in ${took} ms"

  # Hanging: the connection is accepted and nobody answers.
  t -n "$ns" patch service "$ns" --type=json -p '[{"op": "replace", "path": "/spec/selector", "value": {"app": "silence"}}, {"op": "replace", "path": "/spec/ports", "value": [{"port": 443, "targetPort": 8443, "name": "https"}]}]' > /dev/null
  t -n "$ns" run silence --image=docker.io/library/busybox:1.37 --labels=app=silence --port=8443 \
    --command -- nc -ll -p 8443 -e sleep 60 > /dev/null
  t -n "$ns" wait --for=condition=Ready pod/silence --timeout=120s > /dev/null
  for _ in $(seq 20); do
    took=$(in_ms change) || die "a change fails while the webhook hangs"
    [ "$took" -lt 2900 ] || break
    sleep 1 # the API server has not found the new endpoint yet
  done
  [ "$took" -ge 2900 ] || die "the webhook does not hang, so this shows nothing"
  [ "$took" -le 4500 ] || die "the timeout does not hold: a change took ${took} ms"
  ok "hanging: a change goes through in ${took} ms, after the timeout"
  t -n "$ns" delete pod silence --now > /dev/null

  # Blind: she runs and may not read the cluster.
  h uninstall "$ns" > /dev/null
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=180s
  app
  t delete clusterrolebinding -l "app.kubernetes.io/instance=$ns" > /dev/null
  soon change > /dev/null 2>&1 || die "a change fails while she cannot read the cluster"
  took=$(in_ms change) || die "a change fails while she cannot read the cluster"
  ok "without the right to read pods: a change goes through in ${took} ms"

  # Gone: somebody deleted the namespace, and the configuration stayed.
  t delete namespace "$ns" > /dev/null
  t get validatingwebhookconfiguration "$ns" > /dev/null || die "the configuration went with the namespace"
  took=$(in_ms change) || die "a change fails without the namespace of the webhook"
  ok "namespace gone: a change goes through in ${took} ms"

  # Uninstall in this state, then install again.
  h uninstall "$ns" > /dev/null
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=180s
  if t get validatingwebhookconfiguration "$ns" > /dev/null 2>&1; then
    # Helm kept its record in the deleted namespace, so it does not know what to remove.
    echo "note these are left, and are deleted by hand:"
    t get validatingwebhookconfiguration,clusterrole,clusterrolebinding -l "app.kubernetes.io/instance=$ns" -o name
    remove_left "$ns"
  fi
  app
  # The way it is meant: delete the application, and nothing calls the webhook any more.
  h uninstall "$ns" > /dev/null
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=180s
  [ -z "$(t get validatingwebhookconfiguration,clusterrole,clusterrolebinding -l "app.kubernetes.io/instance=$ns" -o name)" ] \
    || die "the uninstalled webhook left something"
  ok "uninstall removes the webhook from the target"

  # The cluster is gone before the application: no kubeconfig Secret.
  app
  k get secret "kubernetes-$CLUSTER-admin-kubeconfig" -o json | jq 'del(.metadata.uid, .metadata.resourceVersion, .metadata.creationTimestamp, .metadata.managedFields)' > "$work/secret.json"
  k delete secret "kubernetes-$CLUSTER-admin-kubeconfig" > /dev/null
  h uninstall "$ns" > /dev/null
  took=0
  k wait --for=delete "helmrelease/$ns-webhook" --timeout=120s || took=stuck
  k apply -f "$work/secret.json" > /dev/null
  [ "$took" = 0 ] || die "without the kubeconfig Secret the release cannot be deleted"
  ok "deleted while the kubeconfig Secret is missing: the release does not get stuck"
  remove_left "$ns"
  t delete namespace "$ns" > /dev/null
  app
}

remove_left() {
  t delete validatingwebhookconfiguration,clusterrole,clusterrolebinding -l "app.kubernetes.io/instance=$1" > /dev/null
}
