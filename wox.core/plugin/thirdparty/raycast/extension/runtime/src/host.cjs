const Module = require('node:module');
const readline = require('node:readline');
const React = require('react');
const { installImports, adaptAsync } = require('./imports.cjs');
const { createRenderer } = require('./renderer.cjs');
const { createAPI } = require('./api.cjs');
const { createMapper } = require('./mapping.cjs');

const write = process.stdout.write.bind(process.stdout);
let revision = 0;
const send = message => write(JSON.stringify({ ...message, revision }) + '\n');
const pending = new Map();
let nextCall = 0;
let cache;
let renderer, mapper, config, container, snapshot, renderTimer, failure;
let stack = [];
let nextPage = 0;
let launched = false;
let deferredInput;
let firstCommitTimer;

// Console output uses the same structured channel so Wox owns diagnostic formatting.
for (const level of ['log', 'info', 'warn', 'error', 'debug']) console[level] = (...args) => send({ type: 'log', level, text: args.map(String).join(' ') });
process.stdout.write = (data, encoding, callback) => {
  send({ type: 'log', level: 'info', text: String(data) });
  if (typeof encoding === 'function') encoding(); else callback?.();
  return true;
};

function hostCall(method, params) {
  const id = String(++nextCall);
  return new Promise((resolve, reject) => {
    // User confirmation has no response deadline; Go cancels it when the owning query/session leaves.
    const timer = ['confirmAlert', 'oauthConnect', 'oauthAuthorize', 'chooseApplication'].includes(method) ? null : setTimeout(() => { pending.delete(id); reject(new Error(`Wox API ${method} timed out`)); }, 30000);
    pending.set(id, { resolve, reject, timer });
    send({ type: 'api', id, method, params });
  });
}

function report(error) {
  failure = error?.message || String(error);
  send({ type: 'error', error: failure });
}

function publish() {
  const page = stack.at(-1);
  const visible = container?.children.find(node => node.props?.page === page?.id);
  if (!page || !visible?.children.length) return;
  try {
    const { Loading, Controls, ...response } = page.mapper.map(visible);
    failure = undefined;
    snapshot = { response, loading: !!Loading, controls: { ...Controls, page: page.id, back: stack.length > 1 } };
    send({ type: 'render', ...snapshot });
    clearTimeout(firstCommitTimer);
    if (deferredInput) {
      const input = deferredInput;
      deferredInput = undefined;
      queueMicrotask(() => page.mapper.input(input.search, input.refinements, true).catch(report));
    }
  }
  catch (error) { report(error); }
}

// Coalesce React commits, and flush explicitly for query replies to avoid refresh loops.
function onCommit(next) {
  container = next;
  clearImmediate(renderTimer);
  renderTimer = setImmediate(publish);
}

// Keep keyed sibling pages mounted. Only the top page publishes handlers or receives input.
function renderPages() {
  mapper = stack.at(-1).mapper;
  renderer.render(stack.map(page => React.createElement('page', { key: page.id, page: page.id }, page.element)));
}

const navigation = {
  report,
  cacheChanged: namespace => send({ type: 'cacheChanged', namespace }),
  push(element, onPop) {
    const page = { element, onPop, id: ++nextPage, mapper: createMapper(config, navigation) };
    stack.push(page);
    renderPages();
  },
  async pop() {
    if (stack.length < 2) return;
    const page = stack.pop();
    page.mapper.dispose();
    renderPages();
    await page.onPop?.();
  },
  async root() { while (stack.length > 1) await navigation.pop(); },
  depth: () => stack.length
};

// The process is dedicated to one command, so these overrides cannot leak into Wox SDK plugins.
async function launch(params) {
  if (launched) throw new Error('Raycast command already started');
  launched = true;
  config = params;
  revision = params.revision ?? 0;
  const api = createAPI(config, hostCall, navigation);
  cache = api.Cache;
  installImports(config, api);
  const module = Module.createRequire(config.entry)(config.entry);
  const command = module.default || module;
  if (typeof command !== 'function' && !(config.command.mode === 'view' && command?.$$typeof)) {
    throw new Error('Raycast command must have a default component or function export');
  }
  const props = { arguments: config.arguments || {}, launchType: api.environment.launchType, launchContext: config.launchContext,
    fallbackText: config.fallbackText };
  if (config.command.mode === 'no-view') { await command(props); return { done: true }; }
  renderer = createRenderer(onCommit, report);
  navigation.push(React.createElement(adaptAsync(command), props));
  mapper.seed(config.search || '', config.refinements || {});
  await settle();
  if (!snapshot && !failure) {
    send({ type: 'render', loading: true, response: { Results: [], Refinements: [], Layout: {} } });
    await new Promise(resolve => {
      const deadline = Date.now() + 120;
      const timer = setInterval(() => {
        if (snapshot || failure || Date.now() > deadline) {
          clearInterval(timer);
          resolve();
        }
      }, 10);
    });
  }
  // A suspended root must not hold the RPC queue (or Wox's query deadline).
  if (!snapshot && !failure) {
    deferredInput = { search: config.search || '', refinements: config.refinements || {} };
    firstCommitTimer = setTimeout(() => {
      if (!snapshot && !pending.size) report(new Error('Raycast command did not render a page'));
    }, 25000);
    return { loading: true, response: { Results: [], Refinements: [], Layout: {} } };
  }
  // Controls exist only after the first commit. Deliver the initial Wox input then,
  // including refinements restored by Wox before this command was mounted.
  await mapper.input(config.search || '', config.refinements || {}, true);
  await settle();
  return { ...snapshot, error: failure };
}

async function settle() {
  await new Promise(setImmediate);
  await new Promise(setImmediate);
  clearImmediate(renderTimer);
  publish();
}

async function request(message) {
  switch (message.method) {
    case 'launch': return launch(message.params);
    case 'query':
      if (!mapper) throw new Error(failure || "Raycast page is unavailable");
      revision = message.params.revision ?? revision;
      if (deferredInput && !failure) {
        deferredInput = { search: message.params.search || '', refinements: message.params.refinements || {} };
        mapper.seed(deferredInput.search, deferredInput.refinements);
        return { loading: true, response: { Results: [], Refinements: [], Layout: {} } };
      }
      await mapper.input(message.params.search || '', message.params.refinements || {});
      await settle();
      return { ...snapshot, error: failure };
    case 'event':
      if (message.params.page !== stack.at(-1)?.id) return {};
      await mapper.event(message.params);
      await settle();
      return { ...snapshot, error: failure };
    case 'action':
      await mapper.dispatch(message.params.id, message.params.values || {});
      await settle();
      return { ...snapshot, error: failure };
    case 'stop':
      for (const page of stack) page.mapper.dispose();
      renderer?.unmount();
      setTimeout(() => process.exit(0), 30).unref();
      return {};
    default: throw new Error(`Unknown runtime method ${message.method}`);
  }
}

// API replies bypass command serialization: a command may be waiting for the host to answer.
let queue = Promise.resolve();
let latestQuery;
readline.createInterface({ input: process.stdin }).on('line', line => {
  let message;
  try { message = JSON.parse(line); } catch (error) { report(error); return; }
  if (message.type === 'cacheChanged') {
    try { cache?.reload(message.namespace); } catch (error) { report(error); }
    return;
  }
  if (message.type === 'apiReply') {
    const call = pending.get(message.id);
    if (!call) return;
    pending.delete(message.id);
    clearTimeout(call.timer);
    if (message.error) call.reject(new Error(message.error)); else call.resolve(message.result);
    return;
  }
  if (message.method === 'query') latestQuery = message;
  queue = queue.then(async () => {
    if (message.method === 'query' && message !== latestQuery) {
      send({ type: 'reply', id: message.id });
      return;
    }
    try { send({ type: 'reply', id: message.id, ...await request(message) }); }
    catch (error) { send({ type: 'reply', id: message.id, error: error.message || String(error) }); }
  });
}).on('close', () => process.exit(0));
process.on('uncaughtException', report);
process.on('unhandledRejection', report);
