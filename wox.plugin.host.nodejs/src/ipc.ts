import type { Socket } from "node:net"

const maxFrame = 64 * 1024 * 1024

// One socket carries the startup proof followed by length-prefixed UTF-8 RPC.
export class HostConnection {
  constructor(private readonly socket: Socket) {}

  get connected(): boolean {
    return this.socket.writable && !this.socket.destroyed
  }

  send(message: string, done?: (error?: Error) => void) {
    const length = Buffer.byteLength(message)
    if (!length || length > maxFrame) {
      this.socket.destroy(new Error("Invalid host message length"))
      return
    }
    const frame = Buffer.allocUnsafe(4 + length)
    frame.writeUInt32LE(length, 0)
    frame.write(message, 4)
    this.socket.write(frame, error => done?.(error ?? undefined))
  }

  // Read directly into the current header or payload, even across fragmented writes.
  onMessage(handle: (message: string) => void) {
    const header = Buffer.alloc(4)
    let target = header
    let offset = 0
    this.socket.on("data", (chunk: Buffer) => {
      let start = 0
      while (start < chunk.length) {
        const count = chunk.copy(target, offset, start)
        start += count
        offset += count
        if (offset < target.length) continue
        offset = 0
        if (target === header) {
          const size = header.readUInt32LE()
          if (!size || size > maxFrame) {
            this.socket.destroy(new Error("Invalid host message length"))
            return
          }
          target = Buffer.allocUnsafe(size)
        } else {
          handle(target.toString("utf8"))
          target = header
        }
      }
    })
  }
}
