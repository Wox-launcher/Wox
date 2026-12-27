const fs = require('node:fs');
const path = require('node:path');
const { randomUUID } = require('node:crypto');

const wait = new Int32Array(new SharedArrayBuffer(4));

// A hard link publishes ownership and PID atomically. Reap only a positively dead owner,
// never a slow writer. Waiting blocks only this command's dedicated Node process.
function locked(file, work) {
  const lock = file + '.lock';
  const ticket = lock + '.' + process.pid + '.' + randomUUID();
  fs.writeFileSync(ticket, String(process.pid), { flag: 'wx', mode: 0o600 });
  const deadline = Date.now() + 3000;
  try {
    for (;;) {
      try { fs.linkSync(ticket, lock); break; }
      catch (error) {
        if (error.code !== 'EEXIST') throw error;
        if (Date.now() >= deadline) throw new Error('Raycast Cache is busy');
        let owner;
        try { owner = Number(fs.readFileSync(lock, 'utf8')); }
        catch (readError) { if (readError.code === 'ENOENT') continue; throw readError; }
        if (Number.isSafeInteger(owner) && owner > 0) {
          try { process.kill(owner, 0); }
          catch (probe) {
            if (probe.code === 'ESRCH') {
              const recovery = lock + '.recover-' + owner;
              try {
                fs.linkSync(ticket, recovery);
                try {
                  if (fs.readFileSync(lock, 'utf8') === String(owner)) fs.unlinkSync(lock);
                } finally { fs.unlinkSync(recovery); }
              } catch (failure) { if (!['EEXIST', 'ENOENT'].includes(failure.code)) throw failure; }
            }
          }
        }
        Atomics.wait(wait, 0, 0, 8);
      }
    }
    try { return work(); }
    finally { fs.unlinkSync(lock); }
  } finally { fs.unlinkSync(ticket); }
}

function read(file) {
  let record;
  try { record = JSON.parse(fs.readFileSync(file, 'utf8')); }
  catch (error) {
    if (error.code === 'ENOENT') return { entries: new Map() };
    throw error;
  }
  // Older Wox versions stored a plain object. A value in that format can only be a string.
  if (!Array.isArray(record.entries)) return { entries: new Map(Object.entries(record)) };
  return { ...record, entries: new Map(record.entries) };
}

function save(file, state) {
  const temp = file + '.' + randomUUID() + '.tmp';
  try {
    fs.writeFileSync(temp, JSON.stringify({ ...state, entries: [...state.entries] }), { mode: 0o600, flag: 'wx' });
    fs.renameSync(temp, file);
  } finally { fs.rmSync(temp, { force: true }); }
}

// All command processes share the plugin cache directory. Notifications run outside the
// write lock because a subscriber may read or even mutate the same namespace.
function createCache(directory, onChange) {
  const namespaces = new Map();
  return class Cache {
    static reload(namespace) {
      const state = namespaces.get(namespace);
      if (state?.subscribers.size) state.listener();
    }

    constructor({ namespace = '', capacity = 10 * 1024 * 1024 } = {}) {
      if (!Number.isSafeInteger(capacity) || capacity < 0) throw new RangeError('Invalid cache capacity');
      this.capacity = capacity;
      if (!namespaces.has(namespace)) {
        const file = path.join(directory, 'cache-' + Buffer.from(namespace).toString('hex') + '.json');
        namespaces.set(namespace, { file, namespace, subscribers: new Set() });
      }
      this.state = namespaces.get(namespace);
    }

    get(key) {
      const file = this.state.file;
      // Atomic rename gives readers a committed snapshot. A miss or an
      // already-most-recent hit has no LRU write to serialize. For a promotion,
      // read again under the lock in case another command committed meanwhile.
      const { entries } = read(file);
      if (!entries.has(key) || [...entries.keys()].at(-1) === key) return entries.get(key);
      return locked(file, () => {
        const current = read(file);
        const value = current.entries.get(key);
        if (value !== undefined && [...current.entries.keys()].at(-1) !== key) {
          current.entries.delete(key);
          current.entries.set(key, value);
          save(file, current);
        }
        return value;
      });
    }
    has(key) { return read(this.state.file).entries.has(key); }
    get isEmpty() { return read(this.state.file).entries.size === 0; }

    subscribe = subscriber => {
      const state = this.state;
      const token = { subscriber };
      if (!state.subscribers.size) {
        state.version = read(state.file).version;
        state.listener = () => this.notify(read(state.file));
        if (!onChange) fs.watchFile(state.file, { persistent: false, interval: 100 }, state.listener);
      }
      state.subscribers.add(token);
      return () => {
        if (state.subscribers.delete(token) && !state.subscribers.size && !onChange) fs.unwatchFile(state.file, state.listener);
      };
    };

    set(key, value) {
      if (typeof key !== 'string' || typeof value !== 'string') throw new TypeError('Cache keys and values must be strings');
      if (Buffer.byteLength(value) > this.capacity) throw new RangeError('Value exceeds cache capacity');
      this.mutate(entries => {
        entries.delete(key);
        entries.set(key, value);
        let bytes = 0;
        for (const text of entries.values()) bytes += Buffer.byteLength(text);
        for (const [oldest, text] of entries) {
          if (bytes <= this.capacity) break;
          bytes -= Buffer.byteLength(text);
          entries.delete(oldest);
        }
        return true;
      }, key);
    }
    remove(key) { return this.mutate(entries => entries.delete(key), key); }
    clear(options = {}) { this.mutate(entries => { entries.clear(); return true; }, undefined, options.notifySubscribers === false); }

    mutate(update, key, silent = false) {
      const { file } = this.state;
      fs.mkdirSync(directory, { recursive: true, mode: 0o700 });
      const next = locked(file, () => {
        const { entries } = read(file);
        if (!update(entries)) return;
        const state = { entries, version: randomUUID(), key, silent };
        save(file, state);
        return state;
      });
      if (next) {
        onChange?.(this.state.namespace);
        this.notify(next);
      }
      return !!next;
    }

    notify({ entries, version, key, silent }) {
      if (this.state.version === version) return;
      this.state.version = version;
      if (silent) return;
      for (const token of [...this.state.subscribers]) {
        if (this.state.subscribers.has(token)) token.subscriber(key, entries.get(key));
      }
    }
  };
}

module.exports = { createCache };
