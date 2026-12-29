#!/usr/bin/env python3
"""Preview a Wox theme as a PNG, state matrix or MP4 without installing it."""

import argparse
import base64
import json
import math
import shutil
import subprocess
import sys
import tempfile
import urllib.error
import urllib.request
from pathlib import Path

from install_wox_theme import (
    InstallError,
    _loopback_opener,
    resolve_api_port,
    resolve_api_token,
    resolve_wox_data_dir,
    validate_local_input,
)

STATES = ("idle", "widgets", "home-results", "home-mixed", "searching", "actions", "preview")


def capture(opener, port, token, payload, output):
    """Require explicit acknowledgement so an older server cannot fake a replay."""
    request = urllib.request.Request(
        f"http://127.0.0.1:{port}/api/v1/themes/preview",
        data=json.dumps(payload, allow_nan=False).encode(),
        headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
    )
    with opener.open(request, timeout=35) as response:
        result = json.load(response)
    if "events" in payload and result.get("replay") is not True:
        raise InstallError("Wox did not acknowledge events. Use a build with theme preview replay.")
    png = base64.b64decode(result.pop("png"), validate=True)
    if not png.startswith(b"\x89PNG\r\n\x1a\n"):
        raise InstallError("Invalid PNG returned by Wox.")
    output.write_bytes(png)
    return result


def matrix(render, payload, output):
    """Keep previous comparisons intact if a server rejects a new state."""
    if output.exists():
        raise InstallError("Choose a new output directory for --matrix.")
    rows = []
    with tempfile.TemporaryDirectory(dir=output.parent) as tmp:
        folder = Path(tmp) / "frames"
        folder.mkdir()
        for width in sorted({360, payload["width"], 1200}):
            for state in (*STATES, "reduced", "long-query"):
                case = dict(payload, width=width, state=state)
                if state == "reduced":
                    case.update(state="searching", reducedMotion=True)
                if state == "long-query":
                    case.update(state="idle", events=[{"at": 0, "action": "Query",
                                "text": "Search a long document title with several keywords and filters"}])
                name = f"{width}-{state}.png"
                result = render(case, folder / name)
                rows.append({"file": name, "options": case, **result})
        (folder / "index.json").write_text(json.dumps(rows, indent=2), encoding="utf-8")
        folder.rename(output)
    return {"frames": len(rows), "index": str(output / "index.json")}


def movie(render, payload, output, duration, fps):
    """Replay the same prefix at each sample. Pad changing launcher heights without scaling."""
    if not 1 <= fps <= 60 or not 0 < duration <= 1800 / fps:
        raise InstallError("Use 1..60 fps and a positive duration of at most 1800 frames.")
    count = math.ceil(duration * fps)
    if payload["timeMs"] + round((count - 1) * 1000 / fps) > 600000:
        raise InstallError("Movie ends after the 600000 ms preview limit.")
    ffmpeg = shutil.which("ffmpeg")
    if not ffmpeg:
        raise InstallError("MP4 requires ffmpeg with libx264. PNG previews need no encoder.")
    width = height = 0
    warnings = {}
    with tempfile.TemporaryDirectory(dir=output.parent) as tmp:
        folder = Path(tmp)
        for i in range(count):
            at = payload["timeMs"] + round(i * 1000 / fps)
            frame = render(dict(payload, timeMs=at), folder / f"{i:06d}.png")
            width, height = max(width, frame["width"]), max(height, frame["height"])
            for item in frame.get("diagnostics") or []:
                key = (item["code"], item["target"])
                warnings.setdefault(key, {"firstMs": at, **item})
        target = folder / "preview.mp4"
        pad = f"pad={width + width % 2}:{height + height % 2}:0:0,format=yuv420p"
        subprocess.run([ffmpeg, "-v", "error", "-nostdin", "-framerate", str(fps),
                        "-i", str(folder / "%06d.png"), "-vf", pad, "-c:v", "libx264",
                        "-crf", "16", "-movflags", "+faststart", str(target)], check=True)
        target.replace(output)
    return {"frames": count, "fps": fps, "diagnostics": list(warnings.values())}


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("path", type=Path)
    parser.add_argument("output", type=Path, help="PNG, MP4 or a new directory for --matrix")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--matrix", action="store_true", help="compare states at 360, requested and 1200 widths")
    mode.add_argument("--duration", type=float, help="MP4 duration in seconds, at most 1800 frames")
    parser.add_argument("--fps", type=int, default=24)
    parser.add_argument("--events", type=Path, help="ordered JSON array of synthetic events")
    parser.add_argument("--state", choices=STATES, default="searching")
    parser.add_argument("--width", type=int, default=800)
    parser.add_argument("--scale", type=float, default=1)
    parser.add_argument("--time-ms", type=int, default=0, help="sample or movie start, in milliseconds")
    parser.add_argument("--seed", type=int, default=0)
    parser.add_argument("--appearance", choices=["light", "dark"])
    parser.add_argument("--reduced-motion", action="store_true")
    parser.add_argument("--data-dir")
    parser.add_argument("--port", type=int)
    parser.add_argument("--token")
    args = parser.parse_args(argv)
    try:
        source = validate_local_input(args.path)
        output = args.output.expanduser().resolve()
        if args.matrix and (args.events or args.reduced_motion or args.state != "searching"):
            raise InstallError("--matrix supplies its own states, events and reduced motion.")
        suffix = ".mp4" if args.duration is not None else ".png"
        if not args.matrix and output.suffix.lower() != suffix:
            raise InstallError(f"Choose a {suffix} output path.")
        payload = {
            "path": str(source), "state": args.state, "width": args.width, "scale": args.scale,
            "timeMs": args.time_ms, "seed": args.seed, "appearance": args.appearance or "",
            "reducedMotion": args.reduced_motion, "diagnostics": True,
        }
        if args.events:
            events = json.loads(args.events.expanduser().read_text(encoding="utf-8"))
            if not isinstance(events, list) or not 1 <= len(events) <= 32:
                raise InstallError("Expected a JSON array of 1..32 events.")
            payload["events"] = events
        data_dir = resolve_wox_data_dir(args.data_dir)
        port = resolve_api_port(data_dir, args.port)
        token = resolve_api_token(data_dir, args.token)
        opener = _loopback_opener()

        def render(case, target):
            return capture(opener, port, token, case, target)

        if args.matrix:
            result = matrix(render, payload, output)
        elif args.duration is not None:
            result = movie(render, payload, output, args.duration, args.fps)
        else:
            result = render(payload, output)
        print(json.dumps({"output": str(output), **result}, ensure_ascii=False))
        return 0
    except urllib.error.HTTPError as exc:
        print(f"HTTP {exc.code} {exc.read().decode(errors='replace')}", file=sys.stderr)
    except (OSError, InstallError, ValueError, TypeError, KeyError, subprocess.CalledProcessError) as exc:
        print(str(exc), file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
