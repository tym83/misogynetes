#!/usr/bin/env bash
# Install the catalog's applications in a tenant of a Cozystack cluster, before
# anything is published, and check that they work.
#
#   KUBECONFIG=... KUBE_CONTEXT=... TENANT=tenant-x CLUSTER=demo \
#     TARGET_KUBECONFIG=... SITE=_site tools/sandbox-e2e.sh <step>...
#
# Steps, in this order when none is named:
#   artifacts  pack the staged charts and publish them inside the tenant, as
#              ExternalArtifacts of the tenant instead of cozy-system
#   app        install the application and see its webhook work in the target
#   faults     take the webhook away in several ways; requests have to go on
#   handbook   install the handbook and read it
#   lab        install the lab and fetch the program from it
#   workbench  install the workbench with all its parts, and delete it
#
#   clean      delete the artifacts and the files of the lab, once the
#              applications are uninstalled
#
# TARGET_KUBECONFIG is an admin kubeconfig of the tenant Kubernetes cluster
# CLUSTER; tools/sandbox-target.sh makes a stand-in for one. SITE is the output
# of tools/build-site.sh. The image of the lab is not published yet, so its
# files go through ConfigMaps into a stock nginx.
#
# Nothing here is cluster-scoped: no tap and no ApplicationDefinition, so the
# dashboard is not tested, and neither is what connecting a catalog does.
set -euo pipefail

: "${KUBECONFIG:?}" "${KUBE_CONTEXT:?}" "${TENANT:?}" "${CLUSTER:?}" "${TARGET_KUBECONFIG:?}"
root=$(cd "$(dirname "$0")/.." && pwd)
name=$(basename "$root"/marketplace/repos/*)
site=${SITE:-$root/_site}
nginx=$(sed -n 's/^image: //p' "$root/marketplace/repos/$name/packages/apps/$name-handbook/values.yaml")
label="catalog.sandbox/of=$name"
small=resources.limits.cpu=50m # the quota of the tenant is shared
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# shellcheck source=/dev/null
. "$root/tools/sandbox-target-checks.sh"

k() { kubectl --context "$KUBE_CONTEXT" -n "$TENANT" "$@"; }
h() { helm --kube-context "$KUBE_CONTEXT" -n "$TENANT" "$@"; }
t() { kubectl --kubeconfig "$TARGET_KUBECONFIG" "$@"; }
step() { printf '\n== %s\n' "$*"; }
die() { echo "FAIL $*" >&2; exit 1; }
ok() { echo "ok   $*"; }

# fetch <service> <path>: read a page the way another pod of the tenant would.
fetch() {
  k get --raw "/api/v1/namespaces/$TENANT/services/$1:http/proxy$2"
}

# shows <service> <path> <text>: is the text on the page?
shows() {
  fetch "$1" "$2" > "$work/page"
  grep -q "$3" "$work/page"
}

# left <kinds> <prefix>: the objects of the tenant whose names have the prefix.
left() { k get "$1" -o name | grep "/$2" || true; }

stage() {
  [ -d "$work/staged" ] || "$root/marketplace/tools/stage.sh" "$work/staged" dev "${WEBHOOK_VERSION:-}" >&2
}

artifacts() {
  step "artifacts in $TENANT"
  stage
  mkdir -p "$work/tgz"
  local chart component file digest
  for chart in "$work"/staged/packages/apps/* "$work/staged/packages/system/$name-webhook"; do
    component=$(basename "$chart")
    helm package "$chart" -d "$work/pack-$component" > /dev/null
    mv "$work/pack-$component"/*.tgz "$work/tgz/$component.tgz"
  done
  k create configmap "$name-artifacts" --from-file="$work/tgz" --dry-run=client -o yaml | k apply --server-side --force-conflicts -f -
  k label --overwrite configmap "$name-artifacts" "$label" > /dev/null
  k delete pod "$name-artifacts" --ignore-not-found --now > /dev/null # a mounted ConfigMap changes late
  k apply -f - <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: $name-artifacts
  labels: {catalog.sandbox/of: $name, app: $name-artifacts}
spec:
  automountServiceAccountToken: false
  containers:
    - name: web
      image: $nginx
      resources: {requests: {cpu: 5m, memory: 16Mi}, limits: {cpu: 50m, memory: 32Mi}}
      volumeMounts: [{name: files, mountPath: /usr/share/nginx/html, readOnly: true}]
  volumes: [{name: files, configMap: {name: $name-artifacts}}]
---
apiVersion: v1
kind: Service
metadata:
  name: $name-artifacts
  labels: {catalog.sandbox/of: $name}
spec:
  selector: {app: $name-artifacts}
  ports: [{port: 80, targetPort: 8080}]
YAML
  k wait --for=condition=Ready "pod/$name-artifacts" --timeout=120s
  for file in "$work"/tgz/*.tgz; do
    component=$(basename "$file" .tgz)
    digest=sha256:$(sha256sum "$file" | cut -d' ' -f1)
    k apply -f - <<YAML
apiVersion: source.toolkit.fluxcd.io/v1
kind: ExternalArtifact
metadata:
  name: $name-apps-default-$component
  labels: {catalog.sandbox/of: $name}
spec: {}
YAML
    k patch externalartifact "$name-apps-default-$component" --subresource=status --type=merge -p "$(cat <<JSON
{"status": {
  "artifact": {
    "url": "http://$name-artifacts.$TENANT.svc/$component.tgz", "path": "$component.tgz",
    "revision": "sandbox@$digest", "digest": "$digest", "size": $(wc -c < "$file"), "lastUpdateTime": "$(date -u +%FT%TZ)"},
  "conditions": [{"type": "Ready", "status": "True", "reason": "Sandbox", "message": "published by sandbox-e2e.sh",
    "lastTransitionTime": "$(date -u +%FT%TZ)"}]}}
JSON
)" > /dev/null
  done
  ok "$(k get externalartifact -l "$label" -o name | wc -l) charts"
}

# ready <helmrelease>: wait for it, or show why not.
ready() {
  until k get "helmrelease/$1" > /dev/null 2>&1; do sleep 1; done
  k annotate --overwrite "helmrelease/$1" "reconcile.fluxcd.io/requestedAt=$(date +%s)" > /dev/null
  sleep 3
  k wait --for=condition=Ready "helmrelease/$1" --timeout=240s || { k get helmrelease "$1" -o jsonpath='{.status.conditions}'; die "$1 is not ready"; }
}

app() {
  step "the application, into the cluster $CLUSTER"
  stage
  h upgrade --install "$name-demo" "$work/staged/packages/apps/$name" --set "cluster=$CLUSTER,artifactNamespace=$TENANT"
  ready "$name-demo-webhook"
  t -n "$name-demo" rollout status "deployment/$name-demo" --timeout=180s
  t get validatingwebhookconfiguration "$name-demo" -o jsonpath='{.webhooks[0].failurePolicy} {.webhooks[0].timeoutSeconds}s{"\n"}'
  webhook_works
}

faults() {
  step "a webhook that is down, slow or gone"
  webhook_faults
}

handbook() {
  step "the handbook"
  stage
  h upgrade --install "$name-handbook-demo" "$work/staged/packages/apps/$name-handbook" --set "$small" --wait --timeout 3m > /dev/null
  shows "$name-handbook-demo" /handbook/ '<nav class="chapters"' || die "the handbook has no chapters"
  local pages
  pages=$(fetch "$name-handbook-demo" /handbook/ | grep -o 'href="[a-z-]*\.html"' | sort -u | sed 's/href="\(.*\)"/\1/')
  for page in $pages; do
    shows "$name-handbook-demo" "/handbook/$page" '<h[12] id=' || die "$page has no heading"
  done
  ok "$(echo "$pages" | wc -l) chapters are served"
}

# lab_files <deployment>: give a lab its files from ConfigMaps.
lab_files() {
  local part i=0 sources=""
  if ! k get configmap "$name-lab-files-0" > /dev/null 2>&1 || [ -n "${REFRESH:-}" ]; then
    tar -C "$site" --exclude=tool.wasm --sort=name --owner=0 --group=0 --mtime=@0 -czf "$work/site.tgz" .
    split -b 900000 -d -a 1 "$work/site.tgz" "$work/part-"
    for part in "$work"/part-*; do
      k create configmap "$name-lab-files-${part##*-}" --from-file="part=$part" --dry-run=client -o yaml | k apply --server-side --force-conflicts -f - > /dev/null
      k label --overwrite configmap "$name-lab-files-${part##*-}" "$label" > /dev/null
    done
  fi
  while k get configmap "$name-lab-files-$i" > /dev/null 2>&1; do
    sources+="{\"configMap\": {\"name\": \"$name-lab-files-$i\", \"items\": [{\"key\": \"part\", \"path\": \"$i\"}]}},"
    i=$((i + 1))
  done
  k patch deployment "$1" --type=strategic -p "$(cat <<JSON
{"spec": {"template": {"spec": {
  "initContainers": [{"name": "files", "image": "$nginx", "command": ["sh", "-c", "cat /parts/* | tar -xzf - -C /site && gunzip -k /site/lab/tool.wasm.gz"],
    "resources": {"requests": {"cpu": "10m", "memory": "16Mi"}, "limits": {"cpu": "50m", "memory": "64Mi"}},
    "securityContext": {"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": {"drop": ["ALL"]}},
    "volumeMounts": [{"name": "parts", "mountPath": "/parts"}, {"name": "site", "mountPath": "/site"}]}],
  "containers": [{"name": "web", "image": "$nginx", "volumeMounts": [{"name": "site", "mountPath": "/site", "readOnly": true}]}],
  "volumes": [{"name": "parts", "projected": {"sources": [${sources%,}]}}, {"name": "site", "emptyDir": {}}]
}}}}
JSON
)" > /dev/null
  k rollout status "deployment/$1" --timeout=180s
}

lab() {
  step "the lab"
  stage
  h upgrade --install "$name-lab-demo" "$work/staged/packages/apps/$name-lab" --set "image=$nginx,$small" > /dev/null
  lab_files "$name-lab-demo"
  shows "$name-lab-demo" /lab/ '<ol id="exercises">' || die "the lab has no exercises"
  fetch "$name-lab-demo" /lab/tool.wasm > "$work/tool.wasm"
  cmp "$work/tool.wasm" "$site/lab/tool.wasm" || die "the program in the lab is not the one that was built"
  ok "the lab and its program ($(wc -c < "$work/tool.wasm") bytes) are served"
}

workbench() {
  step "the workbench"
  stage
  h upgrade --install "$name-workbench-demo" "$work/staged/packages/apps/$name-workbench" \
    --set "cluster=$CLUSTER,artifactNamespace=$TENANT" > /dev/null
  ready "$name-workbench-demo-app"
  ready "$name-workbench-demo-app-webhook"
  ready "$name-workbench-demo-handbook"
  until k get deployment "$name-workbench-demo-lab" > /dev/null 2>&1; do sleep 2; done
  lab_files "$name-workbench-demo-lab"
  ready "$name-workbench-demo-lab"
  fetch "$name-workbench-demo-lab" /lab/ > /dev/null
  t get validatingwebhookconfiguration "$name-workbench-demo-app" > /dev/null
  ok "all parts of the workbench are ready"
  h uninstall "$name-workbench-demo" > /dev/null
  for _ in $(seq 60); do
    [ -n "$(left helmrelease "$name-workbench-demo")" ] || break
    sleep 2
  done
  [ -z "$(left helmrelease,deployment "$name-workbench-demo")" ] || die "the workbench left something in $TENANT"
  t get validatingwebhookconfiguration "$name-workbench-demo-app" > /dev/null 2>&1 && die "the workbench left its webhook in the target"
  t delete namespace "$name-workbench-demo-app" --wait=false > /dev/null
  ok "deleting the workbench deletes its parts and the webhook in the target"
}

clean() {
  step "clean"
  if [ -n "$(left helmrelease "$name-")" ]; then
    # Flux reads the chart again at every reconciliation of the release.
    echo "kept: $name-artifacts and what it serves, because an application is installed from it"
    return
  fi
  k delete pod,service,externalartifact,configmap -l "$label"
}

for s in "${@:-artifacts app faults handbook lab workbench}"; do
  for one in $s; do "$one"; done
done
