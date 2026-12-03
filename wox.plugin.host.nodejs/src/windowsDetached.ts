import { ChildProcess } from "node:child_process"
import { closeSync, statSync } from "node:fs"
import { dirname, extname, isAbsolute, join, resolve } from "node:path"
import { createRequire } from "node:module"
import { getSystemErrorMap } from "node:util"
import { constants } from "node:os"

interface Pipe {
  open(fd: number): number | undefined
  fd?: number
}
interface NativeOptions {
  file: string
  args: string[]
  detached?: boolean
  cwd?: string | Buffer
  windowsHide?: boolean
  windowsVerbatimArguments?: boolean
  envPairs: string[]
  stdio: { type: string; fd?: number; handle?: Pipe; ipc?: boolean }[]
}
interface ProcessHandle {
  pid?: number
  spawn(options: NativeOptions): number
  kill(signal: number): number
  onexit(code: number, signal: string): void
  close(): void
  ref(): void
  unref(): void
}
interface DetachedBinding {
  pipe(overlapped: boolean): [number, number] | number
  launch(file: string, line: string, cwd: string, env: string, fds: number[], hide: boolean): { pid: number; handle: object } | number
  pollExit(handle: object): number | undefined
}
type SpawnableChild = ChildProcess & { spawn(options: NativeOptions): number; _handle: ProcessHandle }

// Quote one argument for the Windows CRT, including backslashes immediately before a closing quote.
function quoteArgument(value: string): string {
  if (value && !/[\s"]/.test(value)) return value
  return '"' + value.replace(/(\\*)"/g, '$1$1\\"').replace(/\\+$/, "$&$&") + '"'
}

// Resolve using the child's cwd and PATH, which may differ from the host's.
function executable(file: string, cwd: string, env: string[]): string | undefined {
  const path = env.find(pair => /^path=/i.test(pair))?.slice(5) ?? process.env.PATH ?? ""
  const directories = isAbsolute(file) || /[\\/:]/.test(file) ? [cwd] : [cwd, ...path.split(";")]
  for (const directory of directories) {
    const name = resolve(cwd, directory.replace(/^"(.*)"$/, "$1"), file)
    for (const suffix of extname(file) ? ["", ".com", ".exe"] : [".com", ".exe", ""]) {
      const candidate = name + suffix
      if (statSync(candidate, { throwIfNoEntry: false })?.isFile()) return candidate
    }
  }
  return undefined
}

// Node still normalizes stdio/IPC and owns the ChildProcess events and streams.
// Replace only the native launch for explicit detached calls in the Wox job.
export function installWindowsDetachedLauncher(path: string): void {
  const errno = new Map(Array.from(getSystemErrorMap(), ([value, [name]]) => [name, value]))
  let binding: DetachedBinding | undefined
  try {
    binding = createRequire(join(dirname(path), "node-host.cjs"))(path) as DetachedBinding
  } catch {
    // An incompatible or missing module leaves ordinary spawns usable. Detached
    // calls report ENOTSUP instead of launching a desktop application inside the job.
  }
  const prototype = ChildProcess.prototype as SpawnableChild
  const spawn = prototype.spawn
  prototype.spawn = function (options) {
    if (!options.detached) return spawn.call(this, options)
    const original = this._handle
    const onexit = original.onexit
    original.close()
    let timer: NodeJS.Timeout | undefined
    let exitSignal = ""
    const handle: ProcessHandle = {
      onexit,
      spawn() {
        // Node normalizes the original options in place before invoking its native handle.
        const opts = options
        if (!binding) return errno.get("ENOTSUP")!
        const cwd = opts.cwd?.toString() || process.cwd()
        const env = opts.envPairs?.slice() ?? Object.entries(process.env).map(([key, value]) => key + "=" + value)
        // libuv supplies these Windows variables even with a custom child environment.
        for (const key of ["HOMEDRIVE", "HOMEPATH", "LOGONSERVER", "PATH", "SYSTEMDRIVE", "SYSTEMROOT", "TEMP", "USERDOMAIN", "USERNAME", "USERPROFILE", "WINDIR"]) {
          if (process.env[key] !== undefined && !env.some(pair => pair.toUpperCase().startsWith(key + "="))) env.push(key + "=" + process.env[key])
        }
        env.sort((a, b) => (a.toUpperCase() < b.toUpperCase() ? -1 : a.toUpperCase() > b.toUpperCase() ? 1 : 0))
        const file = executable(opts.file, cwd, env)
        if (!file) return errno.get("ENOENT")!
        // Node requires an explicit shell for batch files on Windows.
        if (/\.(?:bat|cmd)$/i.test(file)) return errno.get("EINVAL")!
        const fds: number[] = []
        const temporary: number[] = []
        try {
          for (const stream of opts.stdio) {
            if (stream.type === "pipe" || stream.type === "overlapped") {
              const pair = binding.pipe(stream.type === "overlapped" || !!stream.ipc)
              if (typeof pair === "number") return pair
              temporary.push(pair[1])
              const error = stream.handle!.open(pair[0])
              if (error) {
                closeSync(pair[0])
                return error
              }
              fds.push(pair[1])
            } else if (stream.type === "ignore") {
              fds.push(-1)
            } else {
              const fd = stream.fd ?? stream.handle?.fd
              if (fd === undefined || fd < 0) return errno.get("EINVAL")!
              fds.push(fd)
            }
          }
          const line = opts.windowsVerbatimArguments ? opts.args.join(" ") : opts.args.map(quoteArgument).join(" ")
          const processInfo = binding.launch(file, line, cwd, env.join("\0") + "\0\0", fds, !!opts.windowsHide)
          if (typeof processInfo === "number") return processInfo
          if (!Number.isSafeInteger(processInfo.pid) || processInfo.pid <= 0) return errno.get("EINVAL")!
          handle.pid = processInfo.pid
          const api = binding
          timer = setInterval(() => {
            const code = api.pollExit(processInfo.handle)
            if (typeof code === "number") {
              clearInterval(timer)
              onexit(code, exitSignal)
            }
          }, 100)
          return 0
        } finally {
          for (const fd of temporary) closeSync(fd)
        }
      },
      kill(signal) {
        if (!handle.pid) return errno.get("ESRCH")!
        try {
          process.kill(handle.pid, signal)
          if (signal) exitSignal = Object.keys(constants.signals).find(key => constants.signals[key as NodeJS.Signals] === signal) ?? ""
          return 0
        } catch (e) {
          return errno.get((e as NodeJS.ErrnoException).code ?? "ESRCH") ?? errno.get("ESRCH")!
        }
      },
      close() {
        if (timer) clearInterval(timer)
      },
      ref() {
        timer?.ref()
      },
      unref() {
        timer?.unref()
      }
    }
    this._handle = handle
    return spawn.call(this, options)
  }
}
