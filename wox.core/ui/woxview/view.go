package woxview

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	component "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	widget "wox/ui/widget"
	"wox/util"
)

// BuildProps carries everything a View needs from the embedding feature. woxview never reads
// global theme or window state, so the same tree can render in windows, settings, or previews.
type BuildProps struct {
	ChartAppearance func(string) ChartAppearance
	// DisplayScale is the active display's physical pixels per logical unit. Zero defaults to 1.
	DisplayScale float32
	Caption      *WindowCaption
	// DataFolder is supplied by plugin windows for explicitly enabled editor attachments.
	DataFolder string
	// EnsureAttachment allows plugin windows to lazily materialize cloud-synced attachments
	// before the markdown editor falls back to onAttachmentMissing.
	EnsureAttachment func(ctx context.Context, path string) (string, bool, error)
	Width            float32
	// Height <= 0 lets the content choose its natural height (for example inside an outer scroll).
	Height float32
	Theme  component.ControlTheme
	// Window enables text measurement, selection, and IME for text fields and Markdown. It may be nil in tests.
	Window *woxui.Window
	// IDPrefix namespaces retained widget state when several views share one Host.
	IDPrefix string
	// OnEvent receives producer callbacks; args is always a JSON array.
	OnEvent func(handler HandlerID, args json.RawMessage)
	// OnNodeEvent includes node identity. When set it takes precedence over OnEvent.
	OnNodeEvent func(Event)
	OnOpenLink  func(url string)
	// Translate resolves i18n: display strings in the embedding feature's locale.
	Translate func(string) string
	// OnChartHover reports local pointer hover changes on chart nodes without emitting plugin events.
	// Compact surfaces such as widget cards use it to render point readouts in their header.
	OnChartHover func(*ChartHover)
	// SuppressChartTooltip hides the in-plot tooltip box while keeping crosshair/hoverPoint and OnChartHover active.
	SuppressChartTooltip bool
}

// ChartHover describes the currently hovered data point on a chart node.
type ChartHover struct {
	Index      int
	Value      float64
	PointLabel string
	Label      string
}

// Event identifies the keyed node which triggered a producer callback.
type Event struct {
	Handler      HandlerID
	Args         json.RawMessage
	Key          string
	Coalescible  bool `json:"-"`
	nodeIdentity string
}

// CoalescingKey isolates nodes even when keys are only sibling-unique or handlers are shared.
// Embedders treat this key as opaque; the public event still exposes only the authored key.
func (e Event) CoalescingKey() string {
	if !e.Coalescible {
		return ""
	}
	identity := e.nodeIdentity
	if identity == "" {
		identity = e.Key
	}
	return fmt.Sprintf("%d:%s%s", len(e.Handler), e.Handler, identity)
}

// View retains one woxview surface: the current tree and decoded images. Widget-local state such
// as text-field editing survives tree updates through node keys. It is confined to the UI thread.
type View struct {
	dragScope      widget.DragScope
	editors        map[string]*markdownEditorState
	tree           *Tree
	theme          component.ControlTheme
	images         imageCache
	fieldValues    map[string]any
	fieldStates    map[string]retainedField
	scrolls        map[string]*widget.ScrollController
	commands       []*pendingCommand
	changes        map[string]*pendingTextChange
	scheduleChange func(time.Duration, func()) func()
	postUI         func(func())
	frameContext   widget.StateContext
	prefix         string
	nodes          map[string]*nodeLifetime
	captures       map[string]*exitCapture
	exits          map[string]*exitingNode
	hasExit        bool
	captureOrder   int
	exitBatch      uint64
	eventEpoch     uint64
	nodeSerial     uint64
}

// NewView creates an empty view; Build returns an empty widget until SetTree is called.
func NewView() *View {
	return &View{
		images:      imageCache{entries: map[imageCacheKey]*imageCacheEntry{}},
		fieldValues: map[string]any{}, fieldStates: map[string]retainedField{},
		scrolls: map[string]*widget.ScrollController{}, changes: map[string]*pendingTextChange{},
		scheduleChange: scheduleTextChange,
		postUI:         func(fn func()) { _ = woxui.Post(fn) },
		prefix:         "woxview",
		nodes:          map[string]*nodeLifetime{}, captures: map[string]*exitCapture{}, exits: map[string]*exitingNode{},
	}
}

// SetTree replaces the rendered tree. Retained state is matched by node identity (key or position).
func (v *View) SetTree(tree *Tree) {
	v.reconcilePresence(tree)
	v.tree = tree
	live := map[string]bool{}
	var walk func(*Node, string)
	walk = func(n *Node, id string) {
		if field, ok := n.Props.(fieldOwner); ok {
			live[id] = true
			if state := v.fieldStates[id]; state != nil {
				v.fieldValues[id] = state.receiveField(field)
			}
		}
		for i, child := range n.Children {
			walk(child, nodeID(id, child, i))
		}
	}
	if tree != nil && tree.Root != nil {
		walk(tree.Root, nodeID(v.prefix, tree.Root, 0))
	}
	for id := range v.fieldValues {
		if !live[id] {
			delete(v.fieldValues, id)
			delete(v.fieldStates, id)
		}
	}
	v.reconcileChanges()
}

// Tree returns the current tree, which callers must treat as immutable.
func (v *View) Tree() *Tree { return v.tree }

// HasHandler reports whether the current tree still owns a queued callback.
func (v *View) HasHandler(id HandlerID) bool {
	if v.tree == nil || id == "" {
		return false
	}
	_, ok := v.tree.handlerSet[id]
	return ok
}

// Build compiles the current tree into widgets sized to props.Width and props.Height.
func (v *View) Build(props BuildProps) widget.Widget {
	if props.DisplayScale <= 0 {
		props.DisplayScale = 1
	}
	v.images.displayScale = props.DisplayScale
	v.theme = props.Theme
	prefix := props.IDPrefix
	if prefix == "" {
		prefix = "woxview"
	}
	if prefix != v.prefix {
		// A different namespace also creates fresh retained widgets in the Host.
		v.cancelChanges()
		clear(v.fieldValues)
		clear(v.fieldStates)
		clear(v.scrolls)
		oldPrefix := v.prefix
		// Commands accepted before the first frame use the default namespace.
		for i := range v.commands {
			v.commands[i].id = prefix + strings.TrimPrefix(v.commands[i].id, v.prefix)
		}
		v.prefix = prefix
		v.clearPresence()
		// Changing the host namespace remounts widgets, but does not replace the
		// document nodes targeted by commands accepted before the first frame.
		nodes := make(map[string]*nodeLifetime, len(v.nodes))
		for id, owner := range v.nodes {
			id = prefix + strings.TrimPrefix(id, oldPrefix)
			owner.stateKey = widget.Key(fmt.Sprintf("%s/visual-state/%d", id, owner.serial))
			nodes[id] = owner
		}
		v.nodes = nodes
		v.reconcilePresence(v.tree)
	}
	b := &builder{view: v, props: props}
	v.images.beginBuild()
	var root widget.Widget = widget.Container{}
	if v.tree != nil && v.tree.Root != nil {
		root = b.node(v.tree.Root, nodeID(prefix, v.tree.Root, 0))
	}
	root = widget.Stateful{Key: widget.Key(prefix + "/frame"), Type: (*viewFrameState)(nil),
		Widget: viewFrameConfig{view: v, tree: v.tree, child: root, theme: props.Theme}, CreateState: func() widget.State { return &viewFrameState{} }}
	// The root fills the surface like a React Native root view; unbounded heights stay natural.
	return widget.Container{Width: props.Width, Height: props.Height, Child: widget.Constrained{FillWidth: true, FillHeight: props.Height > 0, Child: root}}
}

type viewFrameConfig struct {
	view  *View
	tree  *Tree
	child widget.Widget
	theme component.ControlTheme
}

// viewFrameState completes image accounting after lazy builders have run during layout.
type viewFrameState struct {
	view    *View
	context widget.StateContext
}

func (s *viewFrameState) InitState(ctx widget.StateContext, config any) {
	s.view = config.(viewFrameConfig).view
	s.context = ctx
	s.view.frameContext = ctx
}
func (s *viewFrameState) DidUpdateWidget(ctx widget.StateContext, _, next any) {
	view := next.(viewFrameConfig).view
	if s.view != view {
		s.view.CancelPending()
		s.view = view
	}
	view.frameContext = ctx
	s.context = ctx
}

// Dispose must not revoke a replacement frame owner when IDPrefix changes in
// the same Host frame: the new owner is mounted before the old one is disposed.
func (s *viewFrameState) Dispose() {
	if s.view.frameContext == s.context {
		s.view.CancelPending()
	}
}
func (*viewFrameState) Build(ctx widget.StateContext, value any) widget.Widget {
	c := value.(viewFrameConfig)
	ctx.PostFrame(c.view.images.endBuild)
	ctx.PostFrame(func() {
		if c.view.tree == c.tree {
			c.view.flushCommands(ctx)
		}
	})
	return c.view.exitSurface(ctx, c.theme, c.child)
}

// builder holds per-Build context. Callbacks capture only immutable props and the stable emit path.
type builder struct {
	sampling   *frameSample
	view       *View
	props      BuildProps
	form       *formContext
	inScroll   bool
	nodeKey    string
	isRoot     bool
	nodeOwner  *nodeLifetime
	eventOwner *nodeLifetime
}

// translate leaves literal text and protocol data unchanged; hosts own lookup and fallback.
func (b *builder) translate(text string) string {
	if b.props.Translate != nil && strings.HasPrefix(text, "i18n:") {
		return b.props.Translate(text)
	}
	return text
}

func (b *builder) theme() component.ControlTheme { return b.props.Theme }

func (b *builder) node(node *Node, id string) widget.Widget {
	spec, ok := catalog[node.Type]
	if !ok || spec.build == nil {
		return widget.Container{}
	}
	local := *b
	local.nodeKey = node.Key
	if b.sampling != nil {
		// A subtree can use a routed clock while its siblings keep real time.
		// Poses disable retained layout, so the whole subtree samples synchronously.
		if clock := b.sampling.animations[node.Key].Clock; clock != nil {
			sample := *b.sampling
			sample.elapsed, sample.next = clock.Elapsed, 0
			local.sampling = &sample
			b = &local
			defer func() { clock.Next = sample.next }()
		}
		local.isRoot = node == b.view.tree.Root
		common := node.Props.(interface{ commonProps() CommonProps }).commonProps()
		if recorder := b.sampling.layers; recorder != nil {
			return local.recordLayer(node, common.Timeline, spec.build(&local, node, id), recorder)
		}
		if t := common.Timeline; t != nil {
			style := styleOf(node)
			style.TranslateX = Offset{Value: style.TranslateX.resolve(b.theme())}
			style.TranslateY = Offset{Value: style.TranslateY.resolve(b.theme())}
			sample := b.sampling
			at := func() int {
				value := sample.timeline(t)
				return int(value / time.Millisecond)
			}
			if sample.scene != nil {
				theme := b.theme()
				return sample.scene.Animate(spec.build(&local, node, id), style.origin(), func() (woxui.AffineTransform, float32) {
					current, _ := t.interpolate(style, 0, at())
					alpha := float32(1)
					if current.Opacity != nil {
						alpha = *current.Opacity
					}
					return current.inCanvas(b.props).boxTransform(theme), alpha
				})
			}
			node = t.sample(node, style, at())
		}
		if a := b.sampling.animations[node.Key]; a.Timeline != nil {
			node = nodeWithStyle(node, a.apply(styleOf(node), b.theme()))
		}
		// A passive host never installs interaction regions or keyed targets.
		content := spec.build(&local, node, id)
		return local.decoratePaint(node, content)
	}
	local.nodeOwner = b.view.nodes[id]
	local.eventOwner = local.nodeOwner
	local.isRoot = node == b.view.tree.Root
	// Keep the state boundary stable when producers add or remove state-style props.
	return b.captureNode(id, widget.Stateful{Key: local.nodeOwner.stateKey, Type: (*nodeVisualState)(nil),
		Widget: nodeVisualConfig{builder: local, node: node, id: id}, CreateState: func() widget.State { return &nodeVisualState{} }})
}

// decorateNode gives block and inline nodes the same interaction and identity contract.
func (b *builder) decorateNode(node *Node, id string, content widget.Widget) widget.Widget {
	if p, ok := node.Props.(interface{ commonProps() CommonProps }); ok {
		common := p.commonProps()
		if common.DragType != "" || common.DropTarget != nil {
			content = b.dragRegion(node, common, content)
		}
		if common.InputRegion {
			content = widget.PaintOverlay{Child: content, Paint: func(list *woxui.DisplayList, bounds woxui.Rect) { list.AddInputRegion(bounds) }}
		}
		if len(common.Shortcuts) > 0 {
			content = b.shortcuts(id, common.Shortcuts, b.isRoot, content)
		}
		content = b.interactions(id, common, content)
		button, _ := node.Props.(*IconButtonProps)
		if len(common.ContextMenu) > 0 && (button == nil || !button.MenuOnPress) {
			content = b.contextMenu(id, common.ContextMenu, content)
		}
		if common.Tooltip != "" {
			content = component.WoxTooltip(component.TooltipProps{Key: widget.Key(id + "/tooltip"), Message: b.translate(common.Tooltip), OnlyWhenTruncated: common.TooltipOnlyWhenTruncated, Theme: b.theme(), Child: content})
		}
	}
	if node.Key != "" {
		content = widget.Target{Key: widget.Key(id + "/target"), Child: content}
	}
	return b.decoratePaint(node, content)
}

func (b *builder) decoratePaint(node *Node, content widget.Widget) widget.Widget {
	if opacity := styleOf(node).Opacity; opacity != nil {
		content = widget.Opacity{Value: *opacity, Child: content}
	}
	return styleOf(node).inCanvas(b.props).transform(b.theme(), content)
}

// nodeID derives a stable retained-state identity from the parent path and the node key,
// falling back to type and position so unkeyed siblings keep state while the list is stable.
func nodeID(parent string, node *Node, index int) string {
	if node.Key != "" {
		return parent + "/k:" + url.PathEscape(node.Key) + "/" + string(node.Type)
	}
	return fmt.Sprintf("%s/%s%d", parent, node.Type, index)
}

// emit returns a callback for handler, or nil when the producer did not register one.
func (b *builder) emit(handler *Handler) func(args ...any) {
	return b.eventEmitter(handler, false, false)
}

// emitChange marks value changes as replaceable while preserving discrete event ordering.
func (b *builder) emitChange(handler *Handler) func(args ...any) {
	return b.eventEmitter(handler, true, false)
}

// emitAction flushes pending debounced editor edits before dispatching a discrete user action.
func (b *builder) emitAction(handler *Handler) func(args ...any) {
	return b.eventEmitter(handler, false, true)
}

// eventEmitter binds the immutable handler and node metadata for one tree build.
func (b *builder) eventEmitter(handler *Handler, coalescible, flushEditors bool) func(args ...any) {
	if handler == nil || (b.props.OnEvent == nil && b.props.OnNodeEvent == nil) {
		return nil
	}
	onEvent, id := b.props.OnEvent, handler.ID
	onNodeEvent, key := b.props.OnNodeEvent, b.nodeKey
	view, epoch, source, owner := b.view, b.view.eventEpoch, b.nodeOwner, b.eventOwner
	return func(args ...any) {
		// Handler IDs may be shared by several nodes. Revoking this node must
		// reject its old callbacks even when another node still owns that ID.
		if source == nil || owner == nil || !source.live || !owner.live || epoch != view.eventEpoch || !owner.handlers[id] {
			return
		}
		if flushEditors {
			view.FlushPendingEditorChanges()
		}
		if args == nil {
			args = []any{}
		}
		data, err := json.Marshal(args)
		if err != nil {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("woxview: failed to encode event args: %v", err))
			return
		}
		if onNodeEvent != nil {
			onNodeEvent(Event{Handler: id, Args: data, Key: key, Coalescible: coalescible, nodeIdentity: string(source.stateKey)})
		} else {
			onEvent(id, data)
		}
	}
}

// tap adapts emitAction to a no-argument discrete user action callback.
func (b *builder) tap(handler *Handler) func() {
	emit := b.emitAction(handler)
	if emit == nil {
		return nil
	}
	return func() { emit() }
}

// notify adapts emit to a no-argument passive callback without flushing editors.
func (b *builder) notify(handler *Handler) func() {
	emit := b.emit(handler)
	if emit == nil {
		return nil
	}
	return func() { emit() }
}

// children builds natural-size items for non-flex layouts such as Wrap and Grid.
func (b *builder) children(node *Node, id string) []widget.Widget {
	children := make([]widget.Widget, 0, len(node.Children))
	for index, child := range node.Children {
		children = append(children, b.node(child, nodeID(id, child, index)))
	}
	return children
}

// flexChildren builds children for a Flex, wrapping flex-weighted children in Expanded.
// A spacer without a fixed size behaves like flex: 1, matching SwiftUI's Spacer.
func (b *builder) flexChildren(node *Node, id string) []widget.Widget {
	children := make([]widget.Widget, 0, len(node.Children))
	for index, child := range node.Children {
		built := b.node(child, nodeID(id, child, index))
		style := styleOf(child)
		flex := style.Flex
		if spacer, ok := child.Props.(*SpacerProps); ok && flex == 0 && spacer.Size == (Size{}) {
			flex = 1
		}
		if flex > 0 {
			built = widget.Expanded{Flex: flex, Child: built}
		}
		if style.AlignSelf != "" {
			built = widget.AlignSelf{Alignment: (Style{AlignItems: style.AlignSelf}).crossAxis(), Child: built}
		}
		children = append(children, built)
	}
	return children
}

// widthOr returns the explicit style width, otherwise the available width from the layout pass.
func widthOr(style resolvedStyle, available woxui.Size) float32 {
	if style.Width > 0 {
		return style.Width
	}
	if available.Width >= math.MaxFloat32 {
		return 0
	}
	return available.Width
}
