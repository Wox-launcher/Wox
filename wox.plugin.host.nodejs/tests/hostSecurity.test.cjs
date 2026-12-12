const { test } = require("node:test")
const assert = require("node:assert/strict")
const { spawn } = require("node:child_process")
const fs = require("node:fs")
const net = require("node:net")
const os = require("node:os")
const path = require("node:path")
const { once } = require("node:events")

// Run the real TypeScript entry without requiring a previously built bundle.
const entry = `
  const fs = require('fs'), ts = require('typescript');
  process.argv = [process.execPath, 'host', process.env.TEST_ADDRESS, process.env.TEST_LOG, process.env.TEST_PID];
  require.extensions['.ts'] = (module, filename) => module._compile(ts.transpileModule(fs.readFileSync(filename, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, esModuleInterop: true, target: ts.ScriptTarget.ES2020 }
  }).outputText, filename);
  require('./src/index.ts');
`

function launch(address, directory, secret) {
  const env = { ...process.env, TEST_ADDRESS: address, TEST_LOG: directory, TEST_PID: String(process.pid) }
  delete env.WOX_HOST_SECRET
  if (secret) env.WOX_HOST_SECRET = secret
  const args = process.env.WOX_TEST_BUNDLED_HOST ? [path.join(__dirname, "../dist/index.js"), address, directory, String(process.pid)] : ["-e", entry]
  const child = spawn(process.execPath, args, { cwd: path.join(__dirname, ".."), env, stdio: ["ignore", "pipe", "pipe"] })
  child.diagnostics = ""
  child.stderr.on("data", data => {
    child.diagnostics += data
  })
  return child
}

test("host rejects missing secrets at startup", { timeout: 20000 }, async t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "wox-host-security-"))
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }))
  const child = launch("unused", directory)
  t.after(() => child.kill())
  const [code] = await new Promise(resolve => child.once("exit", (...args) => resolve(args)))
  assert.equal(code, 1)
})

test("child authenticates on the parent stream and exits when it closes", { timeout: 20000 }, async t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), "wox-host-"))
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }))
  const address = process.platform === "win32" ? "\\\\.\\pipe\\wox-test-" + process.pid : path.join(directory, "ipc")
  const server = net.createServer()
  t.after(() => server.close())
  server.listen(address)
  await once(server, "listening")
  const child = launch(address, directory, "test-secret")
  t.after(() => child.kill())
  const [socket] = await once(server, "connection")
  t.after(() => socket.destroy())
  const stream = socket[Symbol.asyncIterator]()
  let pending = Buffer.alloc(0)
  async function receive() {
    while (pending.length < 4 || pending.length < 4 + pending.readUInt32LE()) {
      const next = await stream.next()
      assert.ok(!next.done, child.diagnostics)
      pending = Buffer.concat([pending, next.value])
    }
    const end = 4 + pending.readUInt32LE()
    const data = pending.subarray(4, end).toString()
    pending = pending.subarray(end)
    return data
  }
  assert.equal(await receive(), "test-secret")
  fs.writeFileSync(
    path.join(directory, "plugin.cjs"),
    `
    const { createWoxView, Button } = require('@wox-launcher/wox-plugin')
    const view = createWoxView({ render: () => Button({ label: 'hello' }), onError: () => {} })
    if (JSON.parse(view.asWindow().Content.Data).root.type !== 'button') throw new Error('SDK failed')
    module.exports.plugin = { init: () => {
      if (typeof require('@wox-launcher/wox-plugin').NewContext !== 'function') throw new Error('SDK unavailable later')
    } }
  `
  )
  for (const method of ["loadPlugin", "init"]) {
    const payload = Buffer.from(
      JSON.stringify({
        Type: "WOX_JSONRPC_REQUEST",
        Id: method,
        TraceId: "test",
        Method: method,
        PluginId: "test",
        PluginName: "test",
        Params: { PluginDirectory: directory, Entry: "plugin.cjs", EntryMode: "singleFile" }
      })
    )
    const header = Buffer.alloc(4)
    header.writeUInt32LE(payload.length)
    socket.write(header.subarray(0, 1))
    socket.write(Buffer.concat([header.subarray(1), payload]))
    let response
    do {
      response = JSON.parse(await receive())
    } while (response.Id !== method)
    assert.equal(response.Error, undefined)
  }
  const exited = once(child, "exit")
  socket.end()
  assert.equal((await exited)[0], 0)
})
