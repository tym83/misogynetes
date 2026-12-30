import { MemoryFS, Shell, load } from './shell.js';
import { exercises, project } from './exercises.js';

const $ = (id) => document.getElementById(id);
const store = {
  key: `${project.tool}-lab-done`,
  done() {
    try { return JSON.parse(localStorage.getItem(this.key)) ?? []; } catch { return []; }
  },
  add(id) {
    try { localStorage.setItem(this.key, JSON.stringify([...new Set([...this.done(), id])])); } catch { /* private mode */ }
  },
};

let exercise;
let shell;
let busy = false;
let past = [];
let at = 0;

// --- the text of an exercise: `code` in it; a command can be put on the prompt ---

function rich(target, text) {
  target.replaceChildren(...text.split('`').map((part, i) => {
    if (i % 2 === 0) return document.createTextNode(part);
    const code = document.createElement('code');
    if (!new RegExp(`^(${shell.names().join('|')}|[A-Z_]+=\\S+)\\s`).test(part)) {
      code.textContent = part;
      return code;
    }
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = part;
    button.title = 'Put it on the command line';
    button.addEventListener('click', () => { $('line').value = part; $('line').focus(); });
    code.append(button);
    return code;
  }));
}

// --- the terminal ---

const styles = { '3;36': 'voice', 35: 'voice', 3: 'voice', 2: 'dim', 7: 'marked' };

// append shows output; the program's colors become classes.
function append(text) {
  const screen = $('screen');
  for (const part of text.split(/(?=\u001b\[)/)) {
    const [, style, rest] = /^\u001b\[([\d;]*)m([\s\S]*)$/.exec(part) ?? [null, '', part];
    if (!rest) continue;
    const span = document.createElement('span');
    span.textContent = rest;
    if (styles[style]) span.className = styles[style];
    screen.append(span);
  }
  screen.scrollTop = screen.scrollHeight;
}

function setBusy(value) {
  busy = value;
  for (const id of ['check', 'reset']) $(id).disabled = value;
  $('terminal').setAttribute('aria-busy', String(value));
}

async function enter(line) {
  if (busy || !line.trim()) return;
  setBusy(true);
  past.push(line);
  at = past.length;
  $('line').value = '';
  append(`\u001b[0m$ ${line}\n`);
  $('screen').lastChild.className = 'typed';
  if (line.trim() === 'clear') $('screen').replaceChildren();
  try {
    const { code } = await shell.run(line, append);
    if (code !== 0) append(`\u001b[2m(exit code ${code})\u001b[0m\n`);
  } catch (err) {
    append(`${err}\n`);
  }
  setBusy(false);
  $('verdict').textContent = '';
}

// complete finishes the word before the cursor: a command or a file.
function complete(value) {
  const words = value.split(' ');
  const last = words.pop();
  const names = words.length ? [...shell.fs.nodes.keys()].map((p) => p.replace(`${shell.fs.cwd}/`, '')).filter((p) => !/^[/.]/.test(p)) : shell.names();
  const found = names.filter((n) => n.startsWith(last)).sort((a, b) => a.length - b.length);
  return last && found.length ? [...words, found[0]].join(' ') : value;
}

// --- the exercise ---

function showFiles() {
  const names = Object.keys(exercise.files ?? {});
  $('files').hidden = names.length === 0;
  $('file').replaceChildren(...names.map((n) => new Option(n, n)));
  openFile();
}

function openFile() {
  $('editor').value = shell.fs.read($('file').value) ?? '';
}

function showList() {
  const done = store.done();
  $('exercises').replaceChildren(...exercises.map((e, i) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = `${i + 1}. ${e.title}`;
    button.classList.toggle('done', done.includes(e.id));
    if (done.includes(e.id)) button.setAttribute('aria-label', `${i + 1}. ${e.title}, done`);
    if (e === exercise) button.setAttribute('aria-current', 'step');
    button.addEventListener('click', () => { location.hash = e.id; $('title').focus(); });
    const item = document.createElement('li');
    item.append(button);
    return item;
  }));
}

async function begin() {
  exercise = exercises.find((e) => `#${e.id}` === location.hash) ?? exercises[0];
  setBusy(true);
  const now = new Date();
  const mine = exercise;
  const own = new Shell(project, new MemoryFS({ ...project.files(now), ...exercise.files, ...exercise.state?.(now) }, project.home));
  shell = own;
  $('title').textContent = exercise.title;
  rich($('goal'), exercise.goal);
  $('steps').replaceChildren(...exercise.steps.map((s) => {
    const item = document.createElement('li');
    rich(item, s);
    return item;
  }));
  $('verdict').textContent = '';
  $('screen').replaceChildren();
  past = [];
  at = 0;
  showList();
  showFiles();
  try {
    if (!begin.loaded) append('Loading the program…\n');
    await load('tool.wasm');
    begin.loaded = true;
    for (const line of mine.setup ?? []) await own.run(line);
    if (shell !== own) return;
    $('screen').replaceChildren();
    append(`\u001b[2m${project.welcome}\u001b[0m\n`);
    document.body.dataset.ready = mine.id;
  } catch (err) {
    append(`The program could not be loaded: ${err.message}\n`);
  }
  if (shell === own) setBusy(false);
}

// lab is what a check may look at. It works on a copy, so a check changes
// nothing and what it finds is the state the learner left.
function lab() {
  const copy = shell.clone();
  return {
    sh: (line) => copy.run(line),
    read: (path) => copy.fs.read(path),
    json: (path) => { try { return JSON.parse(copy.fs.read(path)); } catch { return null; } },
    // fresh is the exercise as it was in the beginning.
    fresh: () => new Shell(project, new MemoryFS({ ...project.files(new Date()), ...exercise.files }, project.home)),
    get: async (what, context) => {
      const { code, out } = await copy.run(`kubectl get ${what} -o json --show-managed-fields${context ? ` --context ${context}` : ''}`);
      return code === 0 ? JSON.parse(out) : null;
    },
  };
}

async function check() {
  if (busy) return;
  setBusy(true);
  const verdict = $('verdict');
  verdict.className = '';
  verdict.textContent = 'Checking…';
  let problem;
  try {
    problem = await exercise.check(lab());
  } catch (err) {
    problem = `The check itself failed: ${err.message}`;
  }
  verdict.className = problem ? 'bad' : 'ok';
  verdict.textContent = problem || `Done. ${exercise.done}`;
  if (!problem) {
    store.add(exercise.id);
    showList();
  }
  setBusy(false);
}

document.querySelector('h1').textContent = project.title;
$('lead').textContent = project.lead;
$('links').replaceChildren(...project.links.map(([text, href]) => Object.assign(document.createElement('a'), { textContent: text, href })));
$('prompt').addEventListener('submit', (e) => { e.preventDefault(); enter($('line').value); });
$('line').addEventListener('keydown', (e) => {
  if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
    e.preventDefault();
    at = Math.max(0, Math.min(past.length, at + (e.key === 'ArrowUp' ? -1 : 1)));
    $('line').value = past[at] ?? '';
  } else if (e.key === 'Tab' && !e.shiftKey && $('line').value) {
    const full = complete($('line').value);
    if (full !== $('line').value) {
      e.preventDefault();
      $('line').value = full;
    }
  }
});
$('screen').addEventListener('click', () => { if (!String(getSelection())) $('line').focus({ preventScroll: true }); });
$('file').addEventListener('change', openFile);
$('editor').addEventListener('input', () => shell.fs.write($('file').value, $('editor').value));
$('check').addEventListener('click', check);
$('reset').addEventListener('click', begin);
window.addEventListener('hashchange', begin);
begin();
