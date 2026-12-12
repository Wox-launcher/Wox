import winston from "winston"
import type { HostConnection } from "./ipc"
import { PluginJsonRpcTypeSystemLog } from "./jsonrpc"
import crypto from "crypto"
import { TraceIdKey } from "./trace"
import { Context } from "@wox-launcher/wox-plugin"

const logDirectory = process.argv[3]
let ws: HostConnection | undefined = undefined

const winstonLogger = winston.createLogger({
  level: "info",
  format: winston.format.combine(
    winston.format.timestamp({ format: "YYYY-MM-DD HH:mm:ss.SSS" }),
    winston.format.printf(info => `${info.timestamp} ${info.message}`)
  ),
  transports: [
    new winston.transports.File({
      filename: "node.log",
      dirname: logDirectory,
      maxsize: 5 * 1024 * 1024,
      maxFiles: 2
    })
  ]
})

function log(ctx: Context, level: string, msg: string) {
  const traceId = ctx.Get(TraceIdKey) || crypto.randomUUID()
  winstonLogger.log(level, `${traceId} [${level}] ${msg}`)

  if (ws !== undefined) {
    ws.send(
      JSON.stringify({
        Type: PluginJsonRpcTypeSystemLog,
        TraceId: traceId,
        Level: level,
        Message: msg
      })
    )
  }
}

export const logger = {
  warn: (ctx: Context, msg: string) => {
    log(ctx, "warn", msg)
  },
  debug: (ctx: Context, msg: string) => {
    log(ctx, "debug", msg)
  },
  info: (ctx: Context, msg: string) => {
    log(ctx, "info", msg)
  },
  error: (ctx: Context, msg: string) => {
    log(ctx, "error", msg)
  },
  updateConnection: (newWs: HostConnection | undefined) => {
    ws = newWs
  }
}
