import unittest
from typing import get_type_hints

import wox_plugin
from wox_plugin import widget as widget_mod
from wox_plugin.widget import WidgetChart, WidgetEmptyState, WidgetItem, WidgetMetric, WidgetSnapshot, WidgetTimer


class WidgetContractTest(unittest.TestCase):
    def test_top_level_widget_reexports(self) -> None:
        expected = [
            "GetWidgetSnapshotsOption",
            "GetWidgetSnapshotsResult",
            "RunWidgetActionOption",
            "RunWidgetActionResult",
            "WidgetAction",
            "WidgetChart",
            "WidgetChartPage",
            "WidgetClock",
            "WidgetEmptyState",
            "WidgetItem",
            "WidgetLineSeries",
            "WidgetMedia",
            "WidgetMetric",
            "WidgetRequest",
            "WidgetSnapshot",
            "WidgetStatus",
            "WidgetTextSpan",
            "WidgetTimedPoint",
            "WidgetTimer",
        ]
        for name in expected:
            self.assertIn(name, wox_plugin.__all__)
            self.assertIs(getattr(wox_plugin, name), getattr(widget_mod, name))

    def test_empty_timer_and_collection_fields(self) -> None:
        idle: WidgetSnapshot = {
            "InstanceId": "focus",
            "EmptyState": {"Title": "Ready?", "Subtitle": "Start a session", "Icon": "relative:inbox.svg", "IconTint": "$textSecondary"},
            "CardActionIds": ["start"],
            "Actions": [{"Id": "start", "Title": "Start"}],
        }
        self.assertEqual(WidgetEmptyState.__required_keys__, {"Title"})
        self.assertIn("Icon", WidgetEmptyState.__optional_keys__)
        self.assertIn("IconTint", WidgetEmptyState.__optional_keys__)
        self.assertIs(get_type_hints(WidgetSnapshot)["EmptyState"], WidgetEmptyState)
        self.assertEqual(idle["EmptyState"]["Subtitle"], "Start a session")
        timer: WidgetTimer = {"EndsAtMs": 12000, "Color": {"light": "$accent", "dark": "#86efac"}}
        self.assertIn("EndsAtMs", timer)
        self.assertIn("PausedAtMs", WidgetTimer.__optional_keys__)
        self.assertIn("ActionIds", WidgetMetric.__optional_keys__)
        self.assertIn("Accessories", WidgetItem.__optional_keys__)
        self.assertIn("Series", WidgetChart.__optional_keys__)
