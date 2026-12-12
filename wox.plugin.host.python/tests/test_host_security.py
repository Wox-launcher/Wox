"""Exercise the real host handshake and connection lifecycle."""

import asyncio
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import AsyncMock, patch


# Import the host without executing the entry point's command-line parsing.
package_path = Path(__file__).resolve().parents[1] / "src" / "wox_plugin_host"
spec = importlib.util.spec_from_loader("wox_plugin_host", loader=None, is_package=True)
package = importlib.util.module_from_spec(spec)
package.__path__ = [str(package_path)]
sys.modules.setdefault("wox_plugin_host", package)

from wox_plugin_host import host, plugin_manager  # noqa: E402


class HostSecurityTest(unittest.IsolatedAsyncioTestCase):
    @unittest.skipIf(sys.platform == "win32", "Windows named pipes are exercised by the packaged host test")
    async def test_private_connection(self):
        peer = asyncio.get_running_loop().create_future()
        with tempfile.TemporaryDirectory() as directory, patch.object(host.logger, "info", new=AsyncMock()):
            address = str(Path(directory, "ipc"))
            server = await asyncio.start_unix_server(lambda reader, writer: peer.set_result(host.HostConnection(reader, writer)), address)
            async with server:
                task = asyncio.create_task(host.connect_host(address, "test-secret"))
                active = await asyncio.wait_for(peer, 3)
                self.assertEqual(await active.recv(), "test-secret")
                Path(directory, "plugin.py").write_text("plugin = object()\n", encoding="utf-8")
                await active.send(
                    json.dumps(
                        {
                            "Type": "WOX_JSONRPC_REQUEST",
                            "Id": "test",
                            "Method": "loadPlugin",
                            "PluginId": "test",
                            "PluginName": "test",
                            "Params": {"PluginDirectory": directory, "Entry": "plugin.py", "EntryMode": "singleFile"},
                        }
                    )
                )
                response = json.loads(await asyncio.wait_for(active.recv(), 3))
                self.assertNotIn("Error", response)
                self.assertIn("test", plugin_manager.plugin_instances)

                active.close()
                await asyncio.wait_for(task, 3)
                self.assertIsNone(plugin_manager.current_connection)
                plugin_manager.plugin_instances.pop("test", None)


class HostStartupSecurityTest(unittest.TestCase):
    def test_missing_secret_fails_startup(self):
        with tempfile.TemporaryDirectory() as directory:
            env = os.environ.copy()
            env.pop("WOX_HOST_SECRET", None)
            result = subprocess.run(
                [sys.executable, "-c", "from wox_plugin_host.__main__ import run; run()", "0", directory, str(os.getpid())],
                env=env,
                capture_output=True,
                timeout=10,
            )
            self.assertNotEqual(result.returncode, 0)
