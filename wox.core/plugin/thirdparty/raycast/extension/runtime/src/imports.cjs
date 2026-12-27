const Module = require('node:module');
const path = require('node:path');
const React = require('react');
const jsx = require('react/jsx-runtime');
const adapters = new WeakMap();

// React's client reconciler retries a suspended async function from scratch.
// Hold one result per mounted instance and discard late completions after unmount.
function adaptAsync(type) {
  if (typeof type !== 'function' || type.constructor?.name !== 'AsyncFunction') return type;
  if (adapters.has(type)) return adapters.get(type);
  function AsyncComponent(props) {
    const [result, setResult] = React.useState(null);
    React.useEffect(() => {
      let active = true;
      type(props).then(value => { if (active) setResult({ value }); }, error => { if (active) setResult({ error }); });
      return () => { active = false; };
    }, [props]);
    if (result?.error) throw result.error;
    return result?.value ?? null;
  }
  adapters.set(type, AsyncComponent);
  return AsyncComponent;
}

// Interpose only the compatibility modules. Resolve extension dependencies through
// Node's ordinary package exports, preserving bundled utility versions.
function installImports(config, api) {
  const original = Module.prototype.require;
  const classic = (type, props, ...children) => React.createElement(adaptAsync(type), props, ...children);
  const auto = (type, props, key) => jsx.jsx(adaptAsync(type), props || {}, key);
  const runtime = { ...jsx, jsx: auto, jsxs: auto };
  const overrides = new Map([
    ['react', { ...React, createElement: classic }], ['react/jsx-runtime', runtime],
    ['react/jsx-dev-runtime', { ...runtime, jsxDEV: auto }], ['@raycast/api', api]
  ]);
  const root = require('node:fs').realpathSync(path.dirname(config.entry)) + path.sep;
  Module.prototype.require = function (id) {
    if (overrides.has(id)) return overrides.get(id);
    try {
      return original.call(this, id);
    }
    catch (error) {
      if (!this.filename?.startsWith(root)) throw error;
      // Retry a trailing slash on a public package root only. Never reach into private subpaths.
      if (error.code === 'ERR_PACKAGE_PATH_NOT_EXPORTED' && /^(?:@[\w.-]+\/)?[\w-][\w.-]*\/$/.test(id)) {
        const name = id.slice(0, -1);
        const resolved = Module.createRequire(this.filename).resolve(name);
        if (resolved.startsWith(root)) return original.call(this, name);
      }
      if (error.code === 'MODULE_NOT_FOUND' && error.message.startsWith("Cannot find module '" + id + "'")) {
        throw new Error('Raycast dependency or entry missing: ' + id);
      }
      if (error.code === 'ERR_DLOPEN_FAILED') throw new Error('Raycast native dependency failed to load (platform or Node ABI): ' + id);
      throw error;
    }
  };
  globalThis._jsx = (type, props, ...children) => {
    if (props && Object.hasOwn(props, 'children') && children.length === 1 && ['number','string'].includes(typeof children[0])) {
      return auto(type, props, children[0]);
    }
    return classic(type, props, ...children);
  };
  globalThis._jsxs = auto;
  globalThis._jsxFragment = React.Fragment;
}
module.exports = { installImports, adaptAsync };
