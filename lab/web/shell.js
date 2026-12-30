// The lab's shell: it reads a command line and runs the project's own
// program, compiled to WebAssembly, on the files of the exercise.
import { MemoryFS } from './fs.js';

let compiled;

// load compiles the program once; every command is a new instance of it, as
// every command in a terminal is a new process.
export function load(url) {
  compiled ??= (async () => {
    const response = await fetch(url);
    if (!response.ok) throw new Error(`${url}: HTTP ${response.status}`);
    return WebAssembly.compile(await response.arrayBuffer());
  })();
  return compiled;
}

// split breaks a line into commands of words. Quotes work as in sh; there
// are no pipes, redirections or substitutions.
export function split(line) {
  const commands = [[]];
  let word = null;
  let quote = '';
  const end = () => {
    if (word !== null) commands.at(-1).push(word);
    word = null;
  };
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (quote) {
      if (c === quote) quote = '';
      else word += c;
    } else if (c === '"' || c === "'") {
      quote = c;
      word ??= '';
    } else if (c === '\\' && i + 1 < line.length) {
      word = (word ?? '') + line[++i];
    } else if (/\s/.test(c)) {
      end();
    } else if (c === '#' && word === null) {
      break;
    } else if (c === ';' || (c === '&' && line[i + 1] === '&')) {
      end();
      if (c === '&') i++;
      commands.push(c === '&' ? Object.assign([], { onlyIfOk: true }) : []);
    } else if ('|<>&`'.includes(c)) {
      throw new Error(`this shell has no "${c}"; run the commands one by one`);
    } else {
      word = (word ?? '') + c;
    }
  }
  if (quote) throw new Error(`a ${quote} is not closed`);
  end();
  return commands.filter((words) => words.length);
}

let running = Promise.resolve();

export class Shell {
  // project: { tool, plugin, on, off, clock }, see project.js.
  constructor(project, fs, { ahead = 0, env = {} } = {}) {
    Object.assign(this, { project, fs, ahead, env });
  }

  clone() {
    return new Shell(this.project, this.fs.clone(), { ahead: this.ahead, env: { ...this.env } });
  }

  // now is the time of the exercise: the real one, plus what "sleep" added.
  now() {
    return new Date(Date.now() + this.ahead);
  }

  names() {
    return [this.project.tool, 'kubectl', 'cat', 'ls', 'export', 'help', 'clear', ...(this.project.clock ? ['sleep', 'date'] : [])];
  }

  // run runs a line and returns { code, out, err }. print(text, stream) gets
  // the output as it comes.
  async run(line, print = () => {}) {
    const result = { code: 0, out: '', err: '' };
    const write = (text, stream) => {
      result[stream] += text;
      print(text, stream);
    };
    let commands;
    try {
      commands = split(line);
    } catch (err) {
      write(`sh: ${err.message}\n`, 'err');
      return { ...result, code: 2 };
    }
    for (const words of commands) {
      if (words.onlyIfOk && result.code !== 0) continue;
      result.code = await this.command(words, write);
    }
    return result;
  }

  async command(words, write) {
    const env = {};
    while (/^[A-Za-z_]\w*=/.test(words[0] ?? '')) {
      const [name, ...value] = words.shift().split('=');
      env[name] = value.join('=');
    }
    if (!words.length) {
      Object.assign(this.env, env);
      return 0;
    }
    const [name, ...args] = words;
    const { tool, plugin, on, off } = this.project;
    if (name === tool) return this.exec([tool, ...args], { ...on, ...env }, write);
    if (name === 'kubectl' && args[0] === plugin) return this.exec([`kubectl-${plugin}`, ...args.slice(1)], { ...on, ...env }, write);
    // Switched off, the program is the plain kubectl it wraps.
    if (name === 'kubectl') return this.exec([tool, ...args], { ...env, ...off }, write);
    if (Object.hasOwn(builtins, name) && this.names().includes(name)) return builtins[name].call(this, args, write);
    write(`sh: ${name}: command not found. Try "help".\n`, 'err');
    return 127;
  }

  // exec runs the program to the end. Two programs never run at once: the
  // Go runtime reads its files from globals.
  exec(argv, env, write) {
    const turn = running.then(() => this.start(argv, env, write));
    running = turn.catch(() => {});
    return turn;
  }

  async start(argv, env, write) {
    const module = await compiled;
    const go = new globalThis.Go();
    const decoders = { 1: new TextDecoder(), 2: new TextDecoder() };
    globalThis.fs = this.fs.node((fd, bytes) => write(decoders[fd].decode(bytes, { stream: true }), fd === 1 ? 'out' : 'err'));
    globalThis.path = { resolve: (...parts) => this.fs.resolve(parts.join('/')) };
    globalThis.process = {
      pid: 1, ppid: 1, getuid: () => 1000, getgid: () => 1000, geteuid: () => 1000, getegid: () => 1000,
      getgroups: () => [1000], umask: () => 0o022, cwd: () => this.fs.cwd, chdir: () => {},
    };
    let code = 0;
    go.exit = (n) => { code = n; };
    go.argv = argv;
    go.env = {
      HOME: this.fs.cwd, PATH: '/usr/bin', TMPDIR: '/tmp', USER: 'you',
      ...(this.project.clock ? { [this.project.clock]: this.now().toISOString() } : {}), ...this.env, ...env,
    };
    await go.run(await WebAssembly.instantiate(module, go.importObject));
    return code;
  }
}

const builtins = {
  help(_args, write) {
    write(`${this.project.help}\nAlso here: ${this.names().slice(2).join(', ')}. Edit files in the panel next to the terminal.\n`, 'out');
    return 0;
  },
  cat(args, write) {
    let code = 0;
    for (const path of args) {
      const text = this.fs.read(path);
      if (text === null) {
        write(`cat: ${path}: No such file\n`, 'err');
        code = 1;
      } else {
        write(text, 'out');
      }
    }
    return code;
  },
  ls(args, write) {
    const path = args.find((a) => !a.startsWith('-')) ?? '.';
    if (!this.fs.exists(path)) {
      write(`ls: ${path}: No such file or directory\n`, 'err');
      return 1;
    }
    const names = this.fs.read(path) === null ? this.fs.list(path) : [path];
    write(names.filter((n) => !n.startsWith('.')).map((n) => `${n}\n`).join(''), 'out');
    return 0;
  },
  export(args, write) {
    for (const pair of args) {
      const [name, ...value] = pair.split('=');
      if (!/^[A-Za-z_]\w*$/.test(name)) {
        write(`export: ${pair}: not a valid name\n`, 'err');
        return 1;
      }
      this.env[name] = value.join('=');
    }
    return 0;
  },
  clear() { return 0; },
  date(_args, write) {
    write(`${this.now().toString()}\n`, 'out');
    return 0;
  },
  // Time in the exercise is simulated, so nobody has to wait for it.
  sleep(args, write) {
    const [, n, unit] = /^(\d+)([smhd]?)$/.exec(args[0] ?? '') ?? [];
    if (!n) {
      write('sleep: say how long: 30s, 10m, 2h\n', 'err');
      return 1;
    }
    this.ahead += Number(n) * { '': 1, s: 1, m: 60, h: 3600, d: 86400 }[unit] * 1000;
    return 0;
  },
};

export { MemoryFS };
