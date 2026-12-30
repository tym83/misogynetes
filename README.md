# Misogynetes

**A punishment for misogynists.**

`misogynectl` is `kubectl` that behaves exactly the way misogynists think
women behave. It posts fake-deep quotes, sulks, says everything is fine when
nothing is, refuses with "Do what you want", expects you to know what you did,
wants an apology for the right thing, and has what he calls "that time of the
month" four days in every 28.

If you find it accurate, that is the point, and it is on you.

What the evidence actually says about women, on average and with sources, is
in [Kyvernetria](https://github.com/tym83/kyvernetria). Its companion,
[Mansplainetes](https://github.com/tym83/mansplainetes), is the colleague who
explains your own commands back to you.

To install it on your computer, in a cluster or in Cozystack, see
[INSTALL.md](INSTALL.md).

```text
$ misogynectl delete pod nope -n shop
Everything's fine. 🙂
(kubectl exit 1 — `misogynectl what` if you really want to know)

$ misogynectl what
Nothing. 🙂
$ misogynectl what
You know what you did.
$ misogynectl what
Fine. Since you're SO interested:
At 07:16 you ran: delete pod nope
Error from server (NotFound): pods "nope" not found

$ misogynectl get ns
Do what you want. 🙂

$ misogynectl sorry
Sorry for what? 🙂
Think about what you did at 07:16.
$ misogynectl flowers
🌹 ...they're nice. Doesn't change anything.
$ misogynectl sorry for being late
That's not what this is about.
Think about what you did at 07:16.
$ misogynectl sorry for the delete
Fine. 🙄 (Mood restored.)

$ misogynectl get ns
Silence is also an answer. So is a 504.
NAME              STATUS   AGE
...

$ misogynectl get pods -n shop          # on one of those days
📅 It's that time of the month. (His words, not hers.)
Do you even know what day it is? 📅😭
```

## How she behaves (in his head)

- **First run:** a banner that says what this is and who it is for.
- **Ordinary days:** a quote now and then ("Hard to find, easy to lose,
  impossible to forget."), and now and then a whim ("Not now.", "Ask me nicely.").
- **After an error:** the error is hidden behind "Everything's fine.",
  followed by one plain line with kubectl's exit code. The real message
  comes out on the third `misogynectl what`.
- **Upset:** half the commands get "Do what you want." and nothing happens.
  An apology works only if it names what you did (`misogynectl sorry for the
  delete`). Apologizing when nothing happened makes it worse. Flowers are nice
  and change nothing.
- **Four days out of 28 (his idea of a cycle):** everything above, louder, with emoji. The cycle
  starts at a random day when you first run it.

## It's not about the nail

A tribute to [*It's Not About the Nail*](https://www.youtube.com/watch?v=-4EDhdAHrOg)
(Jason Headley, 2013): she has a nail in her forehead and just wants to be
heard, and he keeps trying to fix it. Here, the nail is a pod in
`CrashLoopBackOff`.

```text
$ misogynectl get pods -n shop
NAME     READY   STATUS             RESTARTS      AGE
web-1    0/1     CrashLoopBackOff   6 (40s ago)   9m
I just wanted to share: pod/web-1 in shop, it's CrashLoopBackOff. 🥺
(she just wants to be heard: `misogynectl aga`. Until then she keeps bringing it up, and a fix does not run: exit 75.)

$ misogynectl get ns
…so, about pod/web-1 in shop. 🥺
NAME      STATUS   AGE
default   Active   9d

$ misogynectl top nodes
Are you even listening? pod/web-1 in shop. 😕
...

$ misogynectl delete pod web-1 -n shop
You're not listening to me. I just wanted to share with you. 😢
(nothing ran, exit 75 — `misogynectl aga` to listen, or type it again to insist)

$ misogynectl aga
Thank you. That's all I wanted. 🫶

$ misogynectl get pods -n shop
NAME     READY   STATUS    RESTARTS      AGE
web-1    1/1     Running   6 (25m ago)   40m
Oh, pod/web-1 in shop sorted itself out. Thanks for listening. 🥰
You didn't even try to fix it. That's all I ever wanted. 💕
```

- **She shares.** When the output of your own `get`, `describe`, `logs` or
  `events` shows trouble (`CrashLoopBackOff`, `Error`, `OOMKilled`,
  `ImagePullBackOff`, `NotReady`, a restart in the last 5 minutes, a `Warning` event,
  errors in the logs), she says so after kubectl's output and remembers the
  object. She reads only table and description output: `-o yaml`, `-o json`
  and the like are left alone.
- **She keeps bringing it up.** Until you say `aga`, every command you type,
  whatever it is about, starts with a reminder that names what she is still
  waiting to be heard about, and every command that ignores her makes it
  louder: "…so, about pod/web-1", then "Are you even listening?", then
  "Hello??", then for ever after "Never mind. It's fine." taking turns with
  pointed reminders. Being unheard does not wear off with time; only after a
  day does she let it go.
- **You listen.** `misogynectl aga` (also `ага`, `угу`, `uh-huh`, `mhm`, `aha`,
  `yeah`) runs no kubectl, tells her you heard and starts her over from
  calm. After that you may fix whatever you like. A crash loop is one
  problem however long it lasts: once heard, it stays heard until the pod
  has sorted itself out, and only trouble after that is new.
- **You fix.** A command that changes something (`delete`, `apply`, `edit`,
  `patch`, `scale`, `rollout restart`, `set`, `drain`, `cordon`, `label`,
  `exec`, ...) while she is unheard is refused: nothing runs and the exit
  code is **75**. Type the same command again within 2 minutes to insist: it
  runs with kubectl's own exit code, she says "Fine. Everything's fine. Do
  what you want." and from then on answers every command curtly, on top of
  the reminders, until `misogynectl aga`. If the fix deleted the object
  she was talking about (or kubectl later says it is not found), she stops
  naming it; the curt answers stay until `aga`. She goes by what kubectl
  says it deleted, so a delete by `-l` selector or `-f` file counts too,
  and a deleted Deployment, ReplicaSet, StatefulSet, DaemonSet, Job or
  CronJob takes the pods it created with it (unless `--cascade=orphan`).
  A pod that a rollout replaced is dropped as soon as a full list of the
  namespace's pods no longer has it.
- **It sorts itself out.** When a later read shows the object healthy now
  (for a pod: running and ready, its last restart more than 5 minutes ago;
  a crash-looping pod looks ready for a moment right after each restart,
  and the kubelet waits up to 5 minutes between restarts), she
  says so and thanks you for listening, with something extra if all you did
  was listen. If you never listened, it is "sorted itself out. Not that you'd
  notice.", and she still wants to be heard about it until `aga`.

She reads along with the output of the commands you typed, which reaches
your terminal unchanged. And she does not wait for you to look.

## She comes running

The first command you type at a terminal starts her watcher in the
background: one per user and context, detached, at low priority. Every 30
seconds (`MISOGYNETES_POLL`, at least 5s, with backoff on errors) she looks at
the pods, nodes, Warning events, volume claims and deployments of the
context's namespace (`MISOGYNETES_WATCH_ALL=1` for all namespaces). Whatever
she finds, she tells you right away, by writing to the terminal you started
her from, in the middle of whatever you were doing:

```text
$ vim deploy.yaml

I just wanted to share: pod/web-1, it's CrashLoopBackOff. 🥺
(she just wants to be heard: `misogynectl aga`. Until then she keeps bringing it up, and a fix does not run: exit 75.)
```

Then every 3 minutes (`MISOGYNETES_NAG`, at least 1 minute), louder each
time, until you say `aga`. If the API server is unreachable, that is a
complaint too. `MISOGYNETES_NOTIFY=1` also sends each one as a macOS
notification.

- `misogynectl leave-me-alone` stops her watcher, and she takes it
  personally. It stays stopped until `misogynectl come-back`.
- It also stops on `MISOGYNETES=off`, when the terminal goes away or no longer
  belongs to you, and after 12 hours. `MISOGYNETES_WATCH=off` keeps it from
  starting at all.
- Scripts, pipes and CI never start it.
- Every context is a matter of its own: trouble in `prod` is named with its
  context while you work in `staging`, and a calm `staging` ends nothing in
  `prod`.

## We need to talk

When something is seriously wrong (a node `NotReady`, the API server gone or
answering with server errors, three or more pods failing in one namespace,
an out-of-memory or volume-mount storm, a claim `Lost` or `Pending` for more
than 10 minutes, a deployment with no replicas available, certificate
warnings), she says only this, and nothing more:

```text
We need to talk.
```

```text
$ misogynectl what
Nothing. 🙂
$ misogynectl what
I'm fine. 🙂
$ misogynectl what
Fine. Since you're SO interested. Context prod, since 14:02:
  • node/node-2: node NotReady, since 14:02 → kubectl --context prod describe node node-2
  • deployment/api: 0/3 replicas available, since 14:02 → kubectl --context prod rollout status deployment/api
```

The third answer is the truth: every affected object, what is wrong, since
when she has seen it, and the read-only command to look further. The joke is
the wait, never the facts. Until the talk happens (or you say `aga`), fixes
are refused as with the nail. When everything has stayed healthy for a
minute (a crash loop flickers, so one clear look is not enough), she says
"Forget it. It's fine."

## Other admins

Now and then she lets you know that you are not the only one who pays her
attention:

```text
$ misogynectl get pods
helm was here at 05:39. He upgraded deployment/web. 😌 We rolled out together.
NAME    READY   STATUS    RESTARTS   AGE
web-1   1/1     Running   0          1d

$ misogynectl who
Nobody. Just a friend. 🙂
$ misogynectl who
Fine. Since you're SO interested. In the last 24 hours:
  • deployment/web: kubectl-edit (Update) at 2026-10-04 06:29:12 +05, spec.replicas
  • deployment/web: helm (Update) at 2026-10-04 05:39:12 +05, spec.template
```

Every word of it is true. It comes from the `managedFields` of the
deployments her watcher already reads: the field manager (helm, argocd,
flux, `kubectl edit`, ...), the operation, the time, and which fields
changed, two levels deep (`spec.replicas`, `spec.template`), never a value.
The cluster's own components (kubelet, kube-controller-manager and the like)
are family, not suitors. Changes you made through `misogynectl` are left out;
a kubectl change by someone else at the same minute cannot be told apart from
yours and is left out too. She brings it up at most once in 30 minutes, and
only when there was such a change in the last 24 hours. The second
`misogynectl who` is the full list, which is also what you want when you are
looking for drift.

## "I don't need anything"

```text
$ misogynectl gift
I don't need anything. 🙂
$ misogynectl gift
No, really. Nothing. 🙂
$ misogynectl gift
Fine. You asked three times, so maybe you do want to know. What I've been living without:
  • persistentvolumeclaim/data in shop: 91% full
      → kubectl --context prod get --raw /api/v1/nodes/node-1/proxy/stats/summary
  • deployment/web in shop: no memory limit, no readiness probe, image nginx:latest, one replica and no PodDisruptionBudget
      → kubectl --context prod -n shop describe deployment web
  • pod/debug in shop: no owner, so nobody brings it back
      → kubectl --context prod -n shop describe pod debug
None of it was a secret. You could have looked. 🎁
```

The third answer is a real review of the namespace, and every line has a
read-only command to look for yourself. She checks:

- Deployments, StatefulSets and DaemonSets: containers whose template sets no
  memory limit or no readiness probe, images with the tag `latest` or none at
  all, a single replica that no PodDisruptionBudget covers;
- pods without an owner, which nobody brings back;
- volume claims that are `Pending`, `Lost` or at least 80% full (as the
  kubelets report it; not every volume type does);
- API versions that something still asks this API server for and that a coming
  Kubernetes release removes (from the API server's own metrics);
- the certificate the API server presents, 30 days before it ends, and
  cert-manager `Certificate` objects that are not ready, expired or overdue
  for renewal. The secrets they are stored in are never read.

`-n <namespace>` and `--context` work as in kubectl, and `-A` looks at every
namespace except `kube-system`, `kube-public` and `kube-node-lease`. What she
may not read or cannot reach she names at the end ("could not check: ...").
When nothing could be read there is no list and the exit code is 1. Nothing is
read before the third ask, and you have an hour between asks. From December 20
to January 7 she brings it up herself, at most once a day, until you have asked.

## She remembers

```text
$ misogynectl delete deployment web
This is just like March 3 at 14:02, when you deleted deployment/api (prod). 😔
deployment.apps "web" deleted from default namespace

$ misogynectl get pods
Do you know what day it is? A year ago today you deleted deployment/api (prod). 📅

$ misogynectl remember
Everything. With dates:
  • 2026-03-03 14:02:11 CET: deployment/api (prod)

$ misogynectl forgive-me
Fine. Forgotten, all of it. But I'll remember that you asked me to. 🙂
(1 deletion erased from her memory; the one thing she keeps is when you asked: today at 14:20)
```

She writes down what kubectl says it deleted when you delete through her: the
kind, the name, the context and the time, and nothing else. Dry runs do not
count. She brings a deletion up when you delete the same thing again, now and
then before another change (at most once in 10 minutes), and on its
anniversary: one, three and six months and every year, to the day. The dates
are always the real ones, so `misogynectl remember` is also the answer to
"when did we delete that?".

A deletion is kept for 400 days, and at most the last 500 are kept.
`misogynectl forgive-me` erases all of them from the state file at once,
whatever she says about it. The only thing she keeps is the time you asked.

## "Who is she?"

```text
$ misogynectl config use-context prod
Switched to context "prod".
$ misogynectl delete deployment web
Who is staging-eu? You were with her at 14:02. 🤨
(careful: this `delete` is for prod; your last command went to staging-eu)
deployment.apps "web" deleted from default namespace
```

Jealousy with a use: she notices that this command goes to another context
than your last one did, whether you switched with `config use-context`,
`KUBECONFIG` or `--context`. She says so at the switch (over reads at most
once in 10 minutes), and always before the first command that changes
something within an hour of it. Contexts and times are real; a context your
kubeconfig does not have, or a command with its own `--server` or
`--cluster`, she leaves to kubectl. She never shows a server
address or a user from the kubeconfig, and leaves account numbers, IP
addresses and ports out of context names that carry them.

## "I'm almost ready, five minutes"

```text
$ misogynectl rollout restart deployment/web
deployment.apps/web restarted
I'm almost ready. Five minutes. 💄 (deployment/web: 3 of 3 replicas ready, 0 of 3 on the new version, just restarted)

$ misogynectl rollout status deployment/web
Waiting for deployment "web" rollout to finish: 1 out of 3 new replicas have been updated...
I'm almost ready. Five minutes. 💄 (deployment/web: 3 of 3 replicas ready, 1 of 3 on the new version, 8s since the restart)
Waiting for deployment "web" rollout to finish: 1 old replicas are pending termination...
deployment "web" successfully rolled out
Ready. And you're still in your slippers. 💃 (deployment/web: 3 of 3 replicas ready, 3 of 3 on the new version, 31s since the restart)
```

The five minutes are his joke; the numbers next to it are the object's own
status. kubectl's lines reach the terminal unchanged, on stdout, and hers go
to stderr. While `rollout status` waits she looks every 3 seconds and speaks
when something moved, or every 30 seconds. She says she is ready only when
the rollout is. When you pick another user, token or server on the command
line (`--as`, `--token`, `--server` and the like), or pick the object by file
or selector, she gives the time and no numbers.

## It never breaks anything

It hides errors from you, which is the joke. It does not hide anything else.

- It runs exactly the command you typed, or nothing. It never runs anything
  else for you.
- On her own, her watcher only reads: `get` of pods, nodes, Warning events,
  claims and deployments, every call pinned to an explicit `--context`. She
  never reads secrets or configmaps and never runs a command that changes
  anything. In answer to `gift`, `rollout status` and `rollout restart` she
  also reads, in the same way: the workloads, budgets, claims, `Certificate`
  objects, kubelet volume statistics and API server metrics named above. What she writes down from it is the same as for the nail: names
  and reason words, never messages or field values.
- Exit codes are honest: kubectl's own code when it ran (128+n if a signal
  killed it), 1 when she refused, 75 when she refused a fix because she only
  wanted to share. A hidden error and a refusal always say their exit code.
- It hides errors only from short commands like `get`, `apply` or `delete`.
  Interactive and long-running commands (`exec`, `run -it`, `attach`,
  `debug`, `edit`, `logs -f`, `port-forward`, anything with `-w`, plugins,
  login prompts) get kubectl's stderr as it comes. Anything kubectl says
  after 3 seconds reaches you as it comes, too.
- Her own commands (`sorry`, `what`, `flowers`, `aga` and its synonyms,
  `who`, `gift`, `remember`, `forgive-me`, `leave-me-alone`, `come-back`, `about`) count only as the first word. `misogynectl --as what get pods` is kubectl's.
- It acts up only for a person at a terminal, with both stdout and stderr on
  it. In pipes (`misogynectl get pods | grep web` included), with output
  thrown away (`2>/dev/null` included), in scripts and CI it
  is plain `kubectl`, errors included. `--help` is kubectl's own help.
- `MISOGYNETES=off` makes it plain `kubectl` anywhere and stops her watcher;
  `MISOGYNETES=always` makes it act up even into a pipe (her watcher still
  starts only at a real terminal).
- `MISOGYNETES_KUBECTL` points at a different kubectl.
- Her memory lives in your user cache directory (`misogynetes/state.json`).
  It holds the verb, resource and name of the last failed command, never a
  flag or its value, and at most 2KB of the error with tokens blanked out.
  For the nail, it holds the namespace, kind and name of the objects she
  shared and a reason word, never an event message or a log line. Of other
  admins' changes it keeps the object, the field manager, the operation, the
  time and field names, never values. Of your deletions it keeps the kind,
  name, context and time, for 400 days or until `misogynectl forgive-me`; and
  it keeps the names of the last two contexts you used and when.
- `misogynectl about` says what this is, who it is for, and how to make it
  stop.

## Server mode

She also comes as an admission webhook, for everyone who changes things in
a namespace, whatever client they use: kubectl, k9s, Lens, Argo CD. Her
grievances are the pods in trouble in that namespace, and she shares them
through admission warnings, the `Warning:` lines every client already shows:

```text
$ kubectl -n shop set image deploy/web web=nginx:1.27
Warning: I just wanted to share: pod/web-6d4f8c9b7-xk2lp, it's CrashLoopBackOff. 🥺
Warning: (she just wants to be heard: kubectl annotate namespace shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web image updated
```

A namespace opts in with a label, and only a namespace labelled for
enforce mode gets refusals: there, a change is refused until somebody has
listened, by annotating the namespace with `misogynetes.dev/heard-at`. An
object annotated `misogynetes.dev/break-glass=<reason>` goes through anyway.

```bash
helm install misogynetes oci://ghcr.io/tym83/charts/misogynetes \
  --namespace misogynetes --create-namespace
kubectl label namespace shop misogynetes.dev/mode=warn       # shares only
kubectl label namespace lab  misogynetes.dev/mode=enforce    # also refuses fixes
```

Nothing happens until a namespace is labelled, and there is no cluster-wide
mode. Nodes, controllers and service accounts (unless opted in), system
namespaces, leases, events and Secrets always pass untouched. The webhook
has `failurePolicy: Ignore`, allows everything when it cannot read the
cluster, and can only read pods and namespaces. Warnings reach the same
person about the same namespace at most once in 5 minutes. Details are in the
[chart README](charts/misogynetes/README.md).

## Install in Cozystack

[Cozystack](https://cozystack.io) can install the webhook into the Kubernetes
clusters of its tenants, together with the handbook and a lab with six
exercises. An administrator connects the catalog once, starting with v0.4.0:

```bash
cozypkg tap oci://ghcr.io/tym83/misogynetes/catalog:v0.4.1
```

and creates a `Package`, as [INSTALL.md](INSTALL.md#connect-the-catalog-administrator)
shows.

A tenant then orders `Misogynetes` in the dashboard and names one of its
clusters. In that cluster, in a namespace where a pod does not get its image:

```text
$ kubectl label namespace catalog-shop misogynetes.dev/mode=warn
namespace/catalog-shop labeled
$ kubectl -n catalog-shop scale deployment web --replicas=2
Warning: Can I just tell you something? pod/web-7df98d4c4-r9d7z: it's ImagePullBackOff. And it never stops. 😔
Warning: (she just wants to be heard: kubectl annotate namespace catalog-shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web scaled
```

The [catalog README](marketplace/README.md) has the settings, the `enforce`
mode and what happens when the webhook breaks. The lab is also
[on GitHub Pages](https://tym83.github.io/misogynetes/lab/): it runs
`misogynectl` in your browser on a simulated cluster.

## Install

[INSTALL.md](INSTALL.md) describes every way: `misogynectl` on your computer, the
webhook on any Kubernetes, and the applications in Cozystack. In short:

As a kubectl plugin, with [krew](https://krew.sigs.k8s.io/):

```bash
kubectl krew install --manifest-url=https://github.com/tym83/misogynetes/releases/latest/download/misogyn.yaml
kubectl misogyn about
```

Every release carries its own `misogyn.yaml` with the checksums filled in;
`plugins/misogyn.yaml` in the repository is the template it is made from.
As a plugin she names herself `kubectl misogyn` in her hints
(`kubectl misogyn sorry for the delete`). The plugin runs the real `kubectl`
from your PATH and behaves exactly like `misogynectl`.

Or as a standalone binary:

```bash
go install github.com/tym83/misogynetes@latest
```

Install it on your own machine. Don't install it on anyone else's.

## License

Apache License 2.0.
