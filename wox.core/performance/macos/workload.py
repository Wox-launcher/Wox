"""Measure the real launcher through its authenticated local automation socket."""

from contextlib import closing, contextmanager, suppress
import ctypes
from datetime import datetime, timedelta
import http.client
import json
import os
import random
import signal
import socket
import sqlite3
import subprocess
import time

from prepare import clone, output

clock = time.monotonic
QUERIES = (
    "1+1",
    "42*17",
    "settings",
    "wox",
    "readme",
    "main.go",
    "terminal",
    "chrome",
    "clipboard",
    "theme",
    "plugin",
    "memory",
    "github",
    "calculator",
    "json",
    "calendar",
)


def input_during(start):
    """Ask only whether any hardware input occurred. Never read individual events."""
    core = ctypes.CDLL("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
    idle_seconds = core.CGEventSourceSecondsSinceLastEventType
    idle_seconds.argtypes = [ctypes.c_int32, ctypes.c_uint32]
    idle_seconds.restype = ctypes.c_double
    # kCGEventSourceStateHIDSystemState and kCGAnyInputEventType
    return idle_seconds(1, 0xFFFFFFFF) < clock() - start


def wait_for(predicate, timeout=10):
    deadline = clock() + timeout
    while clock() < deadline:
        value = predicate()
        if value:
            return value
        time.sleep(0.003)
    raise TimeoutError(f"Timed out waiting for {predicate.__name__}")


def prepare_profile(seed, path):
    """Refresh the age, never the contents, of cached chart snapshots."""
    clone(seed, path)
    with closing(sqlite3.connect(path / "user/wox.db")) as db, db:
        key = "HomepageWidgetLayout"
        row = db.execute("SELECT value FROM wox_settings WHERE key=?", (key,)).fetchone()
        if not row:
            return 0
        layout = json.loads(row[0])
        charts = []
        for item in layout["Instances"]:
            snapshot = item.get("Snapshot") or {}
            if snapshot.get("Chart") is not None or snapshot.get("Charts") or snapshot.get("ChartPages"):
                charts.append(item)
        updated = (datetime.now().astimezone() - timedelta(seconds=39)).isoformat()
        for item in charts:
            item["UpdatedAt"] = updated
        if charts:
            db.execute("UPDATE wox_settings SET value=? WHERE key=?", (json.dumps(layout), key))
        return len(charts)


@contextmanager
def launch(binary, path):
    """A separate process group belongs only to this invocation and its supervisor."""
    info = path / "automation.json"
    env = {
        k: v
        for k, v in os.environ.items()
        if not k.startswith("WOX_") and k not in ("GOGC", "GOMAXPROCS", "GODEBUG", "GOMEMLIMIT")
    }
    env.update(
        WOX_TEST_DATA_DIR=str(path / "data"),
        WOX_TEST_USER_DIR=str(path / "user"),
        WOX_TEST_DISABLE_TELEMETRY="true",
        WOX_TEST_SKIP_ONBOARDING="true",
        WOX_AUTOMATION_INFO_FILE=str(info),
    )
    with (path / "run.log").open("w") as log:
        start = clock()
        proc = subprocess.Popen(
            [binary], cwd=binary.parent, env=env, stdout=log, stderr=subprocess.STDOUT, start_new_session=True
        )
        try:
            # The supervisor waits until the bootstrap PID has been reaped.
            if proc.wait(timeout=10) != 0:
                raise RuntimeError("Wox bootstrap failed")
            wait_for(info.exists, 40)
            client = Client(json.loads(info.read_text()))
            stats = client.call("perf.runtime_stats")
            ready = (clock() - start) * 1000
            pid = stats["pid"]
            supervisor = int(output("ps", "-o", "ppid=", "-p", str(pid)))
            if os.getpgid(pid) != proc.pid or os.getpgid(supervisor) != proc.pid:
                raise RuntimeError("Unrelated launcher or missing supervisor")
            yield client, pid, supervisor, ready
        finally:
            # Both generations detach the supervisor from a short-lived bootstrap.
            with suppress(ProcessLookupError):
                os.killpg(proc.pid, signal.SIGTERM)
                proc.wait(timeout=10)
                for _ in range(100):
                    time.sleep(0.1)
                    os.killpg(proc.pid, 0)
                os.killpg(proc.pid, signal.SIGKILL)


class Client:
    def __init__(self, info):
        self.info = info

    def call(self, method, **params):
        """Avoid printing private endpoint credentials or results on RPC errors."""
        # Launcher input can restart an idle sample for up to one minute.
        timeout = 65 if method == "perf.idle_monitor" else 10
        conn = http.client.HTTPConnection("localhost", timeout=timeout)
        conn.sock = socket.socket(socket.AF_UNIX)
        conn.sock.settimeout(timeout)
        try:
            conn.sock.connect(self.info["address"])
            body = json.dumps(dict(jsonrpc="2.0", id=1, method=method, params=params))
            conn.request(
                "POST",
                "/",
                body,
                {"Authorization": "Bearer " + self.info["token"], "Content-Type": "application/json"},
            )
            reply = json.load(conn.getresponse())
            if reply.get("error"):
                raise RuntimeError(f"{method} failed: {reply['error'].get('code')}")
            return reply["result"]
        finally:
            conn.close()

    def sees(self, node):
        tree = self.call("semantics.snapshot")["Tree"]
        return any(n["AutomationID"] == node for n in tree["Nodes"] or [])

    def visible(self):
        return self.call("window.state", instanceName="primary")["visible"]

    def change(self, value):
        self.call("semantics.perform", automationId="launcher.query.input", action="set_value", value=value)

    def show(self):
        self.call("render.metrics.reset")
        start = clock()
        self.call("window.show")
        wait_for(
            lambda: self.visible()
            and self.sees("launcher.query.input")
            and self.call("render.metrics")["presentedFrameCount"] > 0
        )
        return (clock() - start) * 1000

    def hide(self):
        self.call("window.hide")
        wait_for(lambda: not self.visible())

    def settings(self):
        start = clock()
        self.call("window.open_settings", path="")
        wait_for(lambda: self.sees("settings-search-field"))
        return (clock() - start) * 1000

    def close_settings(self):
        self.call("window.hide")
        wait_for(lambda: self.sees("launcher.query.input"))

    def query(self, text, *, since=None):
        """Reject retained results from earlier generations, including repeated text."""
        previous = self.call("perf.query_state")["queryId"]
        start, first = clock(), None
        self.change(text)
        while clock() - start < 10:
            state = self.call("perf.query_state")
            elapsed = (clock() - start) * 1000
            if state["queryText"] == text and state["queryId"] != previous:
                if state["visible"] and first is None:
                    first = (clock() - since) * 1000 if since is not None else elapsed
                if state["complete"]:
                    return first, elapsed, state["resultCount"]
            time.sleep(0.003)
        raise TimeoutError("Current result did not complete")


class Tree:
    """Keep the sampler outside the Wox tree and sample it only on request."""

    def __init__(self, probe, root, pid):
        self.probe = probe
        self.root = str(root)
        self.pid = str(pid)

    def read(self):
        self.probe.stdin.write(self.root + "\n")
        self.probe.stdin.flush()
        rows = json.loads(self.probe.stdout.readline())
        if rows[self.pid]["Parent"] != int(self.root):
            raise RuntimeError("Launcher was replaced during measurement")
        return {"time": clock(), "rows": rows}

    def memory(self, sample):
        rows = sample["rows"]
        return {
            "main": rows[self.pid]["Bytes"],
            "tree": sum(r["Bytes"] for r in rows.values()),
            "supervisor": rows[self.root]["Bytes"],
            "count": len(rows),
        }

    def block(self, client, workload):
        """Count only observed CPU deltas. Short-lived helpers can escape sampling."""
        before = client.call("baseline.stats")
        samples = [self.read()]
        result = workload(lambda: samples.append(self.read()))
        samples.append(self.read())
        after = client.call("baseline.stats")
        window = {}
        if "at_us" in before:
            window["window_us"] = [before.pop("at_us"), after.pop("at_us")]
        had_input = input_during(samples[0]["time"])
        seconds = samples[-1]["time"] - samples[0]["time"]
        cpu = {}
        intervals = []
        for prev, cur in zip(samples, samples[1:]):
            for pid, row in cur["rows"].items():
                delta = row["CPU"] - prev["rows"].get(pid, row)["CPU"]
                cpu[pid] = cpu.get(pid, 0) + max(delta, 0)
            intervals.append([cur["time"] - samples[0]["time"], cpu[self.pid], sum(cpu.values())])
        # Counts alone cannot distinguish a persistent host from a temporary
        # child during a spike. Keep the OS process names only in local JSON.
        processes = {}
        for index, sample in enumerate(samples):
            for pid, row in sample["rows"].items():
                proc = processes.setdefault(
                    pid, dict(name=row["Name"], parent=row["Parent"], cpu_ns=cpu.get(pid, 0), bytes=[])
                )
                proc["bytes"].append([index, row["Bytes"]])
        return dict(
            result=result,
            seconds=seconds,
            input_detected=had_input,
            main_cpu=cpu[self.pid] / 1e9,
            tree_cpu=sum(cpu.values()) / 1e9,
            intervals=intervals,
            processes=processes,
            memory=[self.memory(s) for s in samples],
            **window,
            **{key: after[key] - before[key] for key in before},
        )


def read_timeline(client, profile):
    """Drain once after all measurements so serialization cannot inflate a checkpoint."""
    client.call("baseline.timeline.stop")
    with (profile / "automation.json.memory").open() as stream:
        rows = [json.loads(line) for line in stream]
    if not rows or rows[0].get("kind") != "start" or rows[-1].get("kind") != "stop":
        raise ValueError("Incomplete memory timeline")
    return rows


def replay(client, sample, inputs, clear):
    """Observe current results, then either return home or append the next prefix."""
    client.call("render.metrics.reset")
    queries = []
    for text in inputs:
        queries.append(client.query(text))
        sample()
        time.sleep(0.035 if clear else 0.045)
        if clear:
            client.change("")
            time.sleep(0.030)
    if not client.visible():
        raise RuntimeError("Launcher lost visibility during replay")
    frames = client.call("render.metrics")
    return dict(queries=queries, presented=frames["presentedFrameCount"], dropped=frames["droppedFrameCount"])


def prefixes():
    words = [q for q in QUERIES if len(q) >= 4 and q.isalpha()]
    return [word[:i] for word in random.Random(47).choices(words, k=30) for i in range(1, 5)]


def idle(sample, seconds):
    """Do not poll the UI while hidden. Use external sampling across cleanup deadlines."""
    start = clock()
    for i in range(1, seconds + 1):
        time.sleep(max(0, start + i - clock()))
        sample()


def exercise(client, tree, startup_ms, seconds):
    """One supervised launcher per arm, from fresh process through post-idle use."""
    data = dict(start_ms=startup_ms, pid=int(tree.pid), supervisor=int(tree.root))
    start = clock()
    if not client.visible():
        client.show()
    wait_for(
        lambda: client.sees("launcher.query.input")
        and client.call("render.metrics")["presentedFrameCount"] > 0
    )
    data["ready_ms"] = startup_ms + (clock() - start) * 1000
    data["start_memory"] = tree.memory(tree.read())
    time.sleep(3)
    data["first_query"] = client.query("settings")
    client.change("")
    time.sleep(0.3)
    rng = random.Random(11)
    queries = rng.choices(QUERIES, k=120)
    replay(client, lambda: None, queries[:40], True)
    client.hide()
    time.sleep(10)

    # Measure the full trip separately. Individual phase medians cannot be added.
    data["wakes"] = []
    for _ in range(12):
        start = clock()
        shown = client.show()
        first, _, _ = client.query("1+1", since=start)
        if first is None:
            raise RuntimeError("Missing calculator result")
        client.call("render.metrics.reset")
        cleared = clock()
        client.change("")
        wait_for(
            lambda: client.call("perf.query_state")["queryText"] == ""
            and client.call("render.metrics")["presentedFrameCount"] > 0
        )
        data["wakes"].append([shown, first, (clock() - cleared) * 1000])
        time.sleep(0.08)
        client.hide()
        time.sleep(0.15)
    client.show()
    client.change("")
    time.sleep(0.5)
    data["home"] = tree.memory(tree.read())
    data["clear"] = tree.block(client, lambda take: replay(client, take, queries[40:], True))
    data["prefix"] = tree.block(client, lambda take: replay(client, take, prefixes(), False))
    client.change("")
    data["widgets"] = tree.block(client, lambda take: idle(take, 5))
    client.hide()
    time.sleep(1)
    data["settings"] = []
    for _ in range(3):
        before = tree.read()
        opened = client.settings()
        time.sleep(1)
        active = tree.read()
        client.close_settings()
        time.sleep(1)
        closed = tree.read()
        data["settings"].append(
            dict(
                ms=opened,
                active=tree.memory(active),
                closed=tree.memory(closed),
                before=tree.memory(before),
                transient=sorted(active["rows"].keys() - before["rows"].keys() - closed["rows"].keys()),
            )
        )
    if client.visible():
        raise RuntimeError("Launcher remained visible after closing settings")
    print("hidden", tree.pid, seconds, "seconds", flush=True)
    data["idle"] = tree.block(client, lambda take: idle(take, seconds))
    if client.visible():
        raise RuntimeError("Launcher became visible while idle")
    data["resume_ms"] = client.show()
    data["resume_query"] = client.query("1+1")
    client.hide()
    return data
