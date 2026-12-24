package widget

import (
	"fmt"
	"reflect"
	"sync/atomic"

	woxui "wox/ui/runtime"
)

// State owns mutable data and lifecycle hooks for one retained Stateful widget.
type State interface {
	InitState(context StateContext, widget any)
	DidUpdateWidget(context StateContext, oldWidget, newWidget any)
	Build(context StateContext, widget any) Widget
	Dispose()
}

// StateContext connects retained state to its owning Host without exposing element internals.
type StateContext struct {
	element *stateElement
	dirty   bool
}

// Mounted reports whether the state still belongs to a live element tree.
func (c StateContext) Mounted() bool {
	return c.element != nil && c.element.mounted.Load()
}

// Invalidate schedules a new frame for the stateful widget's owning Host.
func (c StateContext) Invalidate() {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return
	}
	// Every cached ancestor must let layout reach the changed child. Only the
	// nearest boundary supplies the initial repaint bounds.
	var nearest *boundaryCache
	for element := c.element; element != nil; element = element.parent {
		element.dirty.Store(true)
		if nearest == nil && element.boundary != nil && element.boundary.node != nil {
			nearest = element.boundary
		}
	}
	if incrementalDisabled() {
		c.element.tree.host.invalidate()
		return
	}
	if damage := boundaryWindowBounds(nearest); damage.Width > 0 && damage.Height > 0 {
		c.element.tree.host.invalidateRect(damage)
		return
	}
	// Stateful controls such as scroll chrome can have a keyed paint owner without
	// a cached Boundary. Track both its old and next bounds instead of the window.
	paintKey := c.element.key
	if c.element.paintNode != nil {
		paintKey = c.element.paintNode.key
	}
	if paintKey != "" && c.element.tree.host.InvalidateKey(paintKey) {
		return
	}
	c.element.tree.host.invalidate()
}

// SetState applies a local mutation and schedules a new frame while the element remains mounted.
func (c StateContext) SetState(update func()) {
	if !c.Mounted() {
		return
	}
	if update != nil {
		update()
	}
	c.Invalidate()
}

// BindFocusNode attaches a stable focus handle to this element's window-specific Host.
func (c StateContext) BindFocusNode(node *FocusNode, key Key) *FocusAttachment {
	if node == nil || !c.Mounted() || c.element.tree == nil {
		return nil
	}
	return node.attach(c.element.tree.host, key)
}

// SetHostOverlay places a window-level overlay above the current Host build tree.
// ownerKey must remain mounted or the overlay is cleared on the next frame.
func (c StateContext) SetHostOverlay(ownerKey Key, widget Widget) uint64 {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return 0
	}
	return c.element.tree.host.SetOverlay(ownerKey, widget)
}

// SetPassiveHostOverlay places a non-interactive overlay (such as a hover tooltip)
// above the current Host build tree without blocking keyboard shortcuts.
func (c StateContext) SetPassiveHostOverlay(ownerKey Key, widget Widget) uint64 {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return 0
	}
	return c.element.tree.host.SetPassiveOverlay(ownerKey, widget)
}

// ClearHostOverlay removes the Host overlay when it is still owned by ownerKey.
// Pass token 0 to ignore token matching.
func (c StateContext) ClearHostOverlay(ownerKey Key, token uint64) {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return
	}
	c.element.tree.host.ClearOverlay(ownerKey, token)
}

// HasHostOverlay reports whether the Host currently has a window-level overlay.
func (c StateContext) HasHostOverlay() bool {
	return c.Mounted() && c.element.tree != nil && c.element.tree.host != nil && c.element.tree.host.HasOverlay()
}

// HostOverlayOwner returns the stable key that owns the current Host overlay, if any.
func (c StateContext) HostOverlayOwner() Key {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return ""
	}
	return c.element.tree.host.OverlayOwner()
}

// HostFrameSize returns the Host's most recent frame size.
func (c StateContext) HostFrameSize() woxui.Size {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return woxui.Size{}
	}
	return c.element.tree.host.FrameSize()
}

// HostBoundsForKey returns current window-local logical bounds after layout.
func (c StateContext) HostBoundsForKey(key Key) (woxui.Rect, bool) {
	if !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return woxui.Rect{}, false
	}
	return c.element.tree.host.BoundsForKey(key)
}

// RequestFocus asks the owning Host to focus a laid-out descendant by stable key.
func (c StateContext) RequestFocus(key Key) bool {
	return c.Mounted() && c.element.tree != nil && c.element.tree.host != nil && c.element.tree.host.RequestFocus(key)
}

// PostFrame schedules retained work after the current layout, focus reconciliation, and paint pass.
func (c StateContext) PostFrame(callback func()) {
	if callback == nil || !c.Mounted() || c.element.tree == nil || c.element.tree.host == nil {
		return
	}
	c.element.tree.host.postFrame = append(c.element.tree.host.postFrame, callback)
}

// Stateful retains State by widget type and Key while its immutable configuration is rebuilt.
type Stateful struct {
	Key Key
	// Type supplies stable element identity when multiple widgets share one config type.
	Type        any
	Widget      any
	CreateState func() State
}

func (w Stateful) layout(ctx context, available constraints) *node {
	if ctx.elements == nil {
		return w.layoutEphemeral(ctx, available)
	}
	if w.Key == "" || w.CreateState == nil {
		ctx.elements.diagnostics = append(ctx.elements.diagnostics, "stateful widgets require a key and state factory")
		return &node{key: w.Key, kind: "stateful"}
	}
	element := ctx.elements.reconcile(ctx.element, w)
	if element == nil || element.state == nil {
		return &node{key: w.Key, kind: "stateful"}
	}
	dirty := element.dirty.Swap(false)
	child := element.state.Build(StateContext{element: element, dirty: dirty}, w.Widget)
	if child == nil {
		return &node{key: w.Key, kind: "stateful"}
	}
	childNode := child.layout(ctx.withElement(element), available)
	if childNode.key == "" {
		childNode.key = w.Key
	}
	// Outer Gesture/Semantics wrappers can still replace this node's key after
	// state layout returns. Read the final rendered identity when invalidating.
	element.paintNode = childNode
	if childNode.kind == "" {
		childNode.kind = "stateful"
	}
	return childNode
}

func (w Stateful) layoutEphemeral(ctx context, available constraints) *node {
	if w.CreateState == nil {
		return &node{key: w.Key, kind: "stateful"}
	}
	state := w.CreateState()
	if state == nil {
		return &node{key: w.Key, kind: "stateful"}
	}
	temporary := &stateElement{tree: ctx.elements, key: w.Key, widget: w.Widget, state: state}
	temporary.mounted.Store(true)
	stateContext := StateContext{element: temporary}
	state.InitState(stateContext, w.Widget)
	child := state.Build(stateContext, w.Widget)
	if child == nil {
		state.Dispose()
		temporary.mounted.Store(false)
		return &node{key: w.Key, kind: "stateful"}
	}
	childNode := child.layout(ctx, available)
	// Verification uses ephemeral state; its identity must match retained layout.
	if childNode.key == "" {
		childNode.key = w.Key
	}
	if childNode.kind == "" {
		childNode.kind = "stateful"
	}
	state.Dispose()
	temporary.mounted.Store(false)
	return childNode
}

type elementIdentity struct {
	key        Key
	occurrence int
}

type stateElement struct {
	tree       *elementTree
	parent     *stateElement
	key        Key
	paintNode  *node
	widgetType reflect.Type
	widget     any
	state      State
	children   map[elementIdentity]*stateElement
	seenKeys   map[Key]int
	seenAt     uint64
	preparedAt uint64
	mounted    atomic.Bool
	dirty      atomic.Bool
	boundary   *boundaryCache
}

type elementTree struct {
	host          *Host
	root          *stateElement
	generation    uint64
	diagnostics   []string
	removedDamage woxui.Rect
}

// newElementTree creates the retained state root owned by one Host window.
func newElementTree(host *Host) *elementTree {
	tree := &elementTree{host: host}
	tree.root = &stateElement{tree: tree, children: map[elementIdentity]*stateElement{}, seenKeys: map[Key]int{}}
	tree.root.mounted.Store(true)
	return tree
}

func (t *elementTree) beginFrame() {
	t.generation++
	t.diagnostics = nil
	t.removedDamage = woxui.Rect{}
	t.root.seenAt = t.generation
}

// reconcile reuses state for the same keyed widget type and replaces incompatible state.
func (t *elementTree) reconcile(parent *stateElement, widget Stateful) *stateElement {
	if parent == nil {
		parent = t.root
	}
	if parent.preparedAt != t.generation {
		parent.preparedAt = t.generation
		clear(parent.seenKeys)
	}
	occurrence := parent.seenKeys[widget.Key]
	parent.seenKeys[widget.Key] = occurrence + 1
	if occurrence > 0 {
		t.diagnostics = append(t.diagnostics, fmt.Sprintf("duplicate stateful widget key %q under %q", widget.Key, parent.key))
	}
	identity := elementIdentity{key: widget.Key, occurrence: occurrence}
	widgetType := reflect.TypeOf(widget.Type)
	if widgetType == nil {
		widgetType = reflect.TypeOf(widget.Widget)
	}
	element := parent.children[identity]
	if element != nil && element.widgetType != widgetType {
		t.disposeElement(element)
		delete(parent.children, identity)
		element = nil
	}
	if element == nil {
		state := widget.CreateState()
		if state == nil {
			t.diagnostics = append(t.diagnostics, fmt.Sprintf("stateful widget %q returned nil state", widget.Key))
			return nil
		}
		element = &stateElement{
			tree: t, parent: parent, key: widget.Key, widgetType: widgetType, widget: widget.Widget, state: state,
			children: map[elementIdentity]*stateElement{}, seenKeys: map[Key]int{}, seenAt: t.generation,
		}
		element.mounted.Store(true)
		parent.children[identity] = element
		state.InitState(StateContext{element: element}, widget.Widget)
		return element
	}
	oldWidget := element.widget
	element.widget = widget.Widget
	element.seenAt = t.generation
	element.state.DidUpdateWidget(StateContext{element: element}, oldWidget, widget.Widget)
	return element
}

func (t *elementTree) endFrame() ([]string, woxui.Rect) {
	t.sweep(t.root)
	return append([]string(nil), t.diagnostics...), t.removedDamage
}

// sweep disposes retained subtrees that were not rebuilt in the current frame.
func (t *elementTree) sweep(parent *stateElement) {
	for identity, child := range parent.children {
		if child.seenAt != t.generation {
			t.disposeElement(child)
			delete(parent.children, identity)
			continue
		}
		t.sweep(child)
	}
}

// markSubtreeSeen preserves retained descendants when a cached Boundary skips their layout.
func (t *elementTree) markSubtreeSeen(parent *stateElement) {
	if parent == nil {
		return
	}
	parent.seenAt = t.generation
	for _, child := range parent.children {
		t.markSubtreeSeen(child)
	}
}

// boundaryBounds finds the last retained geometry used to invalidate one external props update.
func (t *elementTree) boundaryBounds(key Key) (woxui.Rect, bool) {
	var find func(*stateElement) (woxui.Rect, bool)
	find = func(parent *stateElement) (woxui.Rect, bool) {
		if parent == nil {
			return woxui.Rect{}, false
		}
		if parent.key == key && parent.boundary != nil && parent.boundary.node != nil {
			return boundaryWindowBounds(parent.boundary), true
		}
		for _, child := range parent.children {
			if bounds, found := find(child); found {
				return bounds, true
			}
		}
		return woxui.Rect{}, false
	}
	return find(t.root)
}

// dispose releases every retained state when its Host window is destroyed.
func (t *elementTree) dispose() {
	for identity, child := range t.root.children {
		t.disposeElement(child)
		delete(t.root.children, identity)
	}
	t.root.mounted.Store(false)
}

func (t *elementTree) disposeElement(element *stateElement) {
	if element == nil || !element.mounted.Load() {
		return
	}
	// A removed Boundary must clear its last pixels even though it no longer participates in layout.
	if element.boundary != nil && element.boundary.node != nil {
		t.removedDamage = unionDamageRects(t.removedDamage, boundaryWindowBounds(element.boundary))
	}
	for identity, child := range element.children {
		t.disposeElement(child)
		delete(element.children, identity)
	}
	element.state.Dispose()
	element.paintNode = nil
	element.mounted.Store(false)
}
