const { test } = require("node:test")
const assert = require("node:assert/strict")
const { spawn, ChildProcess } = require("node:child_process")
const { once } = require("node:events")
const fs = require("node:fs")
const path = require("node:path")
const ts = require("typescript")

// Exercise the actual ChildProcess event and stream setup with a controlled native result.
function install(t, load) {
  const original = ChildProcess.prototype.spawn
  t.after(() => {
    ChildProcess.prototype.spawn = original
  })
  const source = fs.readFileSync(path.join(__dirname, "../src/windowsDetached.ts"), "utf8")
  const { outputText } = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 } })
  const exports = {}
  new Function("require", "exports", outputText)(name => (name === "node:module" ? { createRequire: () => load } : require(name)), exports)
  exports.installWindowsDetachedLauncher(path.resolve("detached.node"))
}

test("detached launch publishes the application PID and preserves Node exit events", async t => {
  let polls = 0
  install(t, () => ({ launch: () => ({ pid: 17, handle: {} }), pollExit: () => (++polls === 1 ? undefined : 23) }))
  const child = spawn(process.execPath, [], { detached: true, stdio: "ignore" })
  assert.equal(child.pid, 17)
  const closed = once(child, "close")
  await once(child, "spawn")
  assert.deepEqual(await closed, [23, null])
})

test("a missing Windows module preserves ordinary launches and rejects unsafe detachment", async t => {
  install(t, () => {
    throw new Error("absent")
  })
  assert.throws(() => spawn(process.execPath, [], { detached: true, stdio: "ignore" }), { code: "ENOTSUP" })
  assert.deepEqual(await once(spawn(process.execPath, ["-e", ""], { stdio: "ignore" }), "close"), [0, null])
})

test("an invalid native PID never becomes a signal target", t => {
  install(t, () => ({ launch: () => ({ pid: 0, handle: {} }) }))
  assert.throws(() => spawn(process.execPath, [], { detached: true, stdio: "ignore" }), { code: "EINVAL" })
})
