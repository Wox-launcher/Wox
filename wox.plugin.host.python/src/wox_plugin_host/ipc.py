import asyncio
import struct
import sys

MAX_FRAME = 64 * 1024 * 1024


class HostConnection:
    """The Core-owned private stream is independent of plugin stdout and stderr."""

    def __init__(self, reader: asyncio.StreamReader, writer: asyncio.StreamWriter):
        self.reader = reader
        self.writer = writer

    @classmethod
    async def open(cls, address: str) -> "HostConnection":
        if sys.platform == "win32":
            loop = asyncio.get_running_loop()
            reader = asyncio.StreamReader()
            protocol = asyncio.StreamReaderProtocol(reader)
            transport, _ = await loop.create_pipe_connection(lambda: protocol, address)  # type: ignore[attr-defined]
            writer = asyncio.StreamWriter(transport, protocol, reader, loop)
        else:
            reader, writer = await asyncio.open_unix_connection(address)
        return cls(reader, writer)

    async def recv(self) -> str:
        header = await self.reader.readexactly(4)
        size = struct.unpack("<I", header)[0]
        if not 0 < size <= MAX_FRAME:
            raise ConnectionError("Invalid host frame size")
        return (await self.reader.readexactly(size)).decode("utf-8")

    async def send(self, message: str) -> None:
        data = message.encode("utf-8")
        if not 0 < len(data) <= MAX_FRAME:
            raise ValueError("Invalid host frame size")
        self.writer.write(struct.pack("<I", len(data)) + data)
        await self.writer.drain()

    def close(self) -> None:
        self.writer.close()
