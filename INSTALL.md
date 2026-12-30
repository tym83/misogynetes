# Install Misogynetes

Misogynetes is a satire of misogynists for Kubernetes: `kubectl` that behaves
the way they think women behave. It comes in two forms. `misogynectl` is a
wrapper around `kubectl` for your computer. The admission webhook tells
everybody who changes something in a namespace that has opted in what is broken
there, and in its strict mode refuses changes until somebody has listened. This
page installs both, and the handbook and the exercises that go with them.

## What you will get

| Application | What it does | Cozystack | Any Kubernetes | Your own computer |
| --- | --- | --- | --- | --- |
| Misogynetes | The webhook in one cluster | yes | yes, with Helm | no, it answers an API server |
| Misogynetes Handbook | This documentation as a site | yes | yes, with Helm | [on the web](https://tym83.github.io/misogynetes/) |
| Misogynetes Lab | Six exercises with `misogynectl` in the browser | yes | yes, with Helm | [on the web](https://tym83.github.io/misogynetes/lab/) |
| Misogynetes Workbench | The three above in one order | yes | no, it uses Flux and the catalog of Cozystack; install the three charts | no |
| `misogynectl` | The wrapper around `kubectl` | no, it is a program | no, it is a program | yes, on Linux and macOS |

To see what it is about without installing anything, open the
[lab](https://tym83.github.io/misogynetes/lab/).

## In Cozystack

[Cozystack](https://cozystack.io) is a platform for building clouds. Its
administrator connects catalogs of applications, and its tenants order from
them.

### Prerequisites

- Cozystack 1.7.1 or later. Earlier versions cannot connect a catalog this way.
  The commands on this page ran on 1.8.1.
- To connect the catalog, a kubeconfig of the platform's administrator. To order
  from it, the kubeconfig of a tenant, or the role `super-admin` in it. The role
  `admin` covers only the applications that come with Cozystack.
- For the webhook, a Kubernetes cluster that the tenant has ordered in Cozystack
  (the application `Kubernetes`). The handbook and the lab need no cluster.
- Room for the applications: the webhook requests 10m of CPU and 32 MiB of memory
  in the tenant's cluster, the handbook and the lab 10m and 16 MiB each in the
  tenant. None of them needs a volume.

### Get cozypkg and flux

You need `cozypkg`, the package tool of Cozystack, and the `flux` command line
tool, which `cozypkg` runs to download the catalog. Take `cozypkg` from the
latest Cozystack release even if your platform is older. The commands put both
programs into `~/.local/bin`.

On Linux (for an ARM machine, set `ARCH=arm64`):

```bash
ARCH=amd64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_linux_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
sha256sum --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_linux_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

On macOS (for an Intel Mac, set `ARCH=amd64`):

```bash
ARCH=arm64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_darwin_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
shasum -a 256 --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_darwin_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

Each check has to print `OK`. Then `cozypkg --version` prints
`cozypkg version v1.8.1`, and `flux --version` prints `flux version 2.10.2`.

### Connect the catalog (administrator)

Do this once for the whole platform, with the kubeconfig of its administrator:

```bash
cozypkg tap oci://ghcr.io/tym83/misogynetes/catalog:v0.4.2
```

```text
Tapped oci://ghcr.io/tym83/misogynetes/catalog:v0.4.2
  OCIRepository/tap-misogynetes-catalog
  PackageSource/misogynetes.apps
Tapping installs nothing. Install an app with:
  cozypkg add misogynetes.apps
A privileged install component is not installed until you confirm it with 'cozypkg add --allow-privileged'.
```

The platform now knows the catalog, but tenants do not see it yet. A `Package`
offers its applications to them:

```bash
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: misogynetes.apps
spec:
  variant: default
EOF
kubectl wait package/misogynetes.apps --for=condition=Ready --timeout=5m
```

The API server of Cozystack then restarts to learn the new kinds, which takes up
to three minutes. Wait until it lists them and the restart is over:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep misogynetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

```text
misogynetes                 apps.cozystack.io/v1alpha1   true   Misogynetes
misogynetes-handbooks       apps.cozystack.io/v1alpha1   true   MisogynetesHandbook
misogynetes-labs            apps.cozystack.io/v1alpha1   true   MisogynetesLab
misogynetes-workbenches     apps.cozystack.io/v1alpha1   true   MisogynetesWorkbench
```

**Do not press Enter through the questions of `cozypkg add`.** The output above
suggests `cozypkg add misogynetes.apps`, which creates the same `Package`. In
v1.8.1 it first asks for a variant of every platform package that is mentioned
anywhere in the dependencies and is not installed, whether the catalog needs it
or not:

```text
PackageSource: cozystack.keycloak
Available variants:
  1. default
Select variant [1]:
```

Enter means yes. On a platform without OIDC you would install Keycloak, its
operator, and `cozystack.cozyplane-cilium-crds`, which belongs to another
network plugin. If you see such a question, press Ctrl-C: nothing is created
until the last one is answered. Then use the manifest.

`tap` does not verify signatures. The catalog is signed by the workflow that
built it, and [cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
verifies that before you connect it:

```bash
cosign verify ghcr.io/tym83/misogynetes/catalog:v0.4.2 \
  --certificate-identity https://github.com/tym83/misogynetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

### Order the applications (tenant)

In the dashboard, open the marketplace of your tenant, choose Misogynetes and
enter the name of one of your Kubernetes clusters in `cluster`. The handbook and
the lab need no settings.

The same with manifests, for a tenant called `example` whose cluster is called
`apps`:

```bash
kubectl apply -f - <<EOF
apiVersion: apps.cozystack.io/v1alpha1
kind: Misogynetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MisogynetesHandbook
metadata:
  name: demo
  namespace: tenant-example
spec: {}
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MisogynetesLab
metadata:
  name: demo
  namespace: tenant-example
spec: {}
EOF
```

The order is ready when `READY` is `True`, usually within a minute:

```bash
kubectl -n tenant-example get misogynetes.apps.cozystack.io,misogynetes-handbooks,misogynetes-labs
```

### Use the webhook

She is now in the cluster `apps`, in the namespace `misogynetes-demo`. Get the
kubeconfig of that cluster:

```bash
kubectl -n tenant-example get tenantsecret kubernetes-apps-admin-kubeconfig \
  -o go-template='{{index .data "admin.conf" | base64decode}}' > apps.kubeconfig
```

Then go to [Try the webhook](#try-the-webhook) and run its commands with
`export KUBECONFIG=$PWD/apps.kubeconfig`.

### Open the handbook and the lab

Give a site a name of its own, which has to point to the ingress of your tenant.
The administrator knows which names do:

```bash
kubectl -n tenant-example patch misogynetes-lab demo --type merge -p '{"spec":{"host":"lab.example.org"}}'
```

The site gets a certificate from cert-manager and is then at
<https://lab.example.org>. The handbook takes a `host` in the same way.

Without a name, only an administrator of the platform can look at a site, because
the roles of a tenant do not include port forwarding:

```bash
kubectl -n tenant-example port-forward service/misogynetes-lab-demo 8080:80
```

The page is then at <http://localhost:8080>. The Service of the handbook is
`misogynetes-handbook-demo`.

### Update

Take the current `cozypkg`, run `tap` with the new tag, and look at the
revision that the platform has downloaded:

```bash
kubectl -n cozy-system get ocirepository tap-misogynetes-catalog \
  -o jsonpath='{.spec.ref.tag}{"\n"}{.status.artifact.revision}{"\n"}'
```

```text
v0.4.2
sha256:b634afbf7c010f17556c22ed30e9fb237cda75de69367a7a3fa703b2eba035bb
```

Right after `tap` the second line may still show the previous digest. Repeat
the command until it changes, which took a few seconds in our test. The orders
of the tenants are then updated by themselves; there is nothing to add again.

### Remove

Tenants delete their orders first:

```bash
kubectl -n tenant-example delete misogynetes.apps.cozystack.io demo
kubectl -n tenant-example delete misogynetes-handbook demo
kubectl -n tenant-example delete misogynetes-lab demo
```

Then the administrator removes the package and disconnects the catalog.
`cozypkg del` asks for a confirmation:

```bash
cozypkg del misogynetes.apps
cozypkg untap misogynetes.apps
```

In the tenant's cluster the empty namespace `misogynetes-demo` stays; delete it
with `kubectl delete namespace misogynetes-demo`. If you remove the package while
there are orders, they keep running, but nobody can see or delete them through
`apps.cozystack.io` any more.

## On any Kubernetes

You need `kubectl`, [Helm](https://helm.sh/docs/intro/install/) 3.8 or later,
and the rights of a cluster administrator, because the webhook is registered for
the whole cluster. Cozystack, Flux and cert-manager are not needed. The commands
below ran on Kubernetes 1.38 in [kind](https://kind.sigs.k8s.io/).

### Install the webhook

```bash
helm install misogynetes oci://ghcr.io/tym83/charts/misogynetes --version 0.4.2 \
  --namespace misogynetes --create-namespace --wait
```

### Try the webhook

Nobody hears her until a namespace opts in with a label. She speaks when a pod
there is in trouble, so this example starts one whose image does not exist:

```bash
kubectl create namespace shop
kubectl label namespace shop misogynetes.dev/mode=warn
kubectl -n shop create deployment web --image=registry.example.org/no-such-image:v1
sleep 30
kubectl -n shop scale deployment web --replicas=2
```

```text
Warning: So, pod/web-5b6969b9fb-l22t4… it's ImagePullBackOff. And it's like there's this pressure, right here. 😣
Warning: (she just wants to be heard: kubectl annotate namespace shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web scaled
```

The words vary, and the same person hears them at most once in five minutes. In
a namespace labelled `enforce` she refuses changes until somebody has listened:

```bash
kubectl label namespace shop misogynetes.dev/mode=enforce --overwrite
sleep 10
kubectl -n shop scale deployment web --replicas=3
```

```text
Error from server (Forbidden): admission webhook "enforce.misogynetes.dev" denied the request: … Nothing was changed. Listen first: kubectl annotate namespace shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite (or, in an emergency, annotate the object misogynetes.dev/break-glass=<reason>). …
```

Do what she asks, and the change goes through:

```bash
kubectl annotate namespace shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite
sleep 10
kubectl -n shop scale deployment web --replicas=3
```

She keeps a copy of the namespaces and pods that she refreshes every few
seconds, which is why the example waits. Afterwards, `kubectl delete namespace
shop` removes it.

### Install the handbook and the lab

```bash
helm install handbook oci://ghcr.io/tym83/charts/misogynetes-handbook --version 0.4.2 \
  --namespace misogynetes-docs --create-namespace --wait
helm install lab oci://ghcr.io/tym83/charts/misogynetes-lab --version 0.4.2 \
  --namespace misogynetes-docs --wait
kubectl -n misogynetes-docs port-forward service/lab 8080:80
```

Open <http://localhost:8080>. The handbook is at `service/handbook`. To publish a
site, add `--set host=lab.example.org`; the chart then creates an Ingress and
asks cert-manager for a certificate. Without cert-manager, add `--set tls=false`
too, and the site is served over plain HTTP.

### Remove

```bash
helm uninstall misogynetes --namespace misogynetes
helm uninstall handbook lab --namespace misogynetes-docs
kubectl delete namespace misogynetes misogynetes-docs
```

Labels on your own namespaces stay and do nothing without the webhook.

## On your own computer

`misogynectl` runs the `kubectl` that you have, so install
[kubectl](https://kubernetes.io/docs/tasks/tools/) first.

### With krew

If you use [krew](https://krew.sigs.k8s.io/), the plugin manager of kubectl, it
picks the right archive and verifies its checksum:

```bash
kubectl krew install --manifest-url=https://github.com/tym83/misogynetes/releases/download/v0.4.2/misogyn.yaml
kubectl misogyn version --client
```

To remove it, run `kubectl krew uninstall misogyn`.

### Without krew

Each release has archives for Linux and macOS. Set `OS` to `linux` or `darwin`
and `ARCH` to `amd64` or `arm64`:

```bash
OS=linux ARCH=amd64
cd "$(mktemp -d)"
curl -fsSLO https://github.com/tym83/misogynetes/releases/download/v0.4.2/misogyn-v0.4.2-$OS-$ARCH.tar.gz
curl -fsSLO https://github.com/tym83/misogynetes/releases/download/v0.4.2/misogyn.yaml
grep -A1 "misogyn-v0.4.2-$OS-$ARCH.tar.gz" misogyn.yaml
sha256sum misogyn-v0.4.2-$OS-$ARCH.tar.gz   # on macOS: shasum -a 256
```

The checksums are in the manifest for krew. Compare the two values that the last
commands print, and if they are the same, unpack the program:

```bash
mkdir -p ~/.local/bin
tar -xzf misogyn-v0.4.2-$OS-$ARCH.tar.gz
install kubectl-misogyn ~/.local/bin/misogynectl
cd - && export PATH="$HOME/.local/bin:$PATH"
misogynectl version --client
```

To remove it, delete `~/.local/bin/misogynectl`.

## When it does not work

**`cozypkg tap` fails with `exec: "flux": executable file not found in $PATH`.**
`cozypkg` downloads catalogs with the `flux` program. Install it as shown in
[Get cozypkg and flux](#get-cozypkg-and-flux).

**`cozypkg add` asks about Keycloak or another package you did not order.**
Press Ctrl-C and create the `Package` from the manifest above. If you have
answered the questions already, `kubectl get packages` shows what was created.
Delete what your platform did not have before, for example:

```bash
kubectl delete packages.cozystack.io cozystack.keycloak-operator cozystack.keycloak
```

Do not use `cozypkg del` for this. It also deletes every package that names
Keycloak as a dependency, and one of them is `cozystack.cozystack-engine`, the
core of the platform.

**The catalog is connected, but the applications do not appear.** Look at the
download, the catalog and the package, in this order:

```bash
kubectl -n cozy-system get ocirepository tap-misogynetes-catalog
kubectl get packagesource misogynetes.apps
kubectl get package misogynetes.apps
```

The first one that is not `True` in the column `READY` says why in `STATUS`. If
the package does not exist, only `tap` has run: create the `Package`.

**`kubectl apply` answers `no matches for kind` or `the backend attempted to
redirect this request`.** The API server of Cozystack is restarting, which it
does whenever applications are added or removed. Try again after a few minutes.

**An order is refused with `Forbidden`.** Your role in the tenant is not enough. The
role `admin` covers only the applications that come with Cozystack; ask for
`super-admin`, or use the kubeconfig of the tenant.

**The order does not become ready.** Its conditions say why:

```bash
kubectl -n tenant-example get misogynetes.apps.cozystack.io demo -o jsonpath='{range .status.conditions[*]}{.type}={.status}: {.message}{"\n"}{end}'
```

**The order is ready, but nothing appears in the cluster.** Check the name in
`cluster`. A wrong name does not make the order fail. An administrator sees the
reason in the list of releases:

```bash
kubectl -n tenant-example get helmreleases
```

```text
could not get KubeConfig secret 'tenant-example/kubernetes-apps-admin-kubeconfig'
```

**She says nothing.** She has nothing to say when all pods in the namespace are
healthy. Otherwise check the label of the namespace and the pod of the webhook:

```bash
kubectl get namespace shop --show-labels
kubectl get pods --all-namespaces -l app.kubernetes.io/name=misogynetes
```

She is also quiet when you have heard her in this namespace in the last five
minutes, when a service account makes the change, and when she needs more than
three seconds to answer: the API server then goes on without her.

**She refuses every change.** The namespace has the label
`misogynetes.dev/mode=enforce`, and a pod in it is in trouble. Run the
`kubectl annotate` command from the refusal, repair the pod, or remove the label
with `kubectl label namespace shop misogynetes.dev/mode-`.

**Helm or the pod cannot download from ghcr.io.** Everything here is public and
needs no login. An expired login that is still stored on your machine is refused
nevertheless. Remove it with `helm registry logout ghcr.io` and
`docker logout ghcr.io`.

**`kubectl port-forward` says that the address is already in use.** Something on
your machine uses port 8080. Take another one, for example `18080:80`, and open
<http://localhost:18080>.

**`misogynectl` behaves like plain `kubectl`.** In pipes and scripts that is what
it does; the satire is only for a terminal. `MISOGYNETES=always` changes that.
