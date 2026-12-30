#!/usr/bin/env bash
# Make a stand-in for a tenant Kubernetes cluster of Cozystack: a kind cluster
# that the management cluster reaches through a Service, and the Secret with
# its kubeconfig that a Kubernetes application would have made.
#
#   sandbox-target.sh create <name> <tenant namespace> <port>   where Docker is
#   sandbox-target.sh secret <name> <tenant namespace> <admin kubeconfig>
#
# "secret" prints the Secret; pipe it into kubectl apply. The Service called
# kubernetes-<name> has to lead port 6443 to <port> of the machine.
set -euo pipefail

usage() { sed -n '2,11s/^# \{0,1\}//p' "$0" >&2; exit 2; }
[ $# -eq 4 ] || usage
command=$1 name=$2 tenant=$3
service="kubernetes-$name.$tenant.svc"

case $command in
  create)
    kind create cluster --name "$name" --kubeconfig "${KUBECONFIG_OUT:-$name.kubeconfig}" --config - <<YAML
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
networking:
  apiServerAddress: 0.0.0.0
  apiServerPort: $4
nodes:
  - role: control-plane
    ${KIND_IMAGE:+image: $KIND_IMAGE}
    kubeadmConfigPatches:
      - |
        kind: ClusterConfiguration
        apiServer:
          certSANs: ["$service", "127.0.0.1", "0.0.0.0", "localhost"]
YAML
    ;;
  secret)
    # The .conf keys are for people outside, the .svc keys for the management
    # cluster. Here all four hold the kind admin.
    inside=$(sed "s|server: .*|server: https://$service:6443|" "$4" | base64 | tr -d '\n')
    outside=$(base64 < "$4" | tr -d '\n')
    cat <<YAML
apiVersion: v1
kind: Secret
metadata:
  name: kubernetes-$name-admin-kubeconfig
  namespace: $tenant
  labels: {catalog.sandbox/stand-in: "$name"}
data:
  admin.conf: $outside
  admin.svc: $inside
  super-admin.conf: $outside
  super-admin.svc: $inside
YAML
    ;;
  *) usage ;;
esac
