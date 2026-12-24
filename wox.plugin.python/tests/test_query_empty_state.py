import json
import unittest

from wox_plugin import QueryEmptyState, QueryLayout, QueryResponse


class QueryEmptyStateTest(unittest.TestCase):
    def test_optional_state_preserves_positional_arguments(self):
        legacy = QueryResponse([], [], QueryLayout(), None)
        self.assertNotIn("EmptyState", json.loads(legacy.to_json()))
        legacy.empty_state = QueryEmptyState("i18n:none")
        self.assertEqual(json.loads(legacy.to_json())["EmptyState"], {"Title": "i18n:none"})

    def test_title_and_subtitle(self):
        response = QueryResponse(empty_state=QueryEmptyState(title="No bookmarks", sub_title="Add one"))
        payload = json.loads(response.to_json())
        self.assertEqual(payload["EmptyState"], {"Title": "No bookmarks", "SubTitle": "Add one"})
        self.assertEqual(payload["Results"], [])
