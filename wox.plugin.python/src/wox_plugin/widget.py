"""Widget handler inputs and display snapshots in their wire representation."""

from typing import Any, Dict, List, Literal, TypedDict


class WidgetRequest(TypedDict):
    InstanceId: str
    WidgetId: str
    Settings: Dict[str, str]


class GetWidgetSnapshotsOption(TypedDict):
    Reason: Literal["open", "interval", "background", "manual"]
    Instances: List[WidgetRequest]


class WidgetMetric(TypedDict, total=False):
    Style: Literal["ring", "dial"]
    Label: str
    Value: str
    Unit: str
    Fraction: float


class _WidgetClockRequired(TypedDict):
    ElapsedMs: int


class WidgetClock(_WidgetClockRequired, total=False):
    DurationMs: int
    ObservedAtMs: int
    Running: bool
    Countdown: bool


class _WidgetActionRequired(TypedDict):
    Id: str
    Title: str


class WidgetAction(_WidgetActionRequired, total=False):
    ToolbarTitle: str
    SearchAliases: List[str]


class _WidgetItemRequired(TypedDict):
    Id: str
    Title: str


class WidgetItem(_WidgetItemRequired, total=False):
    Subtitle: str
    Accessory: str
    Icon: str
    ActionId: str


class _WidgetStatusRequired(TypedDict):
    Title: str


class WidgetStatus(_WidgetStatusRequired, total=False):
    Description: str


class _WidgetMediaRequired(TypedDict):
    Title: str


class WidgetMedia(_WidgetMediaRequired, total=False):
    Subtitle: str
    Cover: str
    Position: WidgetClock
    PlayPauseActionId: str
    PreviousActionId: str
    NextActionId: str


class _WidgetTextSpanRequired(TypedDict):
    Text: str


class WidgetTextSpan(_WidgetTextSpanRequired, total=False):
    Tone: Literal["neutral", "positive", "negative"]


class _WidgetChartPageRequired(TypedDict):
    Chart: Dict[str, Any]


class WidgetChartPage(_WidgetChartPageRequired, total=False):
    Title: str
    TitleIcon: str
    TitleAccessory: List[WidgetTextSpan]
    ActionId: str


class _WidgetSnapshotRequired(TypedDict):
    InstanceId: str


class WidgetSnapshot(_WidgetSnapshotRequired, total=False):
    UpdatedAtMs: int
    Title: str
    TitleIcon: str
    TitleAccessory: List[WidgetTextSpan]
    Stats: List[WidgetMetric]
    Gauges: List[WidgetMetric]
    Chart: Dict[str, Any]
    Charts: List[Dict[str, Any]]
    ChartPages: List[WidgetChartPage]
    ListLayout: Literal["rows", "tiles"]
    Items: List[WidgetItem]
    Status: WidgetStatus
    Timer: WidgetClock
    Media: WidgetMedia
    Actions: List[WidgetAction]
    Error: str


class GetWidgetSnapshotsResult(TypedDict):
    Snapshots: List[WidgetSnapshot]


class RunWidgetActionOption(TypedDict):
    InstanceId: str
    WidgetId: str
    Settings: Dict[str, str]
    ActionId: str


class RunWidgetActionResult(TypedDict):
    Success: bool

