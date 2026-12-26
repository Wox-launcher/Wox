"""Widget handler inputs and display snapshots in their wire representation."""

from typing import Any, Dict, List, Literal, Optional, Protocol, TypedDict

from .models.context import Context

from .models.woxview import WoxViewColor


class _WidgetRequestRequired(TypedDict):
    InstanceId: str
    WidgetId: str
    Settings: Dict[str, str]


class WidgetRequest(_WidgetRequestRequired, total=False):
    Width: int


WidgetReason = Literal["open", "interval", "background", "manual", "resize"]


class RefreshWidget(WidgetRequest):
    Surface: Literal["homepage", "desktop"]
    Reason: WidgetReason


class _RefreshTargets(TypedDict):
    Widgets: List[RefreshWidget]
    Candidates: List[RefreshWidget]


class RefreshOption(_RefreshTargets, total=False):
    """Only scheduled work and required widgets authorize additional fetches."""

    Scheduled: bool


class GetWidgetSnapshotsOption(TypedDict):
    Reason: WidgetReason
    Instances: List[WidgetRequest]


class WidgetMetric(TypedDict, total=False):
    Id: str
    Subtitle: str
    Icon: str
    IconTint: WoxViewColor
    Color: WoxViewColor
    IsStale: bool
    Tooltip: str
    ActionIds: List[str]
    Style: Literal["ring", "dial"]
    Label: str
    Value: str
    Unit: str
    Accessories: List["WidgetTextSpan"]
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
    Title: str


class WidgetItem(_WidgetItemRequired, total=False):
    Id: str
    SubtitleColor: WoxViewColor
    IconTint: WoxViewColor
    IconTooltip: str
    Accessories: List["WidgetTextSpan"]
    ActionIds: List[str]
    Subtitle: str
    Accessory: str
    Icon: str
    ActionId: str


class _WidgetStatusRequired(TypedDict):
    Title: str


class WidgetEmptyState(_WidgetStatusRequired, total=False):
    Subtitle: str
    Icon: str
    IconTint: WoxViewColor


class WidgetStatus(_WidgetStatusRequired, total=False):
    Description: str


class WidgetTimer(TypedDict, total=False):
    ElapsedMs: int
    DurationMs: int
    ObservedAtMs: int
    Running: bool
    Countdown: bool
    EndsAtMs: int
    StartedAtMs: int
    PausedAtMs: int
    Subtitle: str
    Color: WoxViewColor


class _WidgetMediaRequired(TypedDict):
    Title: str


class WidgetMedia(_WidgetMediaRequired, total=False):
    Subtitle: str
    Cover: str
    AppIcon: str
    Position: WidgetClock | WidgetTimer
    PlayPauseActionId: str
    PreviousActionId: str
    NextActionId: str


class WidgetTimedPoint(TypedDict):
    Time: int
    Value: Optional[float]


class WidgetLineSeries(TypedDict, total=False):
    Values: List[Optional[float]]
    Points: List[WidgetTimedPoint]
    Color: WoxViewColor
    Min: float
    Max: float
    Start: int
    End: int
    ReferenceLine: float


class WidgetTextSpan(TypedDict, total=False):
    Text: str
    Icon: str
    IconTint: WoxViewColor
    Color: WoxViewColor
    Tooltip: str
    Tone: Literal["neutral", "positive", "negative"]


class _WidgetChartRequired(TypedDict):
    type: Literal["line-chart", "bar-chart", "pie-chart", "scatter-chart"]


class WidgetChart(_WidgetChartRequired, total=False):
    Id: str
    Title: str
    ActionIds: List[str]
    Accessories: List[WidgetTextSpan]
    Series: WidgetLineSeries
    props: Dict[str, Any]


class _WidgetChartPageRequired(TypedDict):
    Chart: WidgetChart | Dict[str, Any]


class WidgetChartPage(_WidgetChartPageRequired, total=False):
    Title: str
    TitleIcon: str
    TitleAccessory: List[WidgetTextSpan]
    ActionId: str


class _WidgetSnapshotRequired(TypedDict):
    InstanceId: str


class WidgetSnapshot(_WidgetSnapshotRequired, total=False):
    UpdatedAtMs: int
    EmptyState: WidgetEmptyState
    CardActionIds: List[str]
    GaugeStyle: Literal["ring", "dial"]
    Title: str
    TitleIcon: str
    TitleAccessory: List[WidgetTextSpan]
    Stats: List[WidgetMetric]
    Gauges: List[WidgetMetric]
    Chart: WidgetChart | Dict[str, Any]
    Charts: List[WidgetChart] | List[Dict[str, Any]]
    ChartPages: List[WidgetChartPage]
    ListLayout: Literal["rows", "tiles"]
    Items: List[WidgetItem]
    Status: WidgetStatus
    Timer: WidgetTimer | WidgetClock
    Media: WidgetMedia
    Actions: List[WidgetAction]
    Error: str


class RefreshResult(TypedDict):
    Snapshots: List[WidgetSnapshot]


class RefreshProvider(Protocol):
    """Optional provider for plugins declaring unifiedRefresh."""

    async def refresh(self, ctx: Context, option: RefreshOption) -> RefreshResult: ...


class GetWidgetSnapshotsResult(TypedDict):
    Snapshots: List[WidgetSnapshot]


class RunWidgetActionOption(TypedDict):
    InstanceId: str
    WidgetId: str
    Settings: Dict[str, str]
    ActionId: str


class RunWidgetActionResult(TypedDict):
    Success: bool
