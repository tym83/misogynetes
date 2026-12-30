// The exercises of the Misogynetes lab. Each check looks at what the learner
// left behind: the objects in the simulated clusters and her memory of him.
// It returns what is still wrong, or nothing.

const memory = '.cache/misogynetes/state.json';
const minute = 60 * 1000;
const day = 24 * 60 * minute;
const ago = (now, ms) => new Date(now - ms).toISOString();

// her is a state file on the first day of what he calls her cycle.
const her = (now, state = {}) => ({
  [memory]: JSON.stringify({ installed: now.toISOString(), offset: 0, mood: 0, asked: 0, bannerShown: true, ...state }),
});

export const project = {
  tool: 'misogynectl',
  plugin: 'misogyn',
  title: 'Misogynetes lab',
  lead: 'Six exercises with misogynectl, a kubectl that behaves the way misogynists think women behave. It was built as a punishment for them, and the punishment is having to work with it. The commands are those of the repository, compiled to WebAssembly. The kubectl and the clusters behind them are simulated in this page, and so is the time that "sleep" lets pass.',
  links: [['Handbook', '../handbook/'], ['Source', 'https://github.com/tym83/misogynetes']],
  welcome: 'misogynectl and kubectl work here. "help" lists the rest. When she refuses a command, type it again.',
  help: 'misogynectl     kubectl, the way he thinks she is\nkubectl         kubectl',
  home: '/home/you',
  // She acts up only at a terminal, and a browser is not one for her.
  on: { MISOGYNETES: 'always' },
  off: { MISOGYNETES: 'off' },
  clock: 'MISOGYNETES_NOW',
  files: (now) => ({
    '.kube/config': `apiVersion: v1
kind: Config
current-context: prod
contexts:
- name: prod
  context: {cluster: prod, namespace: shop}
- name: staging-eu
  context: {cluster: staging-eu, namespace: shop}
clusters:
- name: prod
  cluster: {server: "http://prod.example:8080"}
- name: staging-eu
  cluster: {server: "http://staging-eu.example:8080"}
`,
    '/clusters/prod.json': cluster(''),
    '/clusters/staging-eu.json': cluster(''),
    ...her(now),
  }),
};

function cluster(seed, more = {}) {
  return JSON.stringify({
    seed: `apiVersion: v1
kind: Namespace
metadata: {name: shop}
---
apiVersion: v1
kind: Node
metadata: {name: node-1}
---
apiVersion: v1
kind: Node
metadata: {name: node-2}
---
${seed}`,
    objects: null, revision: 0, ...more,
  });
}

const app = (name, { replicas = 1, image = `ghcr.io/shop/${name}:1.4.2` } = {}) => `apiVersion: apps/v1
kind: Deployment
metadata:
  name: ${name}
  namespace: shop
spec:
  replicas: ${replicas}
  selector:
    matchLabels: {app: ${name}}
  template:
    metadata:
      labels: {app: ${name}}
    spec:
      containers:
      - name: ${name}
        image: ${image}
`;
const all = (...docs) => docs.join('---\n');
const recall = (lab) => lab.json(memory) ?? {};
// clock is the time as she writes it down: local.
const clock = (iso) => {
  const t = new Date(iso);
  const [m, d, h, min] = [t.getMonth() + 1, t.getDate(), t.getHours(), t.getMinutes()].map((n) => String(n).padStart(2, '0'));
  return `${t.getFullYear()}-${m}-${d} ${h}:${min}`;
};
const courierGone = (now) => ago(now, 3 * day);

const shop = `${app('web', { image: 'nginx:latest' })}        volumeMounts:
        - name: data
          mountPath: /usr/share/nginx/html
      volumes:
      - name: data
        persistentVolumeClaim:
          claimName: data
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: data
  namespace: shop
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 100Gi
`;

const debug = `apiVersion: v1
kind: Pod
metadata: {name: debug, namespace: shop}
spec:
  containers:
  - name: debug
    image: busybox:1.37
`;

export const exercises = [
  {
    id: 'sorry',
    title: 'Everything\'s fine',
    goal: 'You wanted three replicas of `deployment/checkout`, and the command failed a moment ago. She said "Everything\'s fine." and has been upset since. Find out what failed, finish the job, and apologize for the right thing.',
    steps: [
      'Run `misogynectl what` until she tells you. The third answer is the real error from kubectl.',
      'Do what you meant to do. While she is upset she refuses about half of your commands; the exit code is 1 when nothing ran.',
      'Run `misogynectl sorry`. An empty apology is not enough: `misogynectl sorry for WHAT` has to name the command that failed.',
    ],
    state: (now) => ({
      '/clusters/prod.json': cluster(app('checkout')),
      ...her(now, {
        bannerShown: false, mood: 1, grudge: 'scale deployment/chekcout', grudgeAt: ago(now, 2 * minute),
        lastError: 'Error from server (NotFound): deployments.apps "chekcout" not found',
      }),
    }),
    done: 'The error was a typo. He would have called it a mood.',
    async check(lab) {
      const d = await lab.get('deployment checkout');
      if (!d) return 'deployment/checkout is gone. Start over to get it back.';
      if (d.spec.replicas !== 3) return `deployment/checkout still runs ${d.spec.replicas} of the 3 replicas you wanted.`;
      const { mood, grudge } = recall(lab);
      if (mood) return `She is still upset about "${grudge}". Apologize for that.`;
      return '';
    },
  },
  {
    id: 'nail',
    title: 'It\'s not about the nail',
    goal: 'The pod of `deployment/api` is in a crash loop, and she wants to talk about it. The database it waits for will be up in a few minutes. Do not fix anything: listen, and let it sort itself out.',
    steps: [
      'Run `misogynectl logs deployment/api` to see that waiting is the right thing to do.',
      'Run `misogynectl aga`. It means "uh-huh". No kubectl runs, and she knows that you heard.',
      'Run `sleep 20m`, then `misogynectl get pods`.',
    ],
    state: (now) => ({
      '/clusters/prod.json': cluster(app('api'), {
        crashes: { 'shop/api': {
          from: ago(now, 0), until: ago(now, -10 * minute),
          log: 'connecting to database db.shop.svc:5432\ndatabase is restoring from a snapshot, ready in 8 minutes\nerror: giving up',
        } },
      }),
    }),
    // The pod starts now and has been crashing for three minutes when he looks.
    setup: ['kubectl get pods', 'sleep 3m', 'MISOGYNETES_SEED=5 misogynectl get pods'],
    done: 'The pod runs, nobody touched it, and she was heard.',
    async check(lab) {
      const { shared = [], installed } = recall(lab);
      const d = await lab.get('deployment api');
      const pod = (await lab.get('pods'))?.items?.[0];
      const untouched = d && d.metadata.generation === 1 && pod
        && new Date(pod.metadata.creationTimestamp) - new Date(installed) < 2 * minute;
      if (!untouched) return 'You fixed it. Start over, and this time only listen.';
      const { out } = await lab.sh('date');
      if (new Date(out.replace(/\(.*/, '')) - new Date(installed) > day) return 'A whole day went by, and she gave up on being heard. Start over.';
      if (shared.some((s) => !s.heard)) return 'She still wants to be heard about it.';
      if (!pod.status.containerStatuses[0].ready) return 'She was heard. The pod needs a few more minutes.';
      if (shared.some((s) => s.object.includes('/pod/'))) return 'It has sorted itself out, but she has not seen that yet: her last look at the pod was before.';
      return '';
    },
  },
  {
    id: 'refused',
    title: 'The refused delete',
    goal: '`deployment/banner` advertises a sale that is over, and it has been crashing for days. It should go. Delete it with `misogynectl` and leave her nothing to sulk about.',
    steps: [
      'Run `misogynectl delete deployment banner`. She refuses, nothing runs, and the exit code is 75.',
      'The same command again within two minutes would run, and she would sulk about it. Listen instead: `misogynectl aga`.',
      'Run the delete again.',
    ],
    state: (now) => ({
      '/clusters/prod.json': cluster(all(app('banner'), app('web', { replicas: 2 })), {
        crashes: { 'shop/banner': { from: ago(now, 3 * day), until: ago(now, -365 * day), log: 'error: the sale ended' } },
      }),
    }),
    setup: ['kubectl get pods', 'sleep 3m', 'MISOGYNETES_SEED=5 misogynectl get pods'],
    done: 'The deployment is gone, and there is nothing left to talk about.',
    async check(lab) {
      if (!await lab.get('deployment web')) return 'deployment/web had to stay. Start over to get it back.';
      if (await lab.get('deployment banner')) return 'deployment/banner is still there.';
      const { deletions = [], sulking, shared = [] } = recall(lab);
      if (!deletions.some((d) => d.name === 'banner')) return 'It is gone, but not through her: she knows of no deletion. Start over and use misogynectl.';
      if (sulking) return 'You insisted, and she is sulking about it. One word ends that.';
      if (shared.length) return 'She still has something on her mind.';
      return '';
    },
  },
  {
    id: 'who',
    title: 'Who is she?',
    goal: 'Delete `deployment/old-web` in `staging-eu`, where you were a few minutes ago. The one in `prod` serves customers and has to stay.',
    steps: [
      'Run `misogynectl get deployments`. She notices which cluster this goes to, and that it is not the last one.',
      'Pick the right cluster: `misogynectl config use-context staging-eu`, or `--context staging-eu` on the command itself.',
      'Delete `deployment/old-web` there. Her question comes with the name of the cluster that the command is for, but it does not stop the command.',
    ],
    state: (now) => ({
      '/clusters/prod.json': cluster(all(app('old-web', { replicas: 3 }), app('web', { replicas: 3 }))),
      '/clusters/staging-eu.json': cluster(all(app('old-web'), app('web'))),
      ...her(now, { with: { context: 'staging-eu', at: ago(now, 6 * minute) } }),
    }),
    done: 'His jealousy joke is a check for the wrong cluster, and you were about to need one.',
    async check(lab) {
      if (!await lab.get('deployment old-web', 'prod')) return 'deployment/old-web is gone from prod. That was the wrong cluster. Start over.';
      if (!await lab.get('deployment web', 'staging-eu') || !await lab.get('deployment web', 'prod')) return 'deployment/web had to stay in both clusters. Start over.';
      if (await lab.get('deployment old-web', 'staging-eu')) return 'deployment/old-web is still in staging-eu.';
      return '';
    },
  },
  {
    id: 'remember',
    title: 'She remembers',
    goal: 'The newsletter stopped after somebody deleted something in `prod`. Three backups are left and `ticket.txt` has the time. Let her remember what it was, put back only that, and then ask her to forget.',
    steps: [
      'Run `cat ticket.txt` and `misogynectl remember`. She keeps the kind, the name, the cluster and the time of every deletion that went through her.',
      'Apply the one file that fits, for example `misogynectl apply -f backup/heron.yaml`.',
      'Run `misogynectl forgive-me`. It erases all her deletions, so do it last.',
    ],
    files: Object.fromEntries(['courier', 'heron', 'magpie'].map((n) => [`backup/${n}.yaml`, app(n)])),
    state: (now) => ({
      'ticket.txt': `The newsletter has not gone out since ${clock(courierGone(now))}.\nSomebody deleted something in prod that minute. We do not know what.\n`,
      '/clusters/prod.json': cluster(app('web', { replicas: 2 })),
      ...her(now, {
        installed: ago(now, 28 * day),
        deletions: [
          { kind: 'deployment', name: 'heron', context: 'prod', at: ago(now, 19 * day) },
          { kind: 'deployment', name: 'magpie', context: 'staging-eu', at: ago(now, 3 * day + 4 * minute) },
          { kind: 'deployment', name: 'courier', context: 'prod', at: courierGone(now) },
        ],
      }),
    }),
    done: 'The newsletter is back. The only date she still keeps is the one when you asked her to forget.',
    async check(lab) {
      const { items = [] } = await lab.get('deployments', 'prod') ?? {};
      const names = items.map((d) => d.metadata.name);
      if (names.includes('heron') || names.includes('magpie')) return 'Something came back to prod that has nothing to do with the newsletter. Delete it again.';
      if (!names.includes('courier')) return 'The deployment that sent the newsletter is not in prod.';
      const { deletions = [], askedToForget } = recall(lab);
      if (deletions.length || !askedToForget) return `She still remembers ${deletions.length === 1 ? 'one deletion' : `${deletions.length} deletions`}.`;
      return '';
    },
  },
  {
    id: 'gift',
    title: '"I don\'t need anything"',
    goal: 'Her wish list is a review of the namespace. Give her everything on it, until the third answer is that she really does not need anything.',
    steps: [
      'Run `misogynectl gift` three times. The third answer is the list.',
      'Edit `shop.yaml` and apply it with `kubectl apply -f shop.yaml`: pin the image, for example to `nginx:1.29-alpine`, and add a memory limit, a readiness probe and a second replica.',
      'The volume needs more room: anything under 80 percent full is fine. Nobody uses the pod called debug any more.',
      'Ask her three times again.',
    ],
    files: { 'shop.yaml': shop },
    state: () => ({ '/clusters/prod.json': cluster(all(shop, debug), { used: { 'shop/data': 91 } }) }),
    done: 'You looked, and there is nothing left to wish for.',
    async check(lab) {
      if (!await lab.get('deployment web') || !await lab.get('pvc data')) return 'She did not wish for less: deployment/web and its volume claim have to stay.';
      let out = '';
      for (let i = 0; i < 4 && !/🎁|took care|see from here|no list/.test(out); i++) out = (await lab.sh('misogynectl gift')).err;
      const wish = /• ([^\u001b\n]*)/.exec(out);
      if (wish) return `She could still use something. ${wish[1]}.`;
      return out.includes('You took care of it') ? '' : 'She could not read the namespace.';
    },
  },
];
