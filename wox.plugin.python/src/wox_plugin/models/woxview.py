"""Generated WoxView wire types. Keys match the JSON protocol."""

from __future__ import annotations

from typing import Any, Literal, NoReturn, TypeAlias, TypedDict


class WoxViewAnimationRequired(TypedDict):
    type: Literal["pulse", "spin", "shimmer"]


class WoxViewAnimation(WoxViewAnimationRequired, total=False):
    duration: int | None


class WoxViewColorVariant3(TypedDict):
    dark: str
    light: str


class WoxViewDrawingItemVariant1Required(TypedDict):
    kind: Literal["path"]
    path: list[WoxViewDrawingItemVariant1PathItem]


class WoxViewDrawingItemVariant1(WoxViewDrawingItemVariant1Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    pattern: str
    radialGradient: WoxViewRadialGradient
    stroke: WoxViewDrawingStroke


class WoxViewDrawingItemVariant2Required(TypedDict):
    kind: Literal["circle"]
    radius: float


class WoxViewDrawingItemVariant2(WoxViewDrawingItemVariant2Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    pattern: str
    radialGradient: WoxViewRadialGradient
    stroke: WoxViewDrawingStroke
    x: float
    y: float


class WoxViewDrawingItemVariant3Required(TypedDict):
    kind: Literal["ellipse"]
    radiusX: float
    radiusY: float


class WoxViewDrawingItemVariant3(WoxViewDrawingItemVariant3Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    pattern: str
    radialGradient: WoxViewRadialGradient
    stroke: WoxViewDrawingStroke
    x: float
    y: float


class WoxViewDrawingItemVariant4Required(TypedDict):
    kind: Literal["arc"]
    radius: float
    sweep: float


class WoxViewDrawingItemVariant4(WoxViewDrawingItemVariant4Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    pattern: str
    radialGradient: WoxViewRadialGradient
    start: float
    stroke: WoxViewDrawingStroke
    x: float
    y: float


class WoxViewDrawingItemVariant5Required(TypedDict):
    kind: Literal["use"]
    symbol: str


class WoxViewDrawingItemVariant5(WoxViewDrawingItemVariant5Required, total=False):
    rotate: float
    scale: Literal[0] | float
    tint: WoxViewColor
    x: float
    y: float


class WoxViewDrawingItemVariant6Required(TypedDict):
    grain: WoxViewDrawingItemVariant6Grain
    kind: Literal["grain"]


class WoxViewDrawingItemVariant6(WoxViewDrawingItemVariant6Required, total=False):
    fill: WoxViewColor


class WoxViewDrawingItemVariant7Required(TypedDict):
    kind: Literal["rects"]
    rects: list[float]


class WoxViewDrawingItemVariant7(WoxViewDrawingItemVariant7Required, total=False):
    fill: WoxViewColor


class WoxViewDrawingStrokeRequired(TypedDict):
    width: float


class WoxViewDrawingStroke(WoxViewDrawingStrokeRequired, total=False):
    cap: Literal["butt", "round", "square"]
    color: WoxViewColor
    join: Literal["miter", "round", "bevel"]


class WoxViewDropRuleRequired(TypedDict):
    type: str


class WoxViewDropRule(WoxViewDropRuleRequired, total=False):
    positions: list[Literal["before", "inside", "after"]]


class WoxViewDropTargetRequired(TypedDict):
    accept: list[WoxViewDropRule]
    onDrop: WoxViewHandler


class WoxViewDropTarget(WoxViewDropTargetRequired, total=False):
    horizontal: bool
    onHoverInside: WoxViewHandler | None


class WoxViewEdgesVariant2(TypedDict, total=False):
    bottom: WoxViewSize
    horizontal: WoxViewSize
    left: WoxViewSize
    right: WoxViewSize
    top: WoxViewSize
    vertical: WoxViewSize


class WoxViewEventData(TypedDict):
    Args: list[Any]
    Handler: str
    Key: str


class WoxViewGradientStopRequired(TypedDict):
    color: WoxViewColor


class WoxViewGradientStop(WoxViewGradientStopRequired, total=False):
    offset: float


WoxViewHandler = TypedDict("WoxViewHandler", {"$handler": str})


class WoxViewLinearGradientRequired(TypedDict):
    stops: list[WoxViewGradientStop]


class WoxViewLinearGradient(WoxViewLinearGradientRequired, total=False):
    x1: float
    x2: float
    y1: float
    y2: float


class WoxViewMarkdownInlineStyle(TypedDict, total=False):
    backgroundColor: WoxViewColor
    borderColor: WoxViewColor
    borderRadius: WoxViewSize
    borderWidth: WoxViewSize
    color: WoxViewColor
    fontFamily: Literal["", "ui", "monospace"]
    fontWeight: Literal["", "regular", "semibold", "bold"]
    italic: bool | None
    underline: bool | None


class WoxViewMarkdownLinkStyleRequired(TypedDict):
    scheme: str


class WoxViewMarkdownLinkStyle(WoxViewMarkdownLinkStyleRequired, total=False):
    interactive: bool | None
    style: WoxViewMarkdownInlineStyle


class WoxViewMorphTimelineRequired(TypedDict):
    duration: int
    keyframes: list[WoxViewMorphTimelineKeyframesItem]


class WoxViewMorphTimeline(WoxViewMorphTimelineRequired, total=False):
    elapsed: int
    loop: bool
    motionPath: WoxViewMotionPath | None
    paused: bool
    playbackId: str


class WoxViewMotionPathRequired(TypedDict):
    points: list[WoxViewMotionPoint]


class WoxViewMotionPath(WoxViewMotionPathRequired, total=False):
    closed: bool
    orientToPath: bool
    paced: bool


class WoxViewMotionPoint(TypedDict, total=False):
    x: float
    xPercent: float
    y: float
    yPercent: float


class WoxViewPresenceAnimationVariant2Required(TypedDict):
    type: Literal["fade", "slideUp", "scale"]


class WoxViewPresenceAnimationVariant2(WoxViewPresenceAnimationVariant2Required, total=False):
    duration: int | None


class WoxViewRadialGradientRequired(TypedDict):
    radius: float
    stops: list[WoxViewGradientStop]


class WoxViewRadialGradient(WoxViewRadialGradientRequired, total=False):
    x: float
    y: float


class WoxViewStateStyle(TypedDict, total=False):
    backgroundColor: WoxViewColor | None
    borderBottomWidth: WoxViewSize | None
    borderColor: WoxViewColor | None
    borderLeftWidth: WoxViewSize | None
    borderRadius: WoxViewSize | None
    borderRightWidth: WoxViewSize | None
    borderTopWidth: WoxViewSize | None
    borderWidth: WoxViewSize | None
    color: WoxViewColor | None
    opacity: float | None


class WoxViewStyle(TypedDict, total=False):
    alignItems: Literal["", "start", "center", "end", "stretch"]
    alignSelf: Literal["", "start", "center", "end", "stretch"]
    aspectRatio: float | None
    backgroundColor: WoxViewColor
    borderBottomWidth: WoxViewSize | None
    borderColor: WoxViewColor
    borderLeftWidth: WoxViewSize | None
    borderRadius: WoxViewSize
    borderRightWidth: WoxViewSize | None
    borderTopWidth: WoxViewSize | None
    borderWidth: WoxViewSize
    bottom: WoxViewSize | None
    color: WoxViewColor
    flex: float
    flipX: bool
    flipY: bool
    floating: bool
    fontFamily: Literal["", "ui", "monospace"]
    fontSize: WoxViewSize
    fontWeight: Literal["", "regular", "semibold", "bold"]
    gap: WoxViewSize
    height: WoxViewSize
    italic: bool
    justifyContent: Literal["", "start", "center", "end", "space-between"]
    left: WoxViewSize | None
    lineHeight: WoxViewSize
    margin: WoxViewEdges
    maxHeight: WoxViewSize
    maxLines: int
    maxWidth: WoxViewSize
    minHeight: WoxViewSize
    minWidth: WoxViewSize
    opacity: float | None
    overflow: Literal["", "visible", "hidden"]
    padding: WoxViewEdges
    right: WoxViewSize | None
    rotate: float | None
    scale: float | None
    scaleX: float | None
    scaleY: float | None
    shadow: Literal["", "sm", "md", "lg"]
    textAlign: Literal["", "start", "center"]
    top: WoxViewSize | None
    transformOriginX: float
    transformOriginY: float
    translateX: WoxViewOffset
    translateXPercent: float
    translateY: WoxViewOffset
    translateYPercent: float
    width: WoxViewSize


class WoxViewTimelineRequired(TypedDict):
    duration: int
    keyframes: list[WoxViewTimelineKeyframesItem]


class WoxViewTimeline(WoxViewTimelineRequired, total=False):
    elapsed: int
    loop: bool
    motionPath: WoxViewMotionPath | None
    paused: bool
    playbackId: str


class WoxViewTransitionRequired(TypedDict):
    properties: list[Literal["opacity", "backgroundColor", "width", "height", "translateX", "translateY", "scale"]]


class WoxViewTransition(WoxViewTransitionRequired, total=False):
    curve: Literal["", "linear", "easeOutBack", "easeInOut"]
    duration: int | None


class WoxViewBadgeProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewBadgePropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewBadgePropsShortcutsItem]
    style: WoxViewStyle
    text: str
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewBarChartPropsRequired(TypedDict):
    values: list[float]


class WoxViewBarChartProps(WoxViewBarChartPropsRequired, total=False):
    animation: WoxViewAnimation | None
    chart: WoxViewBarChartPropsChartVariant1 | None
    contextMenu: list[WoxViewBarChartPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pointLabels: list[str]
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewBarChartPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewButtonProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewButtonPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    icon: str
    iconColorMode: Literal["", "tint", "original"]
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewButtonPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    variant: Literal["", "secondary", "primary", "outline", "text", "surface"]


class WoxViewCheckboxProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewCheckboxPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewCheckboxPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: bool


class WoxViewCodeProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    code: str
    contextMenu: list[WoxViewCodePropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    language: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewCodePropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewColumnProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewColumnPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewColumnPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewConfirmDialogPropsRequired(TypedDict):
    cancelLabel: str
    confirmLabel: str
    onCancel: WoxViewHandler
    onConfirm: WoxViewHandler
    title: str


class WoxViewConfirmDialogProps(WoxViewConfirmDialogPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewConfirmDialogPropsContextMenuItem]
    destructive: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    message: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewConfirmDialogPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewDividerProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewDividerPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewDividerPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    vertical: bool


class WoxViewDrawingPropsRequired(TypedDict):
    height: int
    items: list[WoxViewDrawingItem]
    width: int


class WoxViewDrawingProps(WoxViewDrawingPropsRequired, total=False):
    animation: WoxViewAnimation | None
    clipPath: list[WoxViewDrawingPropsClipPathItem]
    contextMenu: list[WoxViewDrawingPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    repeat: bool
    shortcuts: list[WoxViewDrawingPropsShortcutsItem]
    style: WoxViewStyle
    symbols: list[WoxViewDrawingPropsSymbolsItem]
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewFormProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewFormPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onSubmit: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewFormPropsShortcutsItem]
    style: WoxViewStyle
    submitting: bool
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewGridPropsRequired(TypedDict):
    columns: int


class WoxViewGridProps(WoxViewGridPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewGridPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    gap: WoxViewSize
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewGridPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewHotkeyProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewHotkeyPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    placeholder: str
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewHotkeyPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: str


class WoxViewIconButtonPropsRequired(TypedDict):
    icon: str


class WoxViewIconButtonProps(WoxViewIconButtonPropsRequired, total=False):
    animation: WoxViewAnimation | None
    confirmLabel: str
    contextMenu: list[WoxViewIconButtonPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    iconColorMode: Literal["", "tint", "original"]
    inputRegion: bool
    label: str
    menuOnPress: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewIconButtonPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewImagePropsVariant1Required(TypedDict):
    icon: str


class WoxViewImagePropsVariant1(WoxViewImagePropsVariant1Required, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewImagePropsVariant1ContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    fit: Literal["", "contain", "cover", "fill"]
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    iconColorMode: Literal["", "tint", "original"]
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewImagePropsVariant1ShortcutsItem]
    source: None
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewImagePropsVariant2Required(TypedDict):
    source: WoxViewImagePropsVariant2SourceVariant1 | None


class WoxViewImagePropsVariant2(WoxViewImagePropsVariant2Required, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewImagePropsVariant2ContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    fit: Literal["", "contain", "cover", "fill"]
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    icon: Literal[""]
    iconColorMode: Literal[""]
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewImagePropsVariant2ShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewLazyListPropsRequired(TypedDict):
    itemHeight: WoxViewSize


class WoxViewLazyListProps(WoxViewLazyListPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewLazyListPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onEndReached: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewLazyListPropsShortcutsItem]
    stickToEnd: bool
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewLineChartPropsRequired(TypedDict):
    values: list[float]


class WoxViewLineChartProps(WoxViewLineChartPropsRequired, total=False):
    animation: WoxViewAnimation | None
    chart: WoxViewLineChartPropsChartVariant1 | None
    contextMenu: list[WoxViewLineChartPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pointLabels: list[str]
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewLineChartPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewLinkPropsRequired(TypedDict):
    url: str


class WoxViewLinkProps(WoxViewLinkPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewLinkPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewLinkPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewListProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewListPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    options: list[WoxViewListPropsOptionsItem]
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewListPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: str


class WoxViewLoadingProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewLoadingPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewLoadingPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewMarkdownEditorProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    attachmentDirectory: str
    autofocus: bool
    changeDebounce: int
    completions: list[WoxViewMarkdownEditorPropsCompletionsItem]
    contentPadding: WoxViewEdges | None
    contextMenu: list[WoxViewMarkdownEditorPropsContextMenuItem]
    customLinkSchemes: list[str]
    disabledStyle: WoxViewStateStyle | None
    document: WoxViewMarkdownEditorPropsDocumentVariant1 | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    edgeFade: WoxViewSize
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    linkStyles: list[WoxViewMarkdownLinkStyle]
    onAttachmentAdd: WoxViewHandler | None
    onAttachmentMissing: WoxViewHandler | None
    onAttachmentPress: WoxViewHandler | None
    onChange: WoxViewHandler | None
    onCompletionSelect: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onLinkPress: WoxViewHandler | None
    onTriggerChange: WoxViewHandler | None
    onZoomChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    readOnly: bool
    revision: int
    shortcuts: list[WoxViewMarkdownEditorPropsShortcutsItem]
    showCharacterCount: bool
    showSourceToggle: bool | None
    showToolbar: bool | None
    sourceMode: bool
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    toolbarAlign: Literal["", "start", "center", "end"]
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    triggers: list[WoxViewMarkdownEditorPropsTriggersItem]
    value: str
    zoom: float | None


class WoxViewMarkdownProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    content: str
    contextMenu: list[WoxViewMarkdownPropsContextMenuItem]
    customLinkSchemes: list[str]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    linkStyles: list[WoxViewMarkdownLinkStyle]
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onLinkPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewMarkdownPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewMorphPathPropsRequired(TypedDict):
    keyframes: list[WoxViewMorphPathPropsKeyframesItem]


class WoxViewMorphPathProps(WoxViewMorphPathPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewMorphPathPropsContextMenuItem]
    curve: Literal["", "linear", "easeOutBack", "easeInOut"]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    duration: int | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    progress: float
    shortcuts: list[WoxViewMorphPathPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewMorphTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewMultiSelectProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewMultiSelectPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    options: list[WoxViewMultiSelectPropsOptionsItem]
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewMultiSelectPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: list[str]


class WoxViewBadgeNodeRequired(TypedDict):
    type: Literal["badge"]


class WoxViewBadgeNode(WoxViewBadgeNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewBadgeProps | None


class WoxViewBarChartNodeRequired(TypedDict):
    props: WoxViewBarChartProps
    type: Literal["bar-chart"]


class WoxViewBarChartNode(WoxViewBarChartNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewButtonNodeRequired(TypedDict):
    type: Literal["button"]


class WoxViewButtonNode(WoxViewButtonNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewButtonProps | None


class WoxViewCheckboxNodeRequired(TypedDict):
    type: Literal["checkbox"]


class WoxViewCheckboxNode(WoxViewCheckboxNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewCheckboxProps | None


class WoxViewCodeNodeRequired(TypedDict):
    type: Literal["code"]


class WoxViewCodeNode(WoxViewCodeNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewCodeProps | None


class WoxViewColumnNodeRequired(TypedDict):
    type: Literal["column"]


class WoxViewColumnNode(WoxViewColumnNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewColumnProps | None


class WoxViewConfirmDialogNodeRequired(TypedDict):
    props: WoxViewConfirmDialogProps
    type: Literal["confirm-dialog"]


class WoxViewConfirmDialogNode(WoxViewConfirmDialogNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewDividerNodeRequired(TypedDict):
    type: Literal["divider"]


class WoxViewDividerNode(WoxViewDividerNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewDividerProps | None


class WoxViewDrawingNodeRequired(TypedDict):
    props: WoxViewDrawingProps
    type: Literal["drawing"]


class WoxViewDrawingNode(WoxViewDrawingNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewFormNodeRequired(TypedDict):
    type: Literal["form"]


class WoxViewFormNode(WoxViewFormNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewFormProps | None


class WoxViewGridNodeRequired(TypedDict):
    props: WoxViewGridProps
    type: Literal["grid"]


class WoxViewGridNode(WoxViewGridNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str


class WoxViewHotkeyNodeRequired(TypedDict):
    type: Literal["hotkey"]


class WoxViewHotkeyNode(WoxViewHotkeyNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewHotkeyProps | None


class WoxViewIconButtonNodeRequired(TypedDict):
    props: WoxViewIconButtonProps
    type: Literal["icon-button"]


class WoxViewIconButtonNode(WoxViewIconButtonNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewImageNodeRequired(TypedDict):
    props: WoxViewImageProps
    type: Literal["image"]


class WoxViewImageNode(WoxViewImageNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewLazyListNodeRequired(TypedDict):
    props: WoxViewLazyListProps
    type: Literal["lazy-list"]


class WoxViewLazyListNode(WoxViewLazyListNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str


class WoxViewLineChartNodeRequired(TypedDict):
    props: WoxViewLineChartProps
    type: Literal["line-chart"]


class WoxViewLineChartNode(WoxViewLineChartNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewLinkNodeRequired(TypedDict):
    props: WoxViewLinkProps
    type: Literal["link"]


class WoxViewLinkNode(WoxViewLinkNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewListNodeRequired(TypedDict):
    type: Literal["list"]


class WoxViewListNode(WoxViewListNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewListProps | None


class WoxViewLoadingNodeRequired(TypedDict):
    type: Literal["loading"]


class WoxViewLoadingNode(WoxViewLoadingNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewLoadingProps | None


class WoxViewMarkdownNodeRequired(TypedDict):
    type: Literal["markdown"]


class WoxViewMarkdownNode(WoxViewMarkdownNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewMarkdownProps | None


class WoxViewMarkdownEditorNodeRequired(TypedDict):
    type: Literal["markdown-editor"]


class WoxViewMarkdownEditorNode(WoxViewMarkdownEditorNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewMarkdownEditorProps | None


class WoxViewMorphPathNodeRequired(TypedDict):
    props: WoxViewMorphPathProps
    type: Literal["morph-path"]


class WoxViewMorphPathNode(WoxViewMorphPathNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewMultiSelectNodeRequired(TypedDict):
    type: Literal["multi-select"]


class WoxViewMultiSelectNode(WoxViewMultiSelectNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewMultiSelectProps | None


class WoxViewNumberFieldNodeRequired(TypedDict):
    type: Literal["number-field"]


class WoxViewNumberFieldNode(WoxViewNumberFieldNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewNumberFieldProps | None


class WoxViewParticlesNodeRequired(TypedDict):
    type: Literal["particles"]


class WoxViewParticlesNode(WoxViewParticlesNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewParticlesProps | None


class WoxViewPathNodeRequired(TypedDict):
    props: WoxViewPathProps
    type: Literal["path"]


class WoxViewPathNode(WoxViewPathNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewPathDeformNodeRequired(TypedDict):
    props: WoxViewPathDeformProps
    type: Literal["path-deform"]


class WoxViewPathDeformNode(WoxViewPathDeformNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewPieChartNodeRequired(TypedDict):
    props: WoxViewPieChartProps
    type: Literal["pie-chart"]


class WoxViewPieChartNode(WoxViewPieChartNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewProgressNodeRequired(TypedDict):
    type: Literal["progress"]


class WoxViewProgressNode(WoxViewProgressNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewProgressProps | None


class WoxViewRadioGroupNodeRequired(TypedDict):
    type: Literal["radio-group"]


class WoxViewRadioGroupNode(WoxViewRadioGroupNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewRadioGroupProps | None


class WoxViewRowNodeRequired(TypedDict):
    type: Literal["row"]


class WoxViewRowNode(WoxViewRowNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewRowProps | None


class WoxViewScatterChartNodeRequired(TypedDict):
    props: WoxViewScatterChartProps
    type: Literal["scatter-chart"]


class WoxViewScatterChartNode(WoxViewScatterChartNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewScrollNodeRequired(TypedDict):
    type: Literal["scroll"]


class WoxViewScrollNode(WoxViewScrollNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewScrollProps | None


class WoxViewSelectNodeRequired(TypedDict):
    type: Literal["select"]


class WoxViewSelectNode(WoxViewSelectNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewSelectProps | None


class WoxViewSliderNodeRequired(TypedDict):
    type: Literal["slider"]


class WoxViewSliderNode(WoxViewSliderNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewSliderProps | None


class WoxViewSpacerNodeRequired(TypedDict):
    type: Literal["spacer"]


class WoxViewSpacerNode(WoxViewSpacerNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewSpacerProps | None


class WoxViewSpriteNodeRequired(TypedDict):
    props: WoxViewSpriteProps
    type: Literal["sprite"]


class WoxViewSpriteNode(WoxViewSpriteNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewStackNodeRequired(TypedDict):
    type: Literal["stack"]


class WoxViewStackNode(WoxViewStackNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewStackProps | None


class WoxViewSubmitNodeRequired(TypedDict):
    type: Literal["submit"]


class WoxViewSubmitNode(WoxViewSubmitNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewSubmitProps | None


class WoxViewSwitchNodeRequired(TypedDict):
    type: Literal["switch"]


class WoxViewSwitchNode(WoxViewSwitchNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewSwitchProps | None


class WoxViewTableNodeRequired(TypedDict):
    props: WoxViewTableProps
    type: Literal["table"]


class WoxViewTableNode(WoxViewTableNodeRequired, total=False):
    children: list[NoReturn]
    key: str


class WoxViewTabsNodeRequired(TypedDict):
    type: Literal["tabs"]


class WoxViewTabsNode(WoxViewTabsNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewTabsProps | None


class WoxViewTagNodeRequired(TypedDict):
    type: Literal["tag"]


class WoxViewTagNode(WoxViewTagNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewTagProps | None


class WoxViewTagsNodeRequired(TypedDict):
    type: Literal["tags"]


class WoxViewTagsNode(WoxViewTagsNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewTagsProps | None


class WoxViewTextNodeRequired(TypedDict):
    type: Literal["text"]


class WoxViewTextNode(WoxViewTextNodeRequired, total=False):
    children: list[WoxViewSpanNode]
    key: str
    props: WoxViewTextProps | None


class WoxViewTextFieldNodeRequired(TypedDict):
    type: Literal["text-field"]


class WoxViewTextFieldNode(WoxViewTextFieldNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewTextFieldProps | None


class WoxViewTimerNodeRequired(TypedDict):
    type: Literal["timer"]


class WoxViewTimerNode(WoxViewTimerNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewTimerProps | None


class WoxViewViewNodeRequired(TypedDict):
    type: Literal["view"]


class WoxViewViewNode(WoxViewViewNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewViewProps | None


class WoxViewWindowTitlebarNodeRequired(TypedDict):
    type: Literal["window-titlebar"]


class WoxViewWindowTitlebarNode(WoxViewWindowTitlebarNodeRequired, total=False):
    children: list[WoxViewNode]
    key: str
    props: WoxViewWindowTitlebarProps | None


class WoxViewNumberFieldProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    autofocus: bool
    contextMenu: list[WoxViewNumberFieldPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    max: float | None
    min: float | None
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onSubmit: WoxViewHandler | None
    placeholder: str
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewNumberFieldPropsShortcutsItem]
    step: float
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: float


class WoxViewParticlesProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    color: WoxViewColor
    contextMenu: list[WoxViewParticlesPropsContextMenuItem]
    density: float
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    length: float
    maxCount: int
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    paused: bool
    pressedStyle: WoxViewStateStyle | None
    seed: int
    shape: Literal["point", "line"]
    shortcuts: list[WoxViewParticlesPropsShortcutsItem]
    style: WoxViewStyle
    thickness: float
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    variation: float
    velocity: WoxViewParticlesPropsVelocity


class WoxViewPathDeformPropsRequired(TypedDict):
    keyframes: list[WoxViewPathDeformPropsKeyframesItem]
    layers: list[WoxViewPathDeformPropsLayersItem]


class WoxViewPathDeformProps(WoxViewPathDeformPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewPathDeformPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    progress: float
    shortcuts: list[WoxViewPathDeformPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewMorphTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewPathPropsRequired(TypedDict):
    path: list[WoxViewPathPropsPathItem]


class WoxViewPathProps(WoxViewPathPropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewPathPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewPathPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewPieChartPropsRequired(TypedDict):
    values: list[float]


class WoxViewPieChartProps(WoxViewPieChartPropsRequired, total=False):
    animation: WoxViewAnimation | None
    chart: WoxViewPieChartPropsChartVariant1 | None
    contextMenu: list[WoxViewPieChartPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pointLabels: list[str]
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewPieChartPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewProgressProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewProgressPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    indeterminate: bool
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewProgressPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: float


class WoxViewRadioGroupProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewRadioGroupPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    options: list[WoxViewRadioGroupPropsOptionsItem]
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewRadioGroupPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: str


class WoxViewRowProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewRowPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewRowPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    wrap: bool


class WoxViewScatterChartPropsRequired(TypedDict):
    points: list[WoxViewScatterChartPropsPointsItem]


class WoxViewScatterChartProps(WoxViewScatterChartPropsRequired, total=False):
    animation: WoxViewAnimation | None
    chart: WoxViewScatterChartPropsChartVariant1 | None
    contextMenu: list[WoxViewScatterChartPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pointRadii: list[float]
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewScatterChartPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewScrollProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewScrollPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragAutoScroll: bool
    dragType: str
    dropTarget: WoxViewDropTarget | None
    endThreshold: WoxViewSize
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    horizontal: bool
    hoverStyle: WoxViewStateStyle | None
    initialOffset: float
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onEndReached: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onOffsetChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewScrollPropsShortcutsItem]
    stickToEnd: bool
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewSelectProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewSelectPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    options: list[WoxViewSelectPropsOptionsItem]
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewSelectPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: str


class WoxViewSliderProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewSliderPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    max: float
    min: float
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewSliderPropsShortcutsItem]
    step: float
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: float


class WoxViewSpacerProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewSpacerPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewSpacerPropsShortcutsItem]
    size: WoxViewSize
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewSpanNodeRequired(TypedDict):
    type: Literal["span"]


class WoxViewSpanNode(WoxViewSpanNodeRequired, total=False):
    children: list[NoReturn]
    key: str
    props: WoxViewSpanProps | None


class WoxViewSpanProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewSpanPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewSpanPropsShortcutsItem]
    style: WoxViewSpanPropsStyle
    text: str
    timeline: None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: None | WoxViewTransition


class WoxViewSpritePropsRequired(TypedDict):
    columns: int
    rows: int
    source: WoxViewSpritePropsSource


class WoxViewSpriteProps(WoxViewSpritePropsRequired, total=False):
    animation: WoxViewAnimation | None
    clip: str
    clips: list[WoxViewSpritePropsClipsItem]
    contextMenu: list[WoxViewSpritePropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    elapsed: int
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    flipX: bool
    focusStyle: WoxViewStateStyle | None
    frame: int
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    paused: bool
    playbackId: str
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewSpritePropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewStackProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewStackPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewStackPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewSubmitProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewSubmitPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    icon: str
    iconColorMode: Literal["", "tint", "original"]
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewSubmitPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    variant: Literal["", "secondary", "primary", "outline", "text", "surface"]


class WoxViewSwitchProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewSwitchPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewSwitchPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: bool


class WoxViewTablePropsRequired(TypedDict):
    columns: list[WoxViewTablePropsColumnsItem]


class WoxViewTableProps(WoxViewTablePropsRequired, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewTablePropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    rows: list[WoxViewTablePropsRowsItem]
    shortcuts: list[WoxViewTablePropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewTabsProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewTabsPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    items: list[WoxViewTabsPropsItemsItem]
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewTabsPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: str


class WoxViewTagProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewTagPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewTagPropsShortcutsItem]
    style: WoxViewStyle
    text: str
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewTagsProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewTagsPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    options: list[WoxViewTagsPropsOptionsItem]
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewTagsPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: list[str]


class WoxViewTextFieldProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    autofocus: bool
    changeDebounce: int
    contextMenu: list[WoxViewTextFieldPropsContextMenuItem]
    disabled: bool
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    error: str
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    maxLines: int
    name: str
    onChange: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onSubmit: WoxViewHandler | None
    password: bool
    placeholder: str
    pressedStyle: WoxViewStateStyle | None
    required: bool
    revision: int
    shortcuts: list[WoxViewTextFieldPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None
    value: str


class WoxViewTextProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewTextPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    selectable: bool
    shortcuts: list[WoxViewTextPropsShortcutsItem]
    style: WoxViewStyle
    text: str
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewTimerProps(TypedDict, total=False):
    animate: bool
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewTimerPropsContextMenuItem]
    direction: Literal["", "up", "down"]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    duration: int | None
    elapsed: int
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    format: Literal["", "HH", "MM", "SS", "HH:MM", "MM:SS", "HH:MM:SS", "SS.SSS", "MM:SS.SSS", "HH:MM:SS.SSS"]
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onComplete: WoxViewHandler | None
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    paused: bool
    playbackId: str
    pressedStyle: WoxViewStateStyle | None
    running: bool
    shortcuts: list[WoxViewTimerPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewViewProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewViewPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    label: str
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    onPress: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewViewPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewWindowTitlebarProps(TypedDict, total=False):
    animation: WoxViewAnimation | None
    contextMenu: list[WoxViewWindowTitlebarPropsContextMenuItem]
    disabledStyle: WoxViewStateStyle | None
    dragType: str
    dropTarget: WoxViewDropTarget | None
    enter: WoxViewPresenceAnimation | None
    exit: WoxViewPresenceAnimation | None
    focusStyle: WoxViewStateStyle | None
    hoverStyle: WoxViewStateStyle | None
    inputRegion: bool
    onContextMenu: WoxViewHandler | None
    onDoubleTap: WoxViewHandler | None
    onFocusChange: WoxViewHandler | None
    onHoverChange: WoxViewHandler | None
    pressedStyle: WoxViewStateStyle | None
    shortcuts: list[WoxViewWindowTitlebarPropsShortcutsItem]
    style: WoxViewStyle
    timeline: WoxViewTimeline | None
    title: str
    tooltip: str
    tooltipOnlyWhenTruncated: bool
    transition: WoxViewTransition | None


class WoxViewTree(TypedDict):
    root: WoxViewNode
    version: Literal[1]


class WoxViewDrawingItemVariant1PathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewDrawingItemVariant1PathItem(WoxViewDrawingItemVariant1PathItemRequired, total=False):
    values: list[float]


class WoxViewDrawingItemVariant6GrainRequired(TypedDict):
    count: int
    width: float


class WoxViewDrawingItemVariant6Grain(WoxViewDrawingItemVariant6GrainRequired, total=False):
    angle: float
    length: float
    seed: int
    spread: float


class WoxViewMorphTimelineKeyframesItemRequired(TypedDict):
    at: int


class WoxViewMorphTimelineKeyframesItem(WoxViewMorphTimelineKeyframesItemRequired, total=False):
    curve: Literal["", "linear", "easeIn", "easeOut", "easeInOut", "easeOutBack", "step"]
    flipX: bool | None
    flipY: bool | None
    opacity: float | None
    pathProgress: float
    progress: float
    rotate: float | None
    scale: float | None
    scaleX: float | None
    scaleY: float | None
    translateX: float | None
    translateXPercent: float | None
    translateY: float | None
    translateYPercent: float | None


class WoxViewTimelineKeyframesItemRequired(TypedDict):
    at: int


class WoxViewTimelineKeyframesItem(WoxViewTimelineKeyframesItemRequired, total=False):
    curve: Literal["", "linear", "easeIn", "easeOut", "easeInOut", "easeOutBack", "step"]
    flipX: bool | None
    flipY: bool | None
    opacity: float | None
    pathProgress: float
    rotate: float | None
    scale: float | None
    scaleX: float | None
    scaleY: float | None
    translateX: float | None
    translateXPercent: float | None
    translateY: float | None
    translateYPercent: float | None


class WoxViewBadgePropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewBadgePropsContextMenuItem(WoxViewBadgePropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewBadgePropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewBarChartPropsChartVariant1(TypedDict, total=False):
    barWidth: float | None
    colors: list[WoxViewColor]
    crosshair: bool | None
    gridColor: WoxViewColor
    gridLines: Literal[0] | int
    hover: bool | None
    hoverPoint: bool | None
    plotPadding: float | None
    showGrid: bool
    showXAxis: bool
    tooltip: bool | None
    tooltipPosition: Literal["", "top", "floating"]
    valueDecimals: int | None
    valuePrefix: str
    valueSuffix: str
    xTicks: Literal[0] | int
    yAxis: Literal["", "none", "left", "right"]
    yAxisWidth: float | None


class WoxViewBarChartPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewBarChartPropsContextMenuItem(WoxViewBarChartPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewBarChartPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewButtonPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewButtonPropsContextMenuItem(WoxViewButtonPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewButtonPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewCheckboxPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewCheckboxPropsContextMenuItem(WoxViewCheckboxPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewCheckboxPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewCodePropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewCodePropsContextMenuItem(WoxViewCodePropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewCodePropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewColumnPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewColumnPropsContextMenuItem(WoxViewColumnPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewColumnPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewConfirmDialogPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewConfirmDialogPropsContextMenuItem(WoxViewConfirmDialogPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewConfirmDialogPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewDividerPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewDividerPropsContextMenuItem(WoxViewDividerPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewDividerPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewDrawingPropsClipPathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewDrawingPropsClipPathItem(WoxViewDrawingPropsClipPathItemRequired, total=False):
    values: list[float]


class WoxViewDrawingPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewDrawingPropsContextMenuItem(WoxViewDrawingPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewDrawingPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewDrawingPropsSymbolsItemRequired(TypedDict):
    height: int
    items: list[
        WoxViewDrawingPropsSymbolsItemItemsItemVariant1
        | WoxViewDrawingPropsSymbolsItemItemsItemVariant2
        | WoxViewDrawingPropsSymbolsItemItemsItemVariant3
        | WoxViewDrawingPropsSymbolsItemItemsItemVariant4
        | WoxViewDrawingPropsSymbolsItemItemsItemVariant5
        | WoxViewDrawingPropsSymbolsItemItemsItemVariant6
    ]
    name: str
    width: int


class WoxViewDrawingPropsSymbolsItem(WoxViewDrawingPropsSymbolsItemRequired, total=False):
    clipPath: list[WoxViewDrawingPropsSymbolsItemClipPathItem]


class WoxViewFormPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewFormPropsContextMenuItem(WoxViewFormPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewFormPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewGridPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewGridPropsContextMenuItem(WoxViewGridPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewGridPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewHotkeyPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewHotkeyPropsContextMenuItem(WoxViewHotkeyPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewHotkeyPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewIconButtonPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewIconButtonPropsContextMenuItem(WoxViewIconButtonPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewIconButtonPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewImagePropsVariant1ContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewImagePropsVariant1ContextMenuItem(WoxViewImagePropsVariant1ContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewImagePropsVariant1ShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewImagePropsVariant2ContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewImagePropsVariant2ContextMenuItem(WoxViewImagePropsVariant2ContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewImagePropsVariant2ShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewImagePropsVariant2SourceVariant1(TypedDict):
    imageData: str
    imageType: Literal["base64", "svg", "absolute"]


class WoxViewLazyListPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewLazyListPropsContextMenuItem(WoxViewLazyListPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewLazyListPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewLineChartPropsChartVariant1(TypedDict, total=False):
    crosshair: bool | None
    fill: bool
    fillColor: WoxViewColor
    gridColor: WoxViewColor
    gridLines: Literal[0] | int
    hover: bool | None
    hoverPoint: bool | None
    lineWidth: float | None
    plotPadding: float | None
    showGrid: bool
    showPoints: bool
    showXAxis: bool
    tooltip: bool | None
    tooltipPosition: Literal["", "top", "floating"]
    valueDecimals: int | None
    valuePrefix: str
    valueSuffix: str
    xTicks: Literal[0] | int
    yAxis: Literal["", "none", "left", "right"]
    yAxisWidth: float | None


class WoxViewLineChartPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewLineChartPropsContextMenuItem(WoxViewLineChartPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewLineChartPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewLinkPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewLinkPropsContextMenuItem(WoxViewLinkPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewLinkPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewListPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewListPropsContextMenuItem(WoxViewListPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewListPropsOptionsItemRequired(TypedDict):
    value: str


class WoxViewListPropsOptionsItem(WoxViewListPropsOptionsItemRequired, total=False):
    disabled: bool
    label: str


class WoxViewListPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewLoadingPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewLoadingPropsContextMenuItem(WoxViewLoadingPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewLoadingPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewMarkdownEditorPropsCompletionsItemRequired(TypedDict):
    id: str
    label: str


class WoxViewMarkdownEditorPropsCompletionsItem(WoxViewMarkdownEditorPropsCompletionsItemRequired, total=False):
    insertLink: WoxViewMarkdownEditorPropsCompletionsItemInsertLinkVariant1 | None
    insertText: str
    subtitle: str


class WoxViewMarkdownEditorPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewMarkdownEditorPropsContextMenuItem(WoxViewMarkdownEditorPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewMarkdownEditorPropsDocumentVariant1(TypedDict, total=False):
    blocks: list[WoxViewMarkdownEditorPropsDocumentVariant1BlocksItem]
    version: int


class WoxViewMarkdownEditorPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewMarkdownEditorPropsTriggersItem(TypedDict):
    id: str
    prefix: str


class WoxViewMarkdownPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewMarkdownPropsContextMenuItem(WoxViewMarkdownPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewMarkdownPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewMorphPathPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewMorphPathPropsContextMenuItem(WoxViewMorphPathPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewMorphPathPropsKeyframesItem(TypedDict):
    at: float
    path: list[WoxViewMorphPathPropsKeyframesItemPathItem]


class WoxViewMorphPathPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewMultiSelectPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewMultiSelectPropsContextMenuItem(WoxViewMultiSelectPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewMultiSelectPropsOptionsItemRequired(TypedDict):
    value: str


class WoxViewMultiSelectPropsOptionsItem(WoxViewMultiSelectPropsOptionsItemRequired, total=False):
    disabled: bool
    label: str


class WoxViewMultiSelectPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewNumberFieldPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewNumberFieldPropsContextMenuItem(WoxViewNumberFieldPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewNumberFieldPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewParticlesPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewParticlesPropsContextMenuItem(WoxViewParticlesPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewParticlesPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewParticlesPropsVelocity(TypedDict, total=False):
    x: float
    y: float


class WoxViewPathDeformPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewPathDeformPropsContextMenuItem(WoxViewPathDeformPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewPathDeformPropsKeyframesItem(TypedDict):
    at: float
    points: list[WoxViewPathDeformPropsKeyframesItemPointsItem]


class WoxViewPathDeformPropsLayersItemRequired(TypedDict):
    path: list[WoxViewPathDeformPropsLayersItemPathItem]


class WoxViewPathDeformPropsLayersItem(WoxViewPathDeformPropsLayersItemRequired, total=False):
    color: WoxViewColor


class WoxViewPathDeformPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewPathPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewPathPropsContextMenuItem(WoxViewPathPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewPathPropsPathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewPathPropsPathItem(WoxViewPathPropsPathItemRequired, total=False):
    values: list[float]


class WoxViewPathPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewPieChartPropsChartVariant1(TypedDict, total=False):
    colors: list[WoxViewColor]
    highlight: bool | None
    hover: bool | None
    innerRadius: float | None
    tooltip: bool | None
    tooltipPosition: Literal["", "top", "floating"]
    valueDecimals: int | None
    valuePrefix: str
    valueSuffix: str


class WoxViewPieChartPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewPieChartPropsContextMenuItem(WoxViewPieChartPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewPieChartPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewProgressPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewProgressPropsContextMenuItem(WoxViewProgressPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewProgressPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewRadioGroupPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewRadioGroupPropsContextMenuItem(WoxViewRadioGroupPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewRadioGroupPropsOptionsItemRequired(TypedDict):
    value: str


class WoxViewRadioGroupPropsOptionsItem(WoxViewRadioGroupPropsOptionsItemRequired, total=False):
    disabled: bool
    label: str


class WoxViewRadioGroupPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewRowPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewRowPropsContextMenuItem(WoxViewRowPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewRowPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewScatterChartPropsChartVariant1(TypedDict, total=False):
    colors: list[WoxViewColor]
    crosshair: bool | None
    gridColor: WoxViewColor
    gridLines: Literal[0] | int
    hover: bool | None
    hoverPoint: bool | None
    plotPadding: float | None
    pointRadius: float | None
    showGrid: bool
    showXAxis: bool
    tooltip: bool | None
    tooltipPosition: Literal["", "top", "floating"]
    valueDecimals: int | None
    valuePrefix: str
    valueSuffix: str
    xTicks: Literal[0] | int
    xValueDecimals: int | None
    xValuePrefix: str
    xValueSuffix: str
    yAxis: Literal["", "none", "left", "right"]
    yAxisWidth: float | None


class WoxViewScatterChartPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewScatterChartPropsContextMenuItem(WoxViewScatterChartPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewScatterChartPropsPointsItemRequired(TypedDict):
    x: float
    y: float


class WoxViewScatterChartPropsPointsItem(WoxViewScatterChartPropsPointsItemRequired, total=False):
    label: str


class WoxViewScatterChartPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewScrollPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewScrollPropsContextMenuItem(WoxViewScrollPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewScrollPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSelectPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSelectPropsContextMenuItem(WoxViewSelectPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSelectPropsOptionsItemRequired(TypedDict):
    value: str


class WoxViewSelectPropsOptionsItem(WoxViewSelectPropsOptionsItemRequired, total=False):
    disabled: bool
    label: str


class WoxViewSelectPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSliderPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSliderPropsContextMenuItem(WoxViewSliderPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSliderPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSpacerPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSpacerPropsContextMenuItem(WoxViewSpacerPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSpacerPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSpanPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSpanPropsContextMenuItem(WoxViewSpanPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSpanPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSpanPropsStyle(TypedDict, total=False):
    color: WoxViewColor
    fontFamily: Literal["", "ui", "monospace"]
    fontWeight: Literal["", "regular", "semibold", "bold"]
    italic: bool | None
    underline: bool | None


class WoxViewSpritePropsClipsItemRequired(TypedDict):
    fps: float
    frames: list[int]
    name: str


class WoxViewSpritePropsClipsItem(WoxViewSpritePropsClipsItemRequired, total=False):
    loop: bool


class WoxViewSpritePropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSpritePropsContextMenuItem(WoxViewSpritePropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSpritePropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSpritePropsSource(TypedDict):
    imageData: str
    imageType: Literal["base64", "svg", "absolute"]


class WoxViewStackPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewStackPropsContextMenuItem(WoxViewStackPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewStackPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSubmitPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSubmitPropsContextMenuItem(WoxViewSubmitPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSubmitPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewSwitchPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewSwitchPropsContextMenuItem(WoxViewSwitchPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewSwitchPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTablePropsColumnsItemRequired(TypedDict):
    key: str


class WoxViewTablePropsColumnsItem(WoxViewTablePropsColumnsItemRequired, total=False):
    label: str
    width: WoxViewSize


class WoxViewTablePropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTablePropsContextMenuItem(WoxViewTablePropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTablePropsRowsItemRequired(TypedDict):
    cells: list[str]
    key: str


class WoxViewTablePropsRowsItem(WoxViewTablePropsRowsItemRequired, total=False):
    actions: list[WoxViewTablePropsRowsItemActionsItem]


class WoxViewTablePropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTabsPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTabsPropsContextMenuItem(WoxViewTabsPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTabsPropsItemsItemRequired(TypedDict):
    value: str


class WoxViewTabsPropsItemsItem(WoxViewTabsPropsItemsItemRequired, total=False):
    disabled: bool
    label: str


class WoxViewTabsPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTagPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTagPropsContextMenuItem(WoxViewTagPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTagPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTagsPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTagsPropsContextMenuItem(WoxViewTagsPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTagsPropsOptionsItemRequired(TypedDict):
    value: str


class WoxViewTagsPropsOptionsItem(WoxViewTagsPropsOptionsItemRequired, total=False):
    disabled: bool
    label: str


class WoxViewTagsPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTextFieldPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTextFieldPropsContextMenuItem(WoxViewTextFieldPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTextFieldPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTextPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTextPropsContextMenuItem(WoxViewTextPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTextPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewTimerPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewTimerPropsContextMenuItem(WoxViewTimerPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewTimerPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewViewPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewViewPropsContextMenuItem(WoxViewViewPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewViewPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewWindowTitlebarPropsContextMenuItemRequired(TypedDict):
    label: str
    onPress: WoxViewHandler


class WoxViewWindowTitlebarPropsContextMenuItem(WoxViewWindowTitlebarPropsContextMenuItemRequired, total=False):
    disabled: bool
    icon: str
    iconColor: WoxViewColor | None


class WoxViewWindowTitlebarPropsShortcutsItem(TypedDict):
    key: str
    onPress: WoxViewHandler


class WoxViewDrawingPropsSymbolsItemClipPathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewDrawingPropsSymbolsItemClipPathItem(WoxViewDrawingPropsSymbolsItemClipPathItemRequired, total=False):
    values: list[float]


class WoxViewDrawingPropsSymbolsItemItemsItemVariant1Required(TypedDict):
    kind: Literal["path"]
    path: list[WoxViewDrawingPropsSymbolsItemItemsItemVariant1PathItem]


class WoxViewDrawingPropsSymbolsItemItemsItemVariant1(WoxViewDrawingPropsSymbolsItemItemsItemVariant1Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    radialGradient: WoxViewRadialGradient
    stroke: WoxViewDrawingStroke


class WoxViewDrawingPropsSymbolsItemItemsItemVariant2Required(TypedDict):
    kind: Literal["circle"]
    radius: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant2(WoxViewDrawingPropsSymbolsItemItemsItemVariant2Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    radialGradient: WoxViewRadialGradient
    stroke: WoxViewDrawingStroke
    x: float
    y: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant3Required(TypedDict):
    kind: Literal["ellipse"]
    radiusX: float
    radiusY: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant3(WoxViewDrawingPropsSymbolsItemItemsItemVariant3Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    radialGradient: WoxViewRadialGradient
    stroke: WoxViewDrawingStroke
    x: float
    y: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant4Required(TypedDict):
    kind: Literal["arc"]
    radius: float
    sweep: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant4(WoxViewDrawingPropsSymbolsItemItemsItemVariant4Required, total=False):
    fill: WoxViewColor
    linearGradient: WoxViewLinearGradient
    radialGradient: WoxViewRadialGradient
    start: float
    stroke: WoxViewDrawingStroke
    x: float
    y: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant5Required(TypedDict):
    grain: WoxViewDrawingPropsSymbolsItemItemsItemVariant5Grain
    kind: Literal["grain"]


class WoxViewDrawingPropsSymbolsItemItemsItemVariant5(WoxViewDrawingPropsSymbolsItemItemsItemVariant5Required, total=False):
    fill: WoxViewColor


class WoxViewDrawingPropsSymbolsItemItemsItemVariant6Required(TypedDict):
    kind: Literal["rects"]
    rects: list[float]


class WoxViewDrawingPropsSymbolsItemItemsItemVariant6(WoxViewDrawingPropsSymbolsItemItemsItemVariant6Required, total=False):
    fill: WoxViewColor


class WoxViewMarkdownEditorPropsCompletionsItemInsertLinkVariant1(TypedDict):
    text: str
    url: str


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItem(TypedDict, total=False):
    checked: bool
    custom: WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemCustomVariant1 | None
    file: WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemFileVariant1 | None
    id: str
    image: WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemImageVariant1 | None
    indent: int
    spans: list[WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemSpansItem]
    table: WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemTableVariant1 | None
    text: str
    type: str


class WoxViewMorphPathPropsKeyframesItemPathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewMorphPathPropsKeyframesItemPathItem(WoxViewMorphPathPropsKeyframesItemPathItemRequired, total=False):
    values: list[float]


class WoxViewPathDeformPropsKeyframesItemPointsItem(TypedDict, total=False):
    x: float
    y: float


class WoxViewPathDeformPropsLayersItemPathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewPathDeformPropsLayersItemPathItem(WoxViewPathDeformPropsLayersItemPathItemRequired, total=False):
    values: list[float]


class WoxViewTablePropsRowsItemActionsItemRequired(TypedDict):
    key: str
    label: str
    onPress: WoxViewHandler


class WoxViewTablePropsRowsItemActionsItem(WoxViewTablePropsRowsItemActionsItemRequired, total=False):
    disabled: bool
    icon: str


class WoxViewDrawingPropsSymbolsItemItemsItemVariant1PathItemRequired(TypedDict):
    op: Literal["M", "L", "Q", "C", "Z"]


class WoxViewDrawingPropsSymbolsItemItemsItemVariant1PathItem(WoxViewDrawingPropsSymbolsItemItemsItemVariant1PathItemRequired, total=False):
    values: list[float]


class WoxViewDrawingPropsSymbolsItemItemsItemVariant5GrainRequired(TypedDict):
    count: int
    width: float


class WoxViewDrawingPropsSymbolsItemItemsItemVariant5Grain(WoxViewDrawingPropsSymbolsItemItemsItemVariant5GrainRequired, total=False):
    angle: float
    length: float
    seed: int
    spread: float


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemCustomVariant1(TypedDict, total=False):
    fallbackText: str
    key: str


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemFileVariant1(TypedDict, total=False):
    fileName: str
    id: str
    size: int


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemImageVariant1(TypedDict, total=False):
    fileName: str
    height: int
    id: str
    scale: int
    url: str
    width: int


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemSpansItem(TypedDict, total=False):
    bold: bool
    code: bool
    end: int
    italic: bool
    link: str
    start: int
    strike: bool
    underline: bool


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemTableVariant1(TypedDict, total=False):
    headerRows: int
    rows: list[list[WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemTableVariant1RowsItemItem]]


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemTableVariant1RowsItemItem(TypedDict, total=False):
    spans: list[WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemTableVariant1RowsItemItemSpansItem]
    text: str


class WoxViewMarkdownEditorPropsDocumentVariant1BlocksItemTableVariant1RowsItemItemSpansItem(TypedDict, total=False):
    bold: bool
    code: bool
    end: int
    italic: bool
    link: str
    start: int
    strike: bool
    underline: bool


WoxViewColor: TypeAlias = str | None | WoxViewColorVariant3
WoxViewDrawingItem: TypeAlias = (
    WoxViewDrawingItemVariant1
    | WoxViewDrawingItemVariant2
    | WoxViewDrawingItemVariant3
    | WoxViewDrawingItemVariant4
    | WoxViewDrawingItemVariant5
    | WoxViewDrawingItemVariant6
    | WoxViewDrawingItemVariant7
)
WoxViewOffset: TypeAlias = (
    float
    | Literal["$radiusSm", "$radiusMd", "$space1", "$space2", "$space3", "$space4", "$fontSm", "$fontMd", "$fontLg", "$fontTitle"]
    | None
)
WoxViewPresenceAnimation: TypeAlias = Literal["fade", "slideUp", "scale"] | WoxViewPresenceAnimationVariant2
WoxViewSize: TypeAlias = (
    float
    | Literal["$radiusSm", "$radiusMd", "$space1", "$space2", "$space3", "$space4", "$fontSm", "$fontMd", "$fontLg", "$fontTitle"]
    | None
)
WoxViewImageProps: TypeAlias = WoxViewImagePropsVariant1 | WoxViewImagePropsVariant2
WoxViewNode: TypeAlias = (
    WoxViewBadgeNode
    | WoxViewBarChartNode
    | WoxViewButtonNode
    | WoxViewCheckboxNode
    | WoxViewCodeNode
    | WoxViewColumnNode
    | WoxViewConfirmDialogNode
    | WoxViewDividerNode
    | WoxViewDrawingNode
    | WoxViewFormNode
    | WoxViewGridNode
    | WoxViewHotkeyNode
    | WoxViewIconButtonNode
    | WoxViewImageNode
    | WoxViewLazyListNode
    | WoxViewLineChartNode
    | WoxViewLinkNode
    | WoxViewListNode
    | WoxViewLoadingNode
    | WoxViewMarkdownNode
    | WoxViewMarkdownEditorNode
    | WoxViewMorphPathNode
    | WoxViewMultiSelectNode
    | WoxViewNumberFieldNode
    | WoxViewParticlesNode
    | WoxViewPathNode
    | WoxViewPathDeformNode
    | WoxViewPieChartNode
    | WoxViewProgressNode
    | WoxViewRadioGroupNode
    | WoxViewRowNode
    | WoxViewScatterChartNode
    | WoxViewScrollNode
    | WoxViewSelectNode
    | WoxViewSliderNode
    | WoxViewSpacerNode
    | WoxViewSpriteNode
    | WoxViewStackNode
    | WoxViewSubmitNode
    | WoxViewSwitchNode
    | WoxViewTableNode
    | WoxViewTabsNode
    | WoxViewTagNode
    | WoxViewTagsNode
    | WoxViewTextNode
    | WoxViewTextFieldNode
    | WoxViewTimerNode
    | WoxViewViewNode
    | WoxViewWindowTitlebarNode
)
WoxViewEdges: TypeAlias = WoxViewSize | WoxViewEdgesVariant2
