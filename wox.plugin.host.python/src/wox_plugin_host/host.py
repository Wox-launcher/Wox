import asyncio
import json
import uuid
from typing import Any
from wox_plugin import Context
from .ipc import HostConnection

from . import logger
from .constants import PLUGIN_JSONRPC_TYPE_REQUEST, PLUGIN_JSONRPC_TYPE_RESPONSE
from .plugin_manager import close_current_connection, set_current_connection, waiting_for_response
from .jsonrpc import handle_request_from_wox


def _clean_for_serialization(obj: Any) -> Any:
    """Remove non-serializable properties from any object recursively"""
    if obj is None:
        return obj

    if isinstance(obj, (str, int, float, bool)):
        return obj

    if isinstance(obj, (list, tuple)):
        return [_clean_for_serialization(item) for item in obj]

    if isinstance(obj, dict):
        return {k: _clean_for_serialization(v) for k, v in obj.items()}

    # Handle custom objects
    if hasattr(obj, "__dict__"):
        # Create a copy of the object's dict
        obj_dict = obj.__dict__.copy()

        # Remove callable (methods/functions) and handle nested objects
        cleaned_dict = {}
        for k, v in obj_dict.items():
            if callable(v):
                continue
            cleaned_dict[k] = _clean_for_serialization(v)

        return cleaned_dict

    # If we can't handle it, just return None
    return None


async def handle_message(ws: HostConnection, message: str) -> None:
    """Handle an incoming RPC message."""

    trace_id = str(uuid.uuid4())
    try:
        msg_data = json.loads(message)
        if msg_data.get("TraceId"):
            trace_id = msg_data.get("TraceId")

        ctx = Context.new_with_value("TraceId", trace_id)

        # Route by the envelope type: params or results may contain the type names as text.
        message_type = msg_data.get("Type")
        if message_type == PLUGIN_JSONRPC_TYPE_RESPONSE:
            # Handle response from Wox
            request_id = msg_data.get("Id")
            if not request_id:
                await logger.error(trace_id, "pluginJsonRpcResponse.Id is undefined")
                return
            deferred = waiting_for_response.pop(request_id, None)
            if deferred is not None and not deferred.done():
                if msg_data.get("Error"):
                    deferred.set_exception(Exception(msg_data["Error"]))
                else:
                    deferred.set_result(msg_data.get("Result"))
        elif message_type == PLUGIN_JSONRPC_TYPE_REQUEST:
            # Handle request from Wox
            try:
                result = await handle_request_from_wox(ctx, msg_data, ws)
                # Clean result for serialization
                cleaned_result = _clean_for_serialization(result)

                response = {
                    "TraceId": trace_id,
                    "Id": msg_data["Id"],
                    "Method": msg_data["Method"],
                    "Type": PLUGIN_JSONRPC_TYPE_RESPONSE,
                    "Result": cleaned_result,
                }
                await ws.send(json.dumps(response))
            except Exception as e:
                error_response = {
                    "TraceId": trace_id,
                    "Id": msg_data["Id"],
                    "Method": msg_data["Method"],
                    "Type": PLUGIN_JSONRPC_TYPE_RESPONSE,
                    "Error": str(e),
                }
                await logger.error(trace_id, f"handle request failed: {type(e).__name__}")
                await ws.send(json.dumps(error_response))
        else:
            await logger.error(trace_id, "unknown host message type")
    except Exception as e:
        await logger.error(
            trace_id,
            f"host message handling failed: {type(e).__name__}",
        )


async def connect_host(address: str, host_secret: str) -> None:
    """Connect once to the private listener owned by the parent process."""
    connection = await HostConnection.open(address)
    try:
        await connection.send(host_secret)
        set_current_connection(connection)
        while True:
            message = await connection.recv()
            asyncio.create_task(handle_message(connection, message))
    except (asyncio.IncompleteReadError, ConnectionError):
        pass
    finally:
        close_current_connection(connection)
        connection.close()
