# Misogynetes in Cozystack

[Cozystack](https://cozystack.io) installs applications from catalogs. This
directory is the catalog of Misogynetes, with four applications in it:

| Application | What a tenant gets |
| --- | --- |
| `Misogynetes` | The admission webhook, in one of the tenant's Kubernetes clusters |
| `MisogynetesHandbook` | These pages, served in the tenant |
| `MisogynetesLab` | Six exercises with `misogynectl` that run in the browser |
| `MisogynetesWorkbench` | All of the above as one application |

## Connect the catalog

A cluster administrator does this once. The catalog is an OCI artifact, and
its tag is its version. The first release with a catalog is v0.4.0.

```bash
cozypkg tap oci://ghcr.io/tym83/misogynetes/catalog:v0.4.2
```

Then create a `Package`, which offers the applications to the tenants.
[INSTALL.md](../INSTALL.md#connect-the-catalog-administrator) has its manifest,
the programs that `tap` needs, and the reason not to use `cozypkg add`.

`tap` does not verify signatures. The artifact and the image of the lab are
signed by the release workflow, without a key, so you can check them yourself:

```bash
cosign verify ghcr.io/tym83/misogynetes/catalog:v0.4.2 \
  --certificate-identity https://github.com/tym83/misogynetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

To update, run `tap` again with the new tag, and check that the platform has
downloaded it, as described in [INSTALL.md](../INSTALL.md#update).

## Install the webhook

Order `Misogynetes` in the dashboard, or apply it in the namespace of the
tenant. `cluster` is the name of a Kubernetes cluster in the same tenant:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Misogynetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
```

She is now in the cluster, in the namespace `misogynetes-demo`, and nobody
hears her yet. Use the kubeconfig of that cluster to opt a namespace in. In
this one, a pod does not get its image:

```text
$ kubectl label namespace catalog-shop misogynetes.dev/mode=warn
namespace/catalog-shop labeled
$ kubectl -n catalog-shop scale deployment web --replicas=2
Warning: Can I just tell you something? pod/web-7df98d4c4-r9d7z: it's ImagePullBackOff. And it never stops. 😔
Warning: (she just wants to be heard: kubectl annotate namespace catalog-shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web scaled
```

With `misogynetes.dev/mode=enforce` she also refuses changes that people make
there, until somebody has listened:

```text
$ kubectl label --overwrite namespace catalog-shop misogynetes.dev/mode=enforce
namespace/catalog-shop labeled
$ kubectl -n catalog-shop scale deployment web --replicas=3
Error from server (Forbidden): admission webhook "enforce.misogynetes.dev" denied the request: Stop trying to fix it! 🔨😭 You know pod/web-7df98d4c4-r9d7z? it's ImagePullBackOff. I don't need you to fix it. I just need you to listen. 🫶 Nothing was changed. Listen first: ...
$ kubectl annotate namespace catalog-shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite
namespace/catalog-shop annotated
$ kubectl -n catalog-shop scale deployment web --replicas=3
deployment.apps/web scaled
```

She reads a namespace at most once in 10 seconds, so the annotation can take
that long to work.

Use `enforce` in a namespace where a refused change does no harm. In an
emergency, the annotation `misogynetes.dev/break-glass=<reason>` on an object
lets the change of that object through. The
[chart README](../charts/misogynetes/README.md) lists what always passes, such
as the requests of nodes, controllers and service accounts.

| Value | Default | Meaning |
| --- | --- | --- |
| `cluster` | required | Name of the tenant Kubernetes cluster, as the dashboard shows it. |
| `silent` | `false` | Silence her without uninstalling her. |
| `serviceAccounts` | `false` | Service accounts such as Argo CD and Flux hear her too, and are refused in `enforce` namespaces. |
| `quietFor` | `5m` | How long she keeps quiet to the same person about the same namespace in `warn` mode. |
| `timeoutSeconds` | `3` | How long the API server waits for her, at most. From 1 to 5. |

## Why it is installed this way

Misogynetes is a client-side command and an admission webhook. The command
belongs on your computer. The webhook belongs in the cluster whose users it
talks to, so the application puts it into a tenant Kubernetes cluster and never
into the management cluster.

It does so in the same way as Cozystack installs its own addons into tenant
clusters. The application is one `HelmRelease` in the tenant. Flux reads the
Secret `kubernetes-<cluster>-admin-kubeconfig` and installs the webhook chart in
the cluster it leads to. That is the chart from
[charts/misogynetes](../charts/misogynetes/README.md). It is copied into
the catalog when the catalog is published, and a check compares the copy with
the original.

She has to read pods and namespaces to know what is wrong. The chart gives her
that right inside the tenant cluster only, and no right to write.

## When the webhook breaks

A broken webhook lets every change through, because its `failurePolicy` is
`Ignore`, and the application has no setting to change that. She can refuse a
change only while she works, and only in a namespace labelled for `enforce`. We
broke her in the sandbox in several ways and created a ConfigMap each time, in
an `enforce` namespace with a pod in trouble, where she would have refused it:

| What happened to the webhook | The ConfigMap |
| --- | --- |
| Its pod was gone | Created in 139 ms |
| It accepted connections and never answered | Created in 3.1 s, after the timeout of 3 s |
| It was not allowed to read pods any more | Created in 102 ms |
| Somebody had deleted its namespace | Created in 121 ms |

Deleting the application removes the webhook and its cluster role from the
cluster and leaves the empty namespace. If the namespace was deleted by hand
first, Helm has lost its record of the release, and the cluster-wide objects
stay. They do no harm, and you can delete them:

```bash
kubectl delete validatingwebhookconfiguration,clusterrole,clusterrolebinding misogynetes-demo
```

The order of deletion does not matter. When a Kubernetes application is
deleted, Cozystack first deletes the releases that carry its name in the label
`cozystack.io/target-cluster-name`, and ours does. When the kubeconfig Secret
is already gone, the release is deleted without an attempt to reach the
cluster.

## Install the lab and the handbook

`MisogynetesLab` and `MisogynetesHandbook` need no values. Set `host` to
publish them under a name of your own, with a certificate from cert-manager.
Without it, an administrator of the platform can forward the port of the
Service, which the roles of a tenant do not allow. For a lab called `demo`:

```bash
kubectl -n tenant-example port-forward service/misogynetes-lab-demo 8080:80
```

`MisogynetesWorkbench` takes `cluster`, `labHost` and `handbookHost`. Without
a `cluster` it installs the lab and the handbook only.

The exercises run `misogynectl` itself, compiled to WebAssembly. A browser has
no `kubectl` and no cluster, so both are simulated in the page: objects are
stored, Deployments roll out, pods crash and recover on a schedule, and
`sleep` moves the clock. No container runs. The webhook is not part of the lab.
The same
[lab](https://tym83.github.io/misogynetes/lab/) is on GitHub Pages.

## Work on the catalog

```bash
make -C marketplace gen     # after a change to appdefs.yaml or a values.schema.json
make -C marketplace check   # stage the catalog, check it, break it, see the checks fail
tools/build-site.sh _site   # the lab and the handbook
```

[tools/sandbox-e2e.sh](../tools/sandbox-e2e.sh) installs the applications in a
tenant before anything is published. It creates nothing outside the tenant's
namespace, so it does not test `cozypkg tap` or the dashboard.

A release has two steps. The tag `vX.Y.Z` publishes the webhook image and its
chart, as before. Then the workflow `publish` is started by hand from `main`
with that tag, and it publishes and signs the catalog and the image of the lab.
It runs from `main` because the signature names the branch it was made on, and
the entry in [index](index/misogynetes.yaml) expects one identity for all
versions.
