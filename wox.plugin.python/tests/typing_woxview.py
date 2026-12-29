"""Static typing examples for the shared WoxView wire contract."""

from wox_plugin import WoxViewEventData, WoxViewTree
from wox_plugin.models.woxview import WoxViewButtonNode, WoxViewColumnNode, WoxViewImageProps, WoxViewNode, WoxViewTextNode

label: WoxViewTextNode = {"type": "text", "props": {"text": "Count: 0"}}
increment: WoxViewButtonNode = {
    "type": "button",
    "key": "increment",
    "props": {"label": "Add", "onPress": {"$handler": "increment"}},
}
counter_children: list[WoxViewNode] = []
counter_children.append(label)
counter_children.append(increment)
counter_root: WoxViewColumnNode = {"type": "column", "children": counter_children}
counter: WoxViewTree = {"version": 1, "root": counter_root}
event: WoxViewEventData = {"Handler": "increment", "Args": [], "Key": "increment"}

bar: WoxViewTree = {"version": 1, "root": {"type": "bar-chart", "props": {"values": [-5, 10], "pointLabels": ["loss", "profit"], "chart": {"barWidth": 0.7, "showGrid": True}}}}
scatter: WoxViewTree = {"version": 1, "root": {"type": "scatter-chart", "props": {"points": [{"x": 2, "y": 4, "label": "walk"}], "chart": {"showXAxis": True, "xValueSuffix": " h"}}}}
pie: WoxViewTree = {"version": 1, "root": {"type": "pie-chart", "props": {"values": [60, 40], "chart": {"innerRadius": 0.5, "colors": ["$accent", "$textSecondary"]}}}}

bad_image: WoxViewImageProps = {}  # type: ignore[assignment]

stopwatch: WoxViewTree = {
    "version": 1,
    "root": {"type": "timer", "props": {"direction": "up", "format": "HH:MM:SS", "elapsed": 1234, "running": True, "animate": True}},
}
countdown: WoxViewTree = {
    "version": 1,
    "root": {
        "type": "timer",
        "props": {
            "direction": "down",
            "format": "MM:SS.SSS",
            "duration": 1500000,
            "elapsed": 120000,
            "running": True,
            "paused": False,
            "playbackId": "focus-1",
            "onComplete": {"$handler": "done"},
        },
    },
}

marker: WoxViewTree = {
    "version": 1,
    "root": {
        "type": "path",
        "props": {"path": [{"op": "M", "values": [0, 0]}, {"op": "L", "values": [1, 0]}, {"op": "L", "values": [0, 1]}, {"op": "Z"}]},
    },
}
pulse: WoxViewTree = {
    "version": 1,
    "root": {
        "type": "morph-path",
        "props": {
            "keyframes": [
                {"at": 0, "path": [{"op": "M", "values": [0, 0]}, {"op": "L", "values": [1, 0]}, {"op": "L", "values": [0, 1]}]},
                {"at": 1, "path": [{"op": "M", "values": [0, 0]}, {"op": "L", "values": [1, 0]}, {"op": "L", "values": [1, 1]}]},
            ],
            "timeline": {
                "duration": 500,
                "motionPath": {"points": [{}, {"x": 16, "yPercent": 20}, {"y": 24}], "closed": True},
                "keyframes": [{"at": 0, "progress": 0, "pathProgress": 0}, {"at": 500, "progress": 1, "pathProgress": 1}],
            },
        },
    },
}

leaf: WoxViewTree = {
    "version": 1,
    "root": {
        "type": "path-deform",
        "props": {
            "layers": [{"color": "$accent", "path": [{"op": "M", "values": [0, 0.5]}, {"op": "Q", "values": [0.5, 0.1, 1, 0.5]}]}],
            "keyframes": [
                {"at": 0, "points": [{"x": 0.1, "y": 0.5}, {"x": 0.9, "y": 0.5}]},
                {"at": 1, "points": [{"x": 0.1, "y": 0.5}, {"x": 0.9, "y": 0.2}]},
            ],
            "timeline": {"duration": 800, "keyframes": [{"at": 0, "progress": 0}, {"at": 800, "progress": 1}]},
        },
    },
}

textured_badge: WoxViewTree = {
    "version": 1,
    "root": {
        "type": "drawing",
        "props": {
            "width": 80,
            "height": 40,
            "symbols": [{"name": "dot", "width": 8, "height": 8, "items": [{"kind": "circle", "x": 4, "y": 4, "radius": 2}]}],
            "items": [
                {"kind": "rects", "rects": [0, 0, 1, 1, 1, 1, 1, 1]},
                {"kind": "grain", "grain": {"count": 120, "width": 0.8, "seed": 7}, "fill": "#FFFFFF40"},
                {
                    "kind": "ellipse",
                    "x": 40,
                    "y": 20,
                    "radiusX": 34,
                    "radiusY": 16,
                    "pattern": "dot",
                    "stroke": {"width": 1, "color": "$accent"},
                }
            ],
        },
    },
}
