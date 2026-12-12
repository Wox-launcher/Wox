import "winston-daily-rotate-file"
import { dirname, join } from "node:path"
import { installWindowsDetachedLauncher } from "./windowsDetached"
import { createConnection } from "node:net"
import { HostConnection } from "./ipc"
import { closeCurrentConnection, setCurrentConnection, settleResponse } from "./connection"
import { handleRequestFromWox, PluginJsonRpcTypeRequest, PluginJsonRpcTypeResponse } from "./jsonrpc"
import { logger } from "./logger"
import * as crypto from "crypto"
import { NewTraceContext, TraceIdKey } from "./trace"
import { NewContextWithValue } from "@wox-launcher/wox-plugin"
import { PluginJsonRpcRequest, PluginJsonRpcResponse } from "./types"

if (process.argv.length < 5) {
  console.error("Usage: node node.js <address> <logDirectory> <woxPid>")
  process.exit(1)
}

// The launcher is staged alongside the actual release bundle.
if (process.platform === "win32") installWindowsDetachedLauncher(join(dirname(process.argv[1]), `node-detached-${process.arch}.node`))

const address = process.argv[2]
const woxPid = process.argv[4]
const hostId = `node-${crypto.randomUUID()}`

process.on("uncaughtException", function () {
  logger.error(NewTraceContext(), "nodejs uncaughtException")
})
process.on("unhandledRejection", function () {
  logger.error(NewTraceContext(), "nodejs unhandledRejection")
})

const startupContext = NewTraceContext()
const hostSecret = process.env.WOX_HOST_SECRET
delete process.env.WOX_HOST_SECRET
if (!hostSecret) {
  logger.error(startupContext, "host authentication secret is missing")
  process.exit(1)
}
logger.info(startupContext, "----------------------------------------")
logger.info(startupContext, `start nodejs host: ${hostId}`)
logger.info(startupContext, `wox pid: ${woxPid}`)

//check wox process is alive, otherwise exit
setInterval(() => {
  try {
    process.kill(Number.parseInt(woxPid), 0)
  } catch (e) {
    logger.error(startupContext, `wox process is not alive, exit`)
    process.exit(1)
  }
}, 1000)

const socket = createConnection(address)
const ws = new HostConnection(socket)
socket.on("error", () => logger.error(startupContext, "host connection failed"))
socket.on("close", hadError => {
  closeCurrentConnection(ws)
  logger.updateConnection(undefined)
  process.exit(hadError ? 1 : 0)
})
socket.once("connect", () => {
  ws.send(hostSecret)
  setCurrentConnection(ws)
  logger.updateConnection(ws)
  ws.onMessage(msg => {
    try {
      let envelope: { Type?: string } | null
      try {
        envelope = JSON.parse(msg)
      } catch (e) {
        logger.error(NewTraceContext(), "invalid JSON in host message")
        return
      }

      // Route by the envelope type: params or results may contain the type names as text.
      if (envelope?.Type === PluginJsonRpcTypeResponse) {
        handleResponseFromWox(envelope as PluginJsonRpcResponse)
      } else if (envelope?.Type === PluginJsonRpcTypeRequest) {
        handleRequest(envelope as PluginJsonRpcRequest)
      } else {
        logger.error(NewTraceContext(), "unknown host message type")
      }
    } catch (e) {
      logger.error(NewTraceContext(), "host message handling failed")
    }
  })

  function handleRequest(jsonRpcRequest: PluginJsonRpcRequest) {
    const ctx = NewContextWithValue(TraceIdKey, jsonRpcRequest.TraceId)

    logger.debug(ctx, `receive request from wox, method: ${jsonRpcRequest.Method}`)

    // eslint-disable-next-line @typescript-eslint/ban-ts-comment
    // @ts-ignore
    handleRequestFromWox(ctx, jsonRpcRequest, ws)
      .then((result: unknown) => {
        const response: PluginJsonRpcResponse = {
          TraceId: jsonRpcRequest.TraceId,
          Id: jsonRpcRequest.Id,
          Method: jsonRpcRequest.Method,
          Type: PluginJsonRpcTypeResponse,
          Result: result
        }
        ws.send(JSON.stringify(response), (error?: Error) => {
          if (error) {
            logger.error(ctx, `send response failed`)
          }
        })
      })
      .catch((error: Error) => {
        const response: PluginJsonRpcResponse = {
          TraceId: jsonRpcRequest.TraceId,
          Id: jsonRpcRequest.Id,
          Method: jsonRpcRequest.Method,
          Type: PluginJsonRpcTypeResponse,
          Error: error.message
        }
        logger.error(ctx, `handle request failed`)
        ws.send(JSON.stringify(response), (error?: Error) => {
          if (error) {
            logger.error(ctx, `send response failed`)
          }
        })
      })
  }

  function handleResponseFromWox(pluginJsonRpcResponse: PluginJsonRpcResponse) {
    if (pluginJsonRpcResponse.Id === undefined) {
      logger.error(NewTraceContext(), `pluginJsonRpcResponse.Id is undefined`)
      return
    }

    if (!settleResponse(pluginJsonRpcResponse)) {
      const ctx = NewContextWithValue(TraceIdKey, pluginJsonRpcResponse.TraceId)
      logger.error(ctx, `waitingForResponse[${pluginJsonRpcResponse.Id}] is undefined`)
    }
  }
})
