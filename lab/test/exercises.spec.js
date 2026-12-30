// Every check has to fail for the wrong answers and pass for the right one.
import { expect, test } from '@playwright/test';
import { Lab } from './lab.js';

let lab;
test.beforeEach(({ page }) => { lab = new Lab(page); });
test.afterEach(() => { expect(lab.problems).toEqual([]); });

// insist types a command until she runs it: in a mood she refuses some, and
// says so with exit code 1. It returns all that she said on the way: a warning
// comes once, and it can come with a refusal.
async function insist(line) {
  let all = '';
  for (let i = 0; i < 40; i++) {
    const out = await lab.run(line);
    all += out;
    if (!out.includes('(exit code 1)')) return all;
  }
  throw new Error(`she never ran ${line}`);
}

test('sorry: the job is done and the apology names it', async () => {
  await lab.open('sorry');
  await lab.fails(/1 of the 3 replicas/);
  expect(await lab.run('misogynectl what')).not.toContain('NotFound');
  await lab.run('misogynectl what');
  expect(await lab.run('misogynectl what')).toContain('deployments.apps "chekcout" not found');
  await insist('misogynectl scale deployment/checkout --replicas=3');
  await lab.fails(/still upset about "scale/);
  await lab.run('misogynectl sorry');
  await lab.run('misogynectl flowers');
  await lab.run('misogynectl sorry for being late');
  await lab.fails(/still upset/);
  expect(await lab.run('misogynectl sorry for the scale')).toContain('Mood restored');
  await lab.passes();
});

test('nail: listening is enough', async () => {
  await lab.open('nail');
  await lab.fails(/still wants to be heard/);
  expect(await lab.run('misogynectl logs deployment/api')).toContain('restoring from a snapshot');
  expect(await lab.run('misogynectl delete pod nope')).toContain('(exit code 75)');
  await lab.run('misogynectl aga');
  await lab.fails(/few more minutes/);
  await lab.run('sleep 20m');
  await lab.fails(/has not seen that yet/);
  expect(await insist('misogynectl get pods')).toContain('Thanks for listening');
  await lab.passes();
});

test('nail: a fix is not listening', async () => {
  await lab.open('nail');
  await lab.run('misogynectl aga');
  await insist('misogynectl delete pod -l app=api');
  await lab.run('sleep 20m');
  await insist('misogynectl get pods');
  await lab.fails(/You fixed it/);
});

test('nail: a restart is not listening either', async () => {
  await lab.open('nail');
  await lab.run('kubectl rollout restart deployment/api');
  await lab.fails(/You fixed it/);
});

test('refused: she listens to a delete after "aga"', async () => {
  await lab.open('refused');
  await lab.fails(/still there/);
  expect(await lab.run('misogynectl delete deployment banner')).toContain('(exit code 75)');
  await lab.fails(/still there/);
  await lab.run('misogynectl aga');
  expect(await insist('misogynectl delete deployment banner')).toContain('deleted');
  await lab.passes();
});

test('refused: insisting works, and she sulks', async () => {
  await lab.open('refused');
  await lab.run('misogynectl delete deployment banner');
  expect(await lab.run('misogynectl delete deployment banner')).toContain('deleted');
  await lab.fails(/sulking/);
  await lab.run('misogynectl aga');
  await lab.passes();
});

test('refused: going around her is not an answer', async () => {
  await lab.open('refused');
  await lab.run('kubectl delete deployment banner');
  await lab.fails(/not through her/);
});

test('who: only staging loses the deployment', async () => {
  await lab.open('who');
  await lab.fails(/still in staging-eu/);
  expect(await insist('misogynectl get deployments')).toContain('staging-eu');
  expect(await insist('misogynectl delete deployment old-web --context staging-eu')).toContain('this `delete` is for staging-eu');
  await lab.passes();
});

test('who: the wrong cluster is noticed', async () => {
  await lab.open('who');
  expect(await insist('misogynectl delete deployment old-web')).toContain('is for prod');
  await lab.fails(/wrong cluster/);
});

test('remember: the right object comes back, then she forgets', async () => {
  await lab.open('remember');
  await lab.fails(/not in prod/);
  const [when] = /\d{4}-\d\d-\d\d \d\d:\d\d/.exec(await lab.run('cat ticket.txt'));
  const all = await lab.run('misogynectl remember');
  expect(all.split('\n').filter((l) => l.includes(when))).toEqual([expect.stringContaining('deployment/courier (prod)')]);
  await lab.run('kubectl apply -f backup/heron.yaml');
  await lab.fails(/nothing to do with the newsletter/);
  await lab.run('kubectl delete deployment heron');
  await insist('misogynectl apply -f backup/courier.yaml');
  await lab.fails(/still remembers 3 deletions/);
  await lab.run('misogynectl forgive-me');
  await lab.passes();
});

test('gift: every wish comes true', async () => {
  await lab.open('gift');
  await lab.fails(/persistentvolumeclaim\/data in shop: 91% full/);
  for (let i = 0; i < 2; i++) await lab.run('misogynectl gift');
  const list = await lab.run('misogynectl gift');
  for (const wish of ['no memory limit', 'no readiness probe', 'nginx:latest', 'one replica', 'pod/debug', '91% full']) expect(list).toContain(wish);

  await lab.edit('shop.yaml', (t) => t.replace('replicas: 1', 'replicas: 2').replace('nginx:latest', 'nginx:1.29-alpine').replace('100Gi', '150Gi'));
  await lab.run('kubectl apply -f shop.yaml');
  await lab.run('kubectl delete pod debug');
  await lab.fails(/no memory limit, no readiness probe\./);
  await lab.edit('shop.yaml', (t) => t.replace('        volumeMounts:', '        resources: {limits: {memory: 128Mi}}\n        readinessProbe: {httpGet: {path: /, port: 80}}\n        volumeMounts:'));
  await lab.fails(/no memory limit/); // the file is right, the cluster is not
  await lab.run('kubectl apply -f shop.yaml');
  await lab.passes();
  // Deleting what she complains about is not a gift.
  await lab.run('kubectl delete deployment web');
  await lab.fails(/did not wish for less/);
});
