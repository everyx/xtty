package app

import (
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	uiterminal "github.com/nsgo-dev/nsgo/ui/terminal"

	"xtty/internal/config"
	"xtty/internal/design"
	"xtty/internal/i18n"
	xtterm "xtty/internal/terminal"
)

// tabDragGhost is the dragged row's mirror in a target window: the payload
// naming the tab/source/grab offset, and the pointer position in this
// window's tab-list coordinates.
type tabDragGhost struct {
	tabDragPayload
	pos core.Point
}

// sidebarMode names how the sidebar is laid out and animated: at rest, as
// the manual overlay slide, or as a fullscreen hide/restore transition.
type sidebarMode uint8

const (
	sidebarRest sidebarMode = iota
	sidebarManualOverlay
	sidebarFullscreenHide
	sidebarFullscreenReveal
)

// Workspace is one window: its tabs, the active one, and the global tab bar
// over the active tab's split tree. Each tab has its own dock area and
// layout, so switching tabs only switches which split tree shows.
type Workspace struct {
	app   *App
	scope *core.Scope
	// tabs is the tab list in order; active names the tab shown.
	tabs   *core.Signal[[]*Tab]
	active *core.Signal[string]
	// tabMRU is the tab keys most recently active first, the active tab
	// at the front while one is set, so closing or moving out the active
	// tab can return to the previous one rather than its neighbour.
	// Graph-goroutine confined like the rest of the workspace state; it
	// is only read synchronously at removal time, so it needs no signal.
	// Startup seeds enter it only through firstKey's activation, so a
	// seed that was never shown never poses as a previous active tab.
	tabMRU []string
	// collapsed hides the tab bar down to a rail holding its toggle.
	collapsed *core.Signal[bool]
	// reveal is how much of the bar shows while it animates: 1 shown, 0 hidden.
	// barMode says how it is laid out: manual overlay slide, fullscreen hide
	// overlay, or fullscreen clipped-slot reveal.
	reveal  *core.Signal[core.Points]
	barMode *core.Signal[sidebarMode]
	// sidebarRef is the sidebar root, so fullscreen entry can tell whether
	// keyboard focus was inside it.
	sidebarRef  *core.Ref
	titlebarRef *core.Ref
	// searchOpen shows the search bar, which finds in the active terminal;
	// searchText is what its field holds, and lastQuery what it searched
	// last, so a new query starts a search and the same one moves through
	// its matches.
	searchOpen *core.Signal[bool]
	searchText *core.Signal[string]
	// searchReveal is how far the search bar has slid and faded in: the bar
	// stays mounted while it runs back to 0 on close, so the exit shows.
	searchReveal *core.Signal[float32]
	lastQuery    string
	// topHover reveals the folded window's title bar at the top edge; the
	// terminal gets the whole window while it is hidden.
	topHover *core.Signal[bool]
	// topSuppressed keeps the folded bar hidden after a fold until the
	// pointer moves again, so folding and the bar's fade read as one motion.
	topSuppressed *core.Signal[bool]
	// topReveal fades the folded bar in and out.
	topReveal *core.Signal[float32]
	// menuOpen names the pane whose context menu is open, so only that pane's
	// menu shows and a split icon can close it.
	menuOpen *core.Signal[string]
	// searchKeyStop removes the Escape binding the search bar adds while it
	// is open.
	searchKeyStop func()
	// hudText is the size pill's text ("128×40") while it shows after a
	// resize; hudGen guards its hide timer.
	hudText *core.Signal[string]
	// hudDivider is the divider drag currently owning the pill (nil
	// when the pill shows a size flash instead).
	hudDivider *dock.DividerDrag
	hudGen     int
	hudStops   []func() bool
	// hudAlpha fades the pill in and out; hudAnimStop cancels a fade in
	// flight when a resize asks for the opposite one.
	hudAlpha    *core.Signal[float32]
	hudAnimStop func()
	// sizeHUD holds a pending grid-size flash until the active terminal
	// has drawn at its new layout: base is the grid when the resize began,
	// panel names its terminal, sidebar says a sidebar transition owns the
	// request, and transition says a fullscreen transition owns it. The
	// generation invalidates stale timers and callbacks.
	sizeHUDGen        int
	sizeHUDPending    bool
	sizeHUDPanel      string
	sizeHUDBase       [2]int
	sizeHUDSidebar    bool
	sizeHUDTransition bool
	sizeHUDStop       func() bool
	// Fullscreen transition state. effective fullscreen (fullscreenActive)
	// is driven by Env.FullScreen plus a pending F11 target and the live
	// surface size; normalSurface remembers the stable normal surface size
	// for exit settle, while normalFrame/normalMaximized remember the
	// window frame for persistence and new-window sizing.
	fullscreenActive  *core.Signal[bool]
	fullscreenPending *core.Signal[bool]
	// fullscreenReq wakes the fullscreen effect when an F11 request changes
	// its expected target while pending remains true.
	fullscreenReq      *core.Signal[int]
	fullscreenBusy     *core.Signal[bool]
	fullscreenExpected bool
	fullscreenSurface  core.Size
	fullscreenTimer    func() bool
	fullscreenGen      int
	fullscreenSeenBusy bool
	normalSurface      core.Size
	normalSurfaceOK    bool
	normalFrameW       core.Points
	normalFrameH       core.Points
	normalMaximized    bool
	normalFrameOK      bool
	normalPendingOK    bool
	normalPendingSurf  core.Size
	normalPendingFW    core.Points
	normalPendingFH    core.Points
	normalPendingMax   bool
	normalPendingFrame bool
	normalTimer        func() bool
	normalGen          int
	barWasFullscreen   bool
	stopBar            func()
	stopTop            func()
	// areaFrame is the terminal area's bounds in the window, reported by
	// OnLayout; directional focus and the divider overlays turn the
	// layout tree into pane rects inside it.
	areaFrame *core.Signal[core.Bounds]
	// barWidthSig is this window's sidebar width, seeded from the app's
	// restored init width; windows never share it.
	barWidthSig *core.Signal[core.Points]
	// barDragging is a sidebar width drag in flight, and barHandleHover is
	// the pointer over the resize strip: both signals drive the strip line's
	// look. barDragX is where the pointer went down (page points),
	// barDragStart the width then.
	barDragging    *core.Signal[bool]
	barHandleHover *core.Signal[bool]
	barDragX       core.Points
	barDragStart   core.Points
	// Tab drag state. tabBounds remembers each row's last layout (origin
	// relative to the tab list). dragTab is the press snapshot that may
	// become a drag; dragActive means the desktop drag session started.
	// dragKey/dragDY/dragSlot are signals so the dragged row, its siblings
	// and the insertion indicator re-render as the pointer moves.
	tabBounds     map[string]core.Bounds
	tabListSize   core.Size
	tabScrollRef  *core.Ref
	tabContentRef *core.Ref
	tabScrollY    *core.Signal[core.Points]
	// dragHover records the pointer over this window's tab list during a
	// drag, with dragHoverMine marking the source's own drag. The scroll
	// timer is armed once, on this workspace's scope.
	dragHover      bool
	dragHoverMine  bool
	dragHoverY     core.Points
	dragScrollStop func() bool
	dragKey        *core.Signal[string]
	// dragInSlot is this window's claim in a cross-window drag (-1 = none).
	dragInSlot *core.Signal[int]
	// dragGhost is the mirrored row shown while another window's drag
	// hovers this window's tab list (nil = no ghost).
	dragGhost  *core.Signal[*tabDragGhost]
	dragDY     *core.Signal[core.Points]
	dragSlot   *core.Signal[int]
	dragTab    *Tab
	dragActive bool
	dragSess   *desktop.DragSession
	dragSeq    uint64      // invalidates stale OnEnd after cancel/new drag
	dragStart  core.Point  // press point in page coordinates
	dragDown   core.Point  // press point inside the row at press time
	dragGrabY  core.Points // press point in tab-list coordinates
	dragBounds map[string]core.Bounds
	dragOthers []*Tab
	// activeSeq is the activation order stamped when this window is focused,
	// so last-used fallback survives another window's disposal.
	activeSeq uint64
}

// Tab is one tab: its split tree (a dock area over its own layout), the
// terminals in it, and the panel with the focus.
type Tab struct {
	// key names the tab, after the terminal it opened with, and stays as
	// its panels come and go.
	key         string
	area        *dock.AreaRef
	layout      *core.Signal[dock.Layout]
	panels      map[string]dock.PanelOptions
	activePanel *core.Signal[string]
	// refs reaches each terminal view, to move the keyboard to it when the
	// tab or pane changes.
	refs map[string]*terminal.Ref
	// count changes when a pane opens or closes, so the card layout rebuilds
	// with the split.
	count *core.Signal[int]
	// hover says the pointer is over the tab, so it shows its close button
	// like the selected tab does.
	hover *core.Signal[bool]
	// fades holds each pane's fade-in progress, created the first time the
	// pane shows: a new split (or a fresh window) fades in once, and layout
	// rebuilds or tab switches do not replay it.
	fades map[string]*core.Signal[float32]
	// parents says which pane each split was made from, so a pane that
	// exits can hand the keyboard back to its creator. When a pane goes,
	// its children climb to its own creator, keeping the chain pointing at
	// the nearest surviving ancestor.
	parents map[string]string
}

// NewWorkspace makes a window's workspace with the settings c holds: a
// first tab holding one terminal.
func (a *App) NewWorkspace(cx *core.Scope, c config.Config) *Workspace {
	return a.newWorkspace(cx, c, "")
}

func (a *App) newWorkspace(cx *core.Scope, c config.Config, dir string) *Workspace {
	return a.newWorkspaceWith(cx, c, xtterm.StartOptions{Dir: dir})
}

func (a *App) newWorkspaceWith(cx *core.Scope, c config.Config, opts xtterm.StartOptions) *Workspace {
	return a.newWorkspaceWithTabs(cx, c, []xtterm.StartOptions{opts})
}

func (a *App) newWorkspaceWithTabs(cx *core.Scope, c config.Config, opts []xtterm.StartOptions) *Workspace {
	if len(opts) == 0 {
		opts = []xtterm.StartOptions{{}}
	}
	w := &Workspace{app: a, scope: cx,
		tabs:              core.NewSignalFunc(cx, nil, sameTabs),
		active:            core.NewSignal(cx, ""),
		collapsed:         core.NewSignal(cx, false),
		reveal:            core.NewSignal(cx, core.Points(1)),
		barMode:           core.NewSignal(cx, sidebarRest),
		sidebarRef:        &core.Ref{},
		titlebarRef:       &core.Ref{},
		fullscreenActive:  core.NewSignal(cx, false),
		fullscreenPending: core.NewSignal(cx, false),
		fullscreenReq:     core.NewSignal(cx, 0),
		fullscreenBusy:    core.NewSignal(cx, false),
		searchOpen:        core.NewSignal(cx, false), searchReveal: core.NewSignal(cx, float32(0)),
		searchText: core.NewSignal(cx, ""),
		topHover:   core.NewSignal(cx, false), topReveal: core.NewSignal(cx, float32(0)),
		topSuppressed: core.NewSignal(cx, false),
		hudText:       core.NewSignal(cx, ""), hudAlpha: core.NewSignal(cx, float32(0)),
		menuOpen: core.NewSignal(cx, ""), areaFrame: core.NewSignal(cx, core.Bounds{}),
		tabBounds: map[string]core.Bounds{}, tabScrollRef: &core.Ref{}, tabContentRef: &core.Ref{}, tabScrollY: core.NewSignal(cx, core.Points(0)),
		dragKey: core.NewSignal(cx, ""), dragDY: core.NewSignal(cx, core.Points(0)), dragSlot: core.NewSignal(cx, 0), dragInSlot: core.NewSignal(cx, -1), dragGhost: core.NewSignal[*tabDragGhost](cx, nil), barWidthSig: core.NewSignal(cx, a.barWidthInit),
		barDragging: core.NewSignal(cx, false), barHandleHover: core.NewSignal(cx, false)}
	// Register for app-level panel ownership (see wsOfPanel); Cleanup
	// runs only at real disposal, so a close the user cancels (the
	// confirm dialog) never unregisters a live workspace. The persisted
	// sidebar width follows the last window to close, so disposal is
	// also where it saves.
	a.workspaces = append(a.workspaces, w)
	cx.Cleanup(func() {
		// A drag this window owned dies with it; cancel its native session
		// and clear every window's claim/ghost so nothing completes stale.
		if w.hasTabDrag() {
			w.abortTabDrag()
		}
		if a.lastUsed == w {
			a.lastUsed = nil
		}
		a.saveBarWidth(w)
		for i, x := range a.workspaces {
			if x == w {
				a.workspaces = append(a.workspaces[:i], a.workspaces[i+1:]...)
				return
			}
		}
	})
	// Seeds are inserted without activation: only the first tab is ever
	// shown, so only it may enter the MRU history (see tabMRU).
	var firstKey string
	for _, opt := range opts {
		t := w.insertNewTab(c, opt, "")
		if firstKey == "" {
			firstKey = t.key
		}
	}
	w.activateTab(firstKey)
	// A window is the last-used one while it has focus; launches asking
	// for a new tab target it.
	cx.Effect(func() {
		if cx.Env().Lifecycle() == core.LifecycleActive {
			a.activitySeq++
			w.activeSeq = a.activitySeq
			a.lastUsed = w
		}
	})
	// The window controls follow the folded title bar and fullscreen:
	// hidden while fullscreen, or while the folded bar is hidden, shown with
	// it on hover, and shown whenever the sidebar is open.
	cx.Effect(func() {
		hidden := w.fullscreenActive.Get() || (w.collapsed.Get() && !w.topHover.Get())
		desktop.SetWindowControls(cx, desktop.WindowControls{Hidden: hidden})
	})
	// Fullscreen transition state. Env.FullScreen is the platform source;
	// F11 also sets a pending expected target so both notification orders
	// (state then surface resize, or the reverse) coalesce into one layout.
	cx.Effect(func() {
		actual := desktop.FullScreen(cx)
		surface := cx.Env().Window()
		display := cx.Env().Display().Frame.Size
		_ = w.fullscreenReq.Get()
		pending := w.fullscreenPending.Get()
		active := w.fullscreenActive.Get()
		desired := actual
		if pending {
			desired = w.fullscreenExpected
		}
		fullscreenReached := display.Width <= 0 || display.Height <= 0 ||
			(surface.Width == display.Width && surface.Height == display.Height)
		normalMatch := false
		if w.normalSurfaceOK {
			normalMatch = surface == w.normalSurface
		} else {
			sw, sh := w.app.savedWindowSize()
			normalMatch = surface.Width == sw && surface.Height == sh
		}
		externalExit := active && pending == false && actual && w.fullscreenSurface != (core.Size{}) &&
			surface != w.fullscreenSurface && normalMatch
		leaving := active && (!desired || externalExit)
		entered := false
		exited := false
		cx.Untrack(func() {
			if !active && desired && fullscreenReached {
				active = true
				entered = true
				w.fullscreenSurface = surface
				w.fullscreenActive.Set(true)
			}
			if active && leaving && normalMatch {
				active = false
				exited = true
				w.fullscreenActive.Set(false)
			}
			if active && !leaving && surface.Width > 0 && surface.Height > 0 {
				w.fullscreenSurface = surface
			}
			if pending && actual == w.fullscreenExpected {
				w.fullscreenPending.Set(false)
				pending = false
			}
			busy := pending || desired != active || actual != active || (active && leaving)
			if w.fullscreenBusy.Get() != busy {
				w.fullscreenBusy.Set(busy)
			}
			if busy {
				if !w.fullscreenSeenBusy {
					w.beginFullscreenSizeHUD()
					w.armFullscreenTimeout()
				}
			} else {
				w.clearFullscreenTimeout()
			}
			w.fullscreenSeenBusy = busy
			if entered {
				w.fullscreenEnteredCleanup()
			}
			if exited {
				w.fullscreenExitedCleanup()
			}
		})
	})
	// Remember the normal window frame for persistence and new-window
	// sizing only while no fullscreen transition is active. The live
	// normal surface size is separate because on Linux desktop.Frame
	// reports GTK's default size, not a maximized/WM frame. A surface that
	// exactly fills the current display is held as a candidate briefly so
	// an external fullscreen surface resize arriving before the FullScreen
	// notification cannot overwrite the normal geometry.
	cx.Effect(func() {
		actual := desktop.FullScreen(cx)
		surface := cx.Env().Window()
		frame := desktop.Frame(cx)
		maximized := desktop.Maximized(cx)
		display := cx.Env().Display().Frame.Size
		pending := w.fullscreenPending.Get()
		active := w.fullscreenActive.Get()
		busy := w.fullscreenBusy.Get()
		desired := actual
		if pending {
			desired = w.fullscreenExpected
		}
		if desired || actual || active || pending || busy {
			cx.Untrack(func() { w.cancelNormalCandidate() })
			return
		}
		matchesDisplay := display.Width > 0 && display.Height > 0 &&
			surface.Width == display.Width && surface.Height == display.Height
		cx.Untrack(func() {
			if matchesDisplay {
				w.normalPendingOK = true
				w.normalPendingSurf = surface
				w.normalPendingFrame = frame.Width > 0 && frame.Height > 0
				if w.normalPendingFrame {
					w.normalPendingFW, w.normalPendingFH = frame.Width, frame.Height
					w.normalPendingMax = maximized
				}
				w.armNormalCandidate()
				return
			}
			w.cancelNormalCandidate()
			if surface.Width > 0 && surface.Height > 0 {
				w.normalSurface = surface
				w.normalSurfaceOK = true
			}
			if frame.Width > 0 && frame.Height > 0 {
				w.normalFrameW, w.normalFrameH = frame.Width, frame.Height
				w.normalMaximized = maximized
				w.normalFrameOK = true
			}
		})
	})
	// Register fullscreen request errors so a refused request converges to
	// the actual platform state instead of leaving a pending transition.
	cx.Run(func() {
		desktop.OnFullScreenError(cx, func(error) {
			cx.Post(func() { w.convergeFullscreenNow() })
		})
	})
	// The bar slides at the shell's pace and easing, a frame at a time as
	// ui.SidebarShell's inset variant does: only the bar moves, so the
	// terminal is resized once, when the slide starts or ends. The size
	// pill waits for the post-draw grid and compares it with where the
	// transition began, so a reversal that ends where it started stays quiet.
	cx.Effect(func() {
		collapsed := w.collapsed.Get()
		fullscreen := w.fullscreenActive.Get()
		wasFullscreen := w.barWasFullscreen
		w.barWasFullscreen = fullscreen
		if w.stopBar != nil {
			w.stopBar()
			w.stopBar = nil
		}
		from := core.Untracked(cx, w.reveal.Get)
		mode := core.Untracked(cx, w.barMode.Get)
		to := core.Points(1)
		if collapsed || fullscreen {
			to = 0
		}
		nextMode := sidebarRest
		fullscreenTransition := fullscreen || wasFullscreen ||
			mode == sidebarFullscreenHide || mode == sidebarFullscreenReveal
		switch {
		case fullscreen:
			if to == 0 && from == 0 {
				cx.Untrack(func() { w.barMode.Set(sidebarRest) })
				return
			}
			nextMode = sidebarFullscreenHide
		case collapsed:
			if from == 0 {
				cx.Untrack(func() {
					w.barMode.Set(sidebarRest)
					if w.sizeHUDPending && w.sizeHUDSidebar {
						w.clearSizeHUD()
					}
				})
				return
			}
			if wasFullscreen || mode == sidebarFullscreenHide || mode == sidebarFullscreenReveal {
				// Exiting fullscreen into a manually collapsed bar: snap.
				cx.Untrack(func() {
					w.reveal.Set(0)
					w.barMode.Set(sidebarRest)
				})
				return
			}
			nextMode = sidebarManualOverlay
		default:
			if from == 1 {
				cx.Untrack(func() { w.barMode.Set(sidebarRest) })
				return
			}
			if wasFullscreen || mode == sidebarFullscreenHide || mode == sidebarFullscreenReveal {
				nextMode = sidebarFullscreenReveal
			} else {
				nextMode = sidebarManualOverlay
			}
		}
		if from == to {
			cx.Untrack(func() {
				w.barMode.Set(sidebarRest)
				if w.sizeHUDPending && w.sizeHUDSidebar {
					w.clearSizeHUD()
				}
			})
			return
		}
		cx.Untrack(func() {
			gen := 0
			if !fullscreenTransition {
				gen = w.beginSidebarSizeHUD()
			}
			w.topSuppressed.Set(collapsed || fullscreen)
			if cx.Env().ReduceMotion() {
				w.reveal.Set(to)
				w.barMode.Set(sidebarRest)
				if gen != 0 {
					w.armSizeHUDFallback(gen)
				}
				return
			}
			w.barMode.Set(nextMode)
			w.stopBar = cx.Animate(sidebarSlide, design.EaseMove, func(p float64) {
				w.reveal.Set(from + (to-from)*core.Points(p))
				if p == 1 {
					w.barMode.Set(sidebarRest)
					if to == 0 {
						// Hiding resized the terminal when the slide began.
						w.finishCurrentSizeHUD()
					} else if w.sizeHUDPending && !w.sizeHUDTransition {
						w.armSizeHUDFallback(w.sizeHUDGen)
					}
				}
			})
		})
	})
	// A window resize shows the active terminal's size, then lets it go.
	// The first run records the opening size; it is not a resize.
	seenWindowSize := false
	cx.Effect(func() {
		_ = cx.Env().Window()
		if !seenWindowSize {
			seenWindowSize = true
			return
		}
		cx.Untrack(func() { w.beginWindowSizeHUD() })
	})
	// The folded bar fades in on hover and out when the pointer leaves or the
	// sidebar comes back.
	cx.Effect(func() {
		show := w.collapsed.Get() && !w.fullscreenActive.Get() && w.topHover.Get() && !w.topSuppressed.Get() && w.reveal.Get() == 0
		from := core.Untracked(cx, w.topReveal.Get)
		target := float32(0)
		if show {
			target = 1
		}
		if w.stopTop != nil {
			w.stopTop()
			w.stopTop = nil
		}
		if from == target {
			return
		}
		cx.Untrack(func() {
			if cx.Env().ReduceMotion() {
				w.topReveal.Set(target)
				return
			}
			w.stopTop = cx.Animate(topBarSlide, design.EaseEnter, func(p float64) {
				w.topReveal.Set(from + (target-from)*float32(p))
			})
		})
	})
	// The search bar slides and fades in on open and back out on close; it
	// stays mounted while it fades out, so the exit can be seen.
	var stopSearch func()
	cx.Effect(func() {
		open := w.searchOpen.Get()
		from := core.Untracked(cx, w.searchReveal.Get)
		target, dur, easing := float32(0), searchHide, design.EaseExit
		if open {
			target, dur, easing = 1, searchShow, design.EaseEnter
		}
		if from == target {
			return
		}
		if stopSearch != nil {
			stopSearch()
			stopSearch = nil
		}
		cx.Untrack(func() {
			if cx.Env().ReduceMotion() {
				w.searchReveal.Set(target)
				return
			}
			stopSearch = cx.Animate(dur, easing, func(p float64) {
				w.searchReveal.Set(from + (target-from)*float32(p))
			})
		})
	})
	// Escape cancels an active tab drag: see the dragKey-keyed binding
	// in hookKeys (root.go), which exists only while a drag is active.
	// Escape closes the search bar before it goes back from the window.
	cx.OnBackPress(func() bool {
		if !w.searchOpen.Get() {
			return false
		}
		w.closeSearch()
		return true
	})

	return w
}

// sameTabs compares tab lists by their tabs' keys, as tabs hold maps and so
// are not comparable.
func sameTabs(a, b []*Tab) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key != b[i].key {
			return false
		}
	}
	return true
}

// tab returns the tab named key, or nil.
func (w *Workspace) tab(key string) *Tab {
	for _, t := range w.tabs.Get() {
		if t.key == key {
			return t
		}
	}
	return nil
}

// activeTab returns the tab shown, or nil.
func (w *Workspace) activeTab() *Tab { return w.tab(w.active.Get()) }

// activateTab makes key active and records it as most recently used.
// An empty key clears the active tab and the MRU history (the workspace
// has no tabs). Every production active-tab change goes through here so
// the history always names the tab the user was on before the current one.
func (w *Workspace) activateTab(key string) {
	if key == "" {
		w.active.Set("")
		w.tabMRU = nil
		return
	}
	w.forgetTabMRU(key)
	w.tabMRU = append([]string{key}, w.tabMRU...)
	w.active.Set(key)
	w.scope.Post(func() { w.revealTab(key) })
}

// forgetTabMRU drops key from the MRU history, when a tab leaves this
// workspace by closing or moving out.
func (w *Workspace) forgetTabMRU(key string) {
	kept := w.tabMRU[:0]
	for _, k := range w.tabMRU {
		if k != key {
			kept = append(kept, k)
		}
	}
	// Clear the tail so a dropped key does not linger in the backing array.
	for i := len(kept); i < len(w.tabMRU); i++ {
		w.tabMRU[i] = ""
	}
	w.tabMRU = kept
}

// nextMRUTab returns the most recently active key still in remaining,
// or "" when no history entry survives.
func (w *Workspace) nextMRUTab(remaining []*Tab) string {
	for _, k := range w.tabMRU {
		for _, t := range remaining {
			if t.key == k {
				return k
			}
		}
	}
	return ""
}

// tabAfterRemove picks the tab to show once the active tab leaves: the most
// recently active survivor, else the tab now at the removed index (clamped to
// the last).
func (w *Workspace) tabAfterRemove(remaining []*Tab, idx int) string {
	if len(remaining) == 0 {
		return ""
	}
	if k := w.nextMRUTab(remaining); k != "" {
		return k
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(remaining) {
		idx = len(remaining) - 1
	}
	return remaining[idx].key
}

// tabOfPanel returns the tab holding panel key, or nil.
func (w *Workspace) tabOfPanel(key string) *Tab {
	for _, t := range w.tabs.Get() {
		if _, ok := t.panels[key]; ok {
			return t
		}
	}
	return nil
}

// newTab appends a tab holding one terminal, in dir (the home directory
// when empty), and shows it. Programmatic and CLI launches use this;
// user-initiated new-tab actions use newTabAfterActive.
func (w *Workspace) newTab(c config.Config, dir string) *Tab {
	return w.newTabWith(c, xtterm.StartOptions{Dir: dir})
}

// newTabWith appends a tab holding one terminal started with opts and shows
// it.
func (w *Workspace) newTabWith(c config.Config, opts xtterm.StartOptions) *Tab {
	t := w.insertNewTab(c, opts, "")
	w.activateTab(t.key)
	return t
}

// newTabAfterActive inserts a tab immediately after the active tab, or
// appends when there is no active tab, and shows it.
func (w *Workspace) newTabAfterActive(c config.Config, dir string) *Tab {
	afterKey := w.active.Get()
	t := w.insertNewTab(c, xtterm.StartOptions{Dir: dir}, afterKey)
	w.activateTab(t.key)
	return t
}

// insertNewTab builds a tab and inserts it after the tab named by
// afterKey; an empty or unknown afterKey appends at the end. It does not
// activate the tab: callers that show it activate it themselves, so a
// startup seed can stay out of the MRU history entirely.
func (w *Workspace) insertNewTab(c config.Config, opts xtterm.StartOptions, afterKey string) *Tab {
	key := w.app.sessions.NewKey()
	t := &Tab{key: key, area: &dock.AreaRef{}, panels: map[string]dock.PanelOptions{},
		activePanel: core.NewSignal(w.scope, key), refs: map[string]*terminal.Ref{key: &terminal.Ref{}},
		count: core.NewSignal(w.scope, 1), hover: core.NewSignal(w.scope, false), fades: map[string]*core.Signal[float32]{},
		parents: map[string]string{}}
	l := dock.Layout{Center: dock.Tabs(key)}
	// A layout holds splits of panels, which are not comparable: compare
	// them by what they draw.
	t.layout = core.NewSignalFunc(w.scope, l, func(a, b dock.Layout) bool { return reflect.DeepEqual(a, b) })
	// A terminal that fails to start keeps its panel, which shows the error
	// with a restart button, rather than leaving a blank window.
	_, _ = w.app.NewTerminal(key, c, opts)
	t.panels[key] = dock.PanelOptions{}
	if len(w.tabs.Get()) > 0 {
		w.animateTabList()
	}
	w.tabs.Update(func(ts []*Tab) []*Tab {
		if afterKey != "" {
			for i, tab := range ts {
				if tab.key == afterKey {
					out := make([]*Tab, 0, len(ts)+1)
					out = append(out, ts[:i+1]...)
					out = append(out, t)
					out = append(out, ts[i+1:]...)
					return out
				}
			}
		}
		out := make([]*Tab, len(ts), len(ts)+1)
		copy(out, ts)
		return append(out, t)
	})
	return t
}

// Node renders the workspace: the window chrome, the active tab's split
// tree, and the search bar.
func (w *Workspace) Node(cx *core.Scope, c config.Config) core.Node {
	content := core.Each(func() []*Tab { return w.tabs.Get() }, func(t *Tab) string { return t.key },
		func(cx *core.Scope, tf func() *Tab, _ func() int) core.Node {
			t := tf()
			// Only the active tab builds its dock tree; the others are empty
			// placeholders in the same frame, so a background program's
			// terminal is not kept laid out (and snapshotted) for nothing.
			// The session and its scrollback live outside the view, so
			// switching back mounts the terminal at its full size again.
			return core.View{TestID: "tab-content-" + t.key, StyleFunc: func() core.Style {
				s := core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
					MinWidth: core.Pt(0), MinHeight: core.Pt(0)}
				if t.count.Get() > 1 {
					s.Padding = core.All(design.Space8)
				}
				if w.active.Get() != t.key {
					s.PointerEvents = core.PointerEventsNone
				} else {
					s.ZIndex = 1
				}
				return s
			}, Children: []core.Node{
				core.Show{When: func() bool { return w.active.Get() == t.key },
					Then: func(*core.Scope) core.Node { return t.node(cx, w, c) }},
			}}
		})
	// The tabs stack in this area; the dock and the pane add their card look
	// only once there is a split. The search bar floats over the bottom of
	// the area, so it takes no room from the terminal while it is open.
	area := core.View{TestID: "terminal-area", OnLayout: func(b core.Bounds) {
		if b != w.areaFrame.Get() {
			w.areaFrame.Set(b)
		}
		w.onTerminalAreaLayout()
	}, OnMouseEnter: func(core.MouseEvent) { w.topHover.Set(false) },
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
		Style:   core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Position: core.Relative, Overflow: core.Hidden},
		Children: []core.Node{content, core.Show{When: func() bool { return w.searchOpen.Get() || w.searchReveal.Get() > 0 }, Then: func(cx *core.Scope) core.Node { return w.searchBar(cx) }},
			core.Show{When: func() bool { return w.hudText.Get() != "" },
				Then: func(*core.Scope) core.Node { return w.sizeHUD(cx) }}}}
	// The tab bar slides to nothing while its hot zone waits; the terminal
	// keeps the whole window while the bar is gone.
	children := []core.Node{w.tabBar(cx), area,
		core.Show{When: func() bool { return !w.fullscreenActive.Get() && (w.collapsed.Get() || w.topReveal.Get() > 0) },
			Then: func(*core.Scope) core.Node { return w.collapsedTitlebar(cx) }},
	}
	// The window background is an accent tint over the theme, or clear when
	// the window material shows behind it.
	bg := workspaceBackground(cx)
	return core.View{TestID: "workspace", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style: core.Style{Direction: core.Row, FlexGrow: 1, Position: core.Relative, Background: bg},
		// The sidebar width drag is tracked here, at the root: the pointer
		// may leave the thin handle mid-drag, but never the window.
		OnMouseMove: func(ev core.MouseEvent) {
			if w.barDragging.GetUntracked() {
				w.setBarWidth(w.barDragStart + (ev.PagePosition.X - w.barDragX))
			}
			w.tabDragMove(cx, ev.PagePosition)
		},
		OnMouseLeave: func(core.MouseEvent) {
			w.barHandleHover.Set(false)
			w.barDragging.Set(false)
			// A press that never reached the drag threshold dies when the
			// pointer leaves the window; an active desktop drag survives
			// until its session ends.
			if w.dragTab != nil && !w.dragActive {
				w.clearTabDrag()
			}
		},
		OnPressUp: func(core.PressEvent) {
			if w.barDragging.GetUntracked() {
				w.barDragging.Set(false)
			}
		},
		Children: children}
}

// sizeHUD is the transient grid-size pill at the terminal area's bottom
// centre of the window, shown while a resize settles or a divider is
// dragged, like Ghostty's resize overlay.
func (w *Workspace) sizeHUD(cx *core.Scope) core.Node {
	colors := cx.Palette()
	return core.View{StyleFunc: func() core.Style {
		return core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Opacity: core.Alpha(w.hudAlpha.Get()),
			Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, PointerEvents: core.PointerEventsNone, ZIndex: 10}
	},
		Children: []core.Node{core.View{
			StyleFunc: func() core.Style {
				return ui.FinOf(cx).Glass().Over(core.Style{Height: core.Pt(30), Padding: core.Symmetric(0, design.Space12),
					CornerRadius: design.RadiusPill, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
					BorderWidth: 0, Background: ui.Alpha(chromeSurface(cx, 0.06), 0.92)})
			},
			Children: []core.Node{core.Text{ContentFunc: w.hudText.Get, TestID: "size-hud",
				Style:     design.TypeHUD,
				StyleFunc: func() core.Style { return core.Style{Color: colors.Text} }}},
		}}}
}

func (w *Workspace) cancelNormalCandidate() {
	w.normalGen++
	if w.normalTimer != nil {
		w.normalTimer()
		w.normalTimer = nil
	}
	w.normalPendingOK = false
}

func (w *Workspace) armNormalCandidate() {
	if !w.normalPendingOK {
		return
	}
	if w.normalTimer != nil {
		return
	}
	gen := w.normalGen
	w.scope.Run(func() {
		w.normalTimer = w.scope.AfterFunc(normalCandidateDelay, func() {
			w.normalTimer = nil
			if gen != w.normalGen || !w.normalPendingOK {
				return
			}
			if desktop.FullScreen(w.scope) || w.fullscreenActive.Get() || w.fullscreenPending.Get() || w.fullscreenBusy.Get() {
				w.cancelNormalCandidate()
				return
			}
			w.normalSurface = w.normalPendingSurf
			w.normalSurfaceOK = true
			if w.normalPendingFrame {
				w.normalFrameW, w.normalFrameH = w.normalPendingFW, w.normalPendingFH
				w.normalMaximized = w.normalPendingMax
				w.normalFrameOK = true
			}
			w.normalPendingOK = false
		})
	})
}

func (w *Workspace) fullscreenEnteredCleanup() {
	if w.stopTop != nil {
		w.stopTop()
		w.stopTop = nil
	}
	w.topHover.Set(false)
	w.topReveal.Set(0)
	w.barDragging.Set(false)
	w.barHandleHover.Set(false)
	if w.hasTabDrag() {
		w.abortTabDrag()
	} else if w.dragTab != nil {
		w.clearTabDrag()
	}
	for _, t := range w.tabs.Get() {
		t.hover.Set(false)
	}
	if w.sidebarRef.HoldsFocus() || w.titlebarRef.HoldsFocus() {
		w.refocusActive()
	}
}

func (w *Workspace) fullscreenExitedCleanup() {
	w.topHover.Set(false)
}

// sidebarLocked reports whether the sidebar is hidden or animating for
// fullscreen, so its controls must not take pointer/focus interaction.
func (w *Workspace) sidebarLocked() bool {
	if w.fullscreenActive.Get() || w.fullscreenBusy.Get() {
		return true
	}
	m := w.barMode.Get()
	return m == sidebarFullscreenHide || m == sidebarFullscreenReveal
}

// fullscreenDesired is the target fullscreen state: a pending F11 request's
// expected state, else the platform's reported state.
func (w *Workspace) fullscreenDesired() bool {
	if w.fullscreenPending.Get() {
		return w.fullscreenExpected
	}
	return desktop.FullScreen(w.scope)
}

// fullscreenTransitionActive reports whether a fullscreen change is pending
// or still waiting for its layout to settle.
func (w *Workspace) fullscreenTransitionActive() bool {
	return w.fullscreenBusy.Get() || w.fullscreenPending.Get() ||
		w.fullscreenDesired() != w.fullscreenActive.Get()
}

// fullscreenHUDSuppressed reports whether ordinary window-resize HUD requests
// must wait for the fullscreen transition's own final HUD.
func (w *Workspace) fullscreenHUDSuppressed() bool {
	if w.fullscreenTransitionActive() {
		return true
	}
	m := w.barMode.Get()
	return m == sidebarFullscreenHide || m == sidebarFullscreenReveal
}

// fullscreenHUDReady reports whether the transition has reached its final
// effective state and any fullscreen hide slide has finished.
func (w *Workspace) fullscreenHUDReady() bool {
	if w.fullscreenActive.Get() != w.fullscreenDesired() {
		return false
	}
	return w.barMode.Get() != sidebarFullscreenHide
}

// beginFullscreenSizeHUD arms the single HUD request owned by a fullscreen
// transition, independent of whether the sidebar itself animates.
func (w *Workspace) beginFullscreenSizeHUD() {
	panel, cols, rows, ok := w.activeGrid()
	if !ok {
		w.clearSizeHUD()
		return
	}
	w.sizeHUDPending = true
	w.sizeHUDPanel = panel
	w.sizeHUDBase = [2]int{cols, rows}
	w.sizeHUDSidebar = false
	w.sizeHUDTransition = true
	w.sizeHUDGen++
	gen := w.sizeHUDGen
	if w.sizeHUDStop != nil {
		w.sizeHUDStop()
		w.sizeHUDStop = nil
	}
	w.armSizeHUDFallback(gen)
}

const (
	fullscreenTimeout    = time.Second
	normalCandidateDelay = 500 * time.Millisecond
)

// armFullscreenTimeout bounds a fullscreen transition that never receives
// the expected platform state or surface size, forcing convergence.
func (w *Workspace) armFullscreenTimeout() {
	w.fullscreenGen++
	gen := w.fullscreenGen
	if w.fullscreenTimer != nil {
		w.fullscreenTimer()
		w.fullscreenTimer = nil
	}
	w.scope.Run(func() {
		w.fullscreenTimer = w.scope.AfterFunc(fullscreenTimeout, func() {
			w.fullscreenTimer = nil
			if gen != w.fullscreenGen || !w.fullscreenBusy.Get() {
				return
			}
			w.convergeFullscreenNow()
		})
	})
}

func (w *Workspace) clearFullscreenTimeout() {
	w.fullscreenGen++
	if w.fullscreenTimer != nil {
		w.fullscreenTimer()
		w.fullscreenTimer = nil
	}
}

// convergeFullscreenNow clears a pending/errored transition and snaps the
// sidebar presentation to the actual platform fullscreen state.
func (w *Workspace) convergeFullscreenNow() {
	actual := desktop.FullScreen(w.scope)
	wasActive := w.fullscreenActive.Get()
	if w.stopBar != nil {
		w.stopBar()
		w.stopBar = nil
	}
	w.cancelNormalCandidate()
	w.clearFullscreenTimeout()
	w.fullscreenPending.Set(false)
	w.fullscreenExpected = actual
	w.fullscreenActive.Set(actual)
	w.fullscreenBusy.Set(false)
	w.fullscreenSeenBusy = false
	target := core.Points(1)
	if actual || w.collapsed.Get() {
		target = 0
	}
	if target != w.reveal.Get() {
		w.beginFullscreenSizeHUD()
	} else {
		w.clearSizeHUD()
	}
	w.reveal.Set(target)
	w.barMode.Set(sidebarRest)
	if actual && !wasActive {
		w.fullscreenEnteredCleanup()
	} else if !actual && wasActive {
		w.fullscreenExitedCleanup()
	}
}

// toggleFullscreen starts an F11 fullscreen toggle. The pending expected
// target lets the layout transition coalesce whichever of the platform's
// fullscreen state and surface resize notifications arrives first.
func (w *Workspace) toggleFullscreen(cx *core.Scope) {
	if !desktop.CanFullScreen(cx) {
		return
	}
	target := !desktop.FullScreen(cx)
	if w.fullscreenPending.Get() {
		target = !w.fullscreenExpected
	}
	w.fullscreenExpected = target
	w.fullscreenPending.Set(true)
	w.fullscreenReq.Update(func(n int) int { return n + 1 })
	desktop.ToggleFullScreen(cx)
}

// activeGrid returns the active tab's focused panel and its current grid.
func (w *Workspace) activeGrid() (panel string, cols, rows int, ok bool) {
	t := w.activeTab()
	if t == nil {
		return "", 0, 0, false
	}
	panel = t.activePanel.Get()
	ts, ok := w.app.Terminal(panel)
	if !ok || ts.Term() == nil {
		return panel, 0, 0, false
	}
	cols, rows = ts.Term().Size()
	return panel, cols, rows, cols > 0 && rows > 0
}

// beginSidebarSizeHUD records a sidebar transition's baseline grid before
// its layout changes. Mid-slide reversals preserve the baseline so only the
// final settled size is compared; a different panel starts fresh.
func (w *Workspace) beginSidebarSizeHUD() int {
	panel, cols, rows, ok := w.activeGrid()
	if !ok {
		w.clearSizeHUD()
		return 0
	}
	if !w.sizeHUDPending || !w.sizeHUDSidebar || w.sizeHUDPanel != panel {
		w.sizeHUDPending = true
		w.sizeHUDPanel = panel
		w.sizeHUDBase = [2]int{cols, rows}
	}
	w.sizeHUDSidebar = true
	w.sizeHUDTransition = false
	w.sizeHUDGen++
	gen := w.sizeHUDGen
	if w.sizeHUDStop != nil {
		w.sizeHUDStop()
		w.sizeHUDStop = nil
	}
	return gen
}

// beginWindowSizeHUD starts a fresh request for an OS window resize; the
// baseline is the grid before this frame's layout.
func (w *Workspace) beginWindowSizeHUD() {
	if w.fullscreenHUDSuppressed() || (w.sizeHUDPending && w.sizeHUDTransition) {
		return
	}
	panel, cols, rows, ok := w.activeGrid()
	if !ok {
		w.clearSizeHUD()
		return
	}
	w.sizeHUDPending = true
	w.sizeHUDPanel = panel
	w.sizeHUDBase = [2]int{cols, rows}
	w.sizeHUDSidebar = false
	w.sizeHUDTransition = false
	w.sizeHUDGen++
	w.armSizeHUDFallback(w.sizeHUDGen)
}

// clearSizeHUD drops a pending size pill request and cancels its fallback.
func (w *Workspace) clearSizeHUD() {
	w.sizeHUDPending = false
	w.sizeHUDPanel = ""
	w.sizeHUDSidebar = false
	w.sizeHUDTransition = false
	w.sizeHUDGen++
	if w.sizeHUDStop != nil {
		w.sizeHUDStop()
		w.sizeHUDStop = nil
	}
}

// armSizeHUDFallback finishes gen after a frame even when no area layout
// arrives (for example a coalesced reduced-motion toggle whose net layout
// did not change). While a slide runs it re-arms rather than expiring.
func (w *Workspace) armSizeHUDFallback(gen int) {
	if w.sizeHUDStop != nil {
		w.sizeHUDStop()
		w.sizeHUDStop = nil
	}
	if !w.sizeHUDPending || gen != w.sizeHUDGen {
		return
	}
	w.scope.Run(func() {
		w.sizeHUDStop = w.scope.AfterFunc(sizeHUDFallback, func() {
			w.sizeHUDStop = nil
			if !w.sizeHUDPending || gen != w.sizeHUDGen {
				return
			}
			if w.sizeHUDTransition {
				if !w.fullscreenHUDReady() {
					w.armSizeHUDFallback(gen)
					return
				}
			} else if m := w.barMode.Get(); m == sidebarManualOverlay || m == sidebarFullscreenHide {
				w.armSizeHUDFallback(gen)
				return
			}
			w.finishSizeHUD(gen)
		})
	})
}

// finishSizeHUD settles a pending request using the post-draw grid. The
// request clears first, and the active panel must still match, so a stale
// request or a tab switch cannot flash or announce the wrong terminal.
func (w *Workspace) finishSizeHUD(gen int) {
	if !w.sizeHUDPending || gen != w.sizeHUDGen {
		return
	}
	base, panel := w.sizeHUDBase, w.sizeHUDPanel
	w.clearSizeHUD()
	if w.hudDivider != nil || w.barDragging.GetUntracked() {
		return
	}
	t := w.activeTab()
	if t == nil || t.activePanel.Get() != panel || w.tabOfPanel(panel) != t {
		return
	}
	ts, ok := w.app.Terminal(panel)
	if !ok || ts.Term() == nil {
		return
	}
	cols, rows := ts.Term().Size()
	if cols <= 0 || rows <= 0 || [2]int{cols, rows} == base {
		return
	}
	w.flashSizeHUD(cols, rows)
}

func (w *Workspace) finishCurrentSizeHUD() {
	if w.sizeHUDPending {
		w.finishSizeHUD(w.sizeHUDGen)
	}
}

// onTerminalAreaLayout runs after the terminal's canvas has drawn at its
// new layout (NSGo commits canvases before OnLayout handlers), so reading
// the grid here gives the final size, not the previous frame's.
func (w *Workspace) onTerminalAreaLayout() {
	if !w.sizeHUDPending {
		return
	}
	if w.barDragging.GetUntracked() {
		w.clearSizeHUD()
		return
	}
	if m := w.barMode.Get(); m == sidebarManualOverlay || m == sidebarFullscreenHide {
		return
	}
	if w.sizeHUDTransition && !w.fullscreenHUDReady() {
		return
	}
	w.finishCurrentSizeHUD()
}

func (w *Workspace) flashSizeHUD(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	w.flashHUD(fmt.Sprintf("%d×%d", cols, rows), hudDwell)
}

// showSizeHUD flashes the active terminal's grid size in the centre
// pill, hiding it again after a short pause without another resize.
func (w *Workspace) showSizeHUD() {
	if _, cols, rows, ok := w.activeGrid(); ok {
		w.flashSizeHUD(cols, rows)
	}
}

// flashHUD shows text in the centre pill for dwell, then fades it out.
// A newer flash (or a divider drag) supersedes it via hudGen. Timers and
// fades run owned by the workspace scope so a content rebuild cannot drop
// them and leave the pill stuck; screen readers hear the grid size.
func (w *Workspace) flashHUD(text string, dwell time.Duration) {
	w.scope.Run(func() {
		w.clearSizeHUD()
		w.hudDivider = nil // a size flash owns the pill now, not a divider drag
		w.hudGen++
		gen := w.hudGen
		w.hudText.Set(text)
		w.scope.Announce(text)
		for _, stop := range w.hudStops {
			stop()
		}
		w.hudStops = w.hudStops[:0]
		w.setHUDAlpha(1, hudFadeIn, design.EaseEnter)
		w.hudStops = append(w.hudStops,
			w.scope.AfterFunc(dwell, func() {
				if w.hudGen == gen {
					w.setHUDAlpha(0, hudFadeOut, design.EaseExit)
				}
			}),
			w.scope.AfterFunc(dwell+hudFadeOut+20*time.Millisecond, func() {
				if w.hudGen == gen {
					w.hudText.Set("")
				}
			}))
	})
}

// onDividerDrag shows the two neighbouring panes' live shares while a
// split divider is dragged ("42% · 58%"), then fades the pill out
// shortly after the drag ends. Dock-edge drags (ID 0) have no pair to
// report and are ignored.
func (w *Workspace) onDividerDrag(d dock.DividerDrag) {
	w.scope.Run(func() {
		if d.Phase == core.GestureEnded || d.Phase == core.GestureCancelled {
			// Only the drag that showed the shares may linger them out:
			// a dock-edge or foreign Ended must not steal the pill from
			// an unrelated size flash.
			if w.hudDivider == nil || w.hudDivider.ID != d.ID || w.hudDivider.Index != d.Index || w.hudDivider.Region != d.Region {
				return
			}
			w.clearSizeHUD()
			w.hudDivider = nil
			// Ended reports the final sizes, Cancelled the rolled-back
			// ones: refresh the text from this event's own sizes so the
			// linger never shows a stale intermediate share.
			if text, ok := dividerShareText(d); ok {
				w.hudText.Set(text)
			} else if d.Phase == core.GestureCancelled {
				w.hudText.Set("")
				w.setHUDAlpha(0, hudFadeOut, design.EaseExit)
				return
			}
			w.hudGen++
			gen := w.hudGen
			for _, stop := range w.hudStops {
				stop()
			}
			w.hudStops = append(w.hudStops[:0],
				w.scope.AfterFunc(hudLinger, func() {
					if w.hudGen == gen {
						w.setHUDAlpha(0, hudFadeOut, design.EaseExit)
					}
				}),
				w.scope.AfterFunc(hudLinger+hudFadeOut+20*time.Millisecond, func() {
					if w.hudGen == gen {
						w.hudText.Set("")
					}
				}))
			return
		}
		text, ok := dividerShareText(d)
		if !ok {
			return
		}
		w.clearSizeHUD()
		dd := d
		w.hudDivider = &dd
		w.hudGen++
		for _, stop := range w.hudStops {
			stop()
		}
		w.hudStops = w.hudStops[:0]
		w.hudText.Set(text)
		if w.hudAlpha.Get() < 1 {
			w.setHUDAlpha(1, hudFadeIn, design.EaseEnter)
		}
	})
}

// dividerShareText renders the two neighbouring panes' shares of the
// split's total ("42% · 58%") from a drag report, or false when the
// report carries no valid neighbouring pair.
func dividerShareText(d dock.DividerDrag) (string, bool) {
	if d.Index < 0 || d.Index+1 >= len(d.Sizes) {
		return "", false
	}
	var total core.Points
	for _, s := range d.Sizes {
		total += s
	}
	if total <= 0 {
		return "", false
	}
	ap := int(100*float64(d.Sizes[d.Index])/float64(total) + 0.5)
	bp := int(100*float64(d.Sizes[d.Index+1])/float64(total) + 0.5)
	return fmt.Sprintf("%d%% · %d%%", ap, bp), true
}

// setHUDAlpha fades the size pill to to over d, cancelling a fade in flight.
func (w *Workspace) setHUDAlpha(to float32, d time.Duration, e core.Curve) {
	if w.hudAnimStop != nil {
		w.hudAnimStop()
		w.hudAnimStop = nil
	}
	if w.scope.Env().ReduceMotion() {
		w.hudAlpha.Set(to)
		return
	}
	from := w.hudAlpha.Get()
	w.hudAnimStop = w.scope.Animate(d, e, func(p float64) {
		w.hudAlpha.Set(from + (to-from)*float32(p))
	})
}

// refocusActive gives the keyboard back to the active tab's focused pane,
// after a press on the folded chrome took it away.
func (w *Workspace) refocusActive() {
	if t := w.activeTab(); t != nil {
		w.focusPanel(t, t.activePanel.Get())
	}
}

// collapsedTitlebar is the folded window's top chrome: an invisible hot
// strip at the top edge reveals a title bar with the toggle, the active tab's
// title and the platform's window controls. The terminal keeps the whole window
// while it is hidden.
func (w *Workspace) collapsedTitlebar(cx *core.Scope) core.Node {
	hot := core.View{TestID: "titlebar-hot-zone", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		OnMouseEnter: func(core.MouseEvent) { w.topHover.Set(true) },
		OnMouseMove:  func(core.MouseEvent) { w.topSuppressed.Set(false) },
		// A press here belongs to the window's chrome, not the terminal
		// below: swallow it and give the key focus back to the active pane,
		// which the press just took it from. The drag still moves the
		// window, and NoFocus keeps the strip out of the keyboard's stops.
		OnPress:     func(core.PressEvent) {},
		OnPressDown: func(core.PressEvent) { w.refocusActive() }, NoFocus: true,
		Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Height: core.Pt(20),
			ZIndex: 60}}
	bar := core.Show{When: func() bool { return w.topReveal.Get() > 0 }, Then: func(cx *core.Scope) core.Node {
		name := core.Text{ContentFunc: w.windowTitle, MaxLines: 1, TestID: "window-title",
			Style:     design.TypeTabTitle.Merge(core.Style{FlexGrow: 1, AlignSelf: core.AlignCenter, TextAlign: core.TextAlignCenter}),
			StyleFunc: func() core.Style { return core.Style{Color: mutedInk(cx)} }}
		return core.View{TestID: "titlebar", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
			// Swallow presses here: without them the folded bar is transparent
			// to the terminal under it and a click there focuses that pane.
			// NoFocus keeps the bar out of the keyboard's stops, and the
			// press gives the key focus back to the active pane.
			OnPress:     func(core.PressEvent) {},
			OnPressDown: func(core.PressEvent) { w.refocusActive() }, NoFocus: true,
			StyleFunc: func() core.Style {
				// One surface runs behind the platform's own buttons, so the bar
				// and the controls read as one title bar.
				// The glass finish frosts the terminal behind the bar: the
				// window material shows through the terminal's own alpha,
				// blurred by the finish over it.
				return ui.FinOf(cx).Glass().Over(core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0),
					Height: core.Pt(collapsedTitleBarHeight), ZIndex: 70, Direction: core.Row, AlignItems: core.AlignCenter,
					Padding: core.Edges{Left: design.Space6 + desktop.TitleBar(cx).Left, Right: design.Space8},
					Opacity: core.Alpha(w.topReveal.Get()), BorderWidth: 0,
					Background: ui.Alpha(chromeSurface(cx, 0.06), 0.92)})
			},
			Children: []core.Node{w.toggleButton(cx), name}}
	}}
	return core.View{Ref: w.titlebarRef, Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
		ZIndex: 60, PointerEvents: core.PointerEventsBoxNone}, Children: []core.Node{hot, bar}}
}

// node renders one tab's split tree: its dock area with the global tab bar
// doing the tab switching, so each group's own tab bar is hidden.
func (t *Tab) node(cx *core.Scope, w *Workspace, c config.Config) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		// The dock's panel holders are built once, so reading the desktop
		// primary-paste preference here rebuilds the panels when it changes.
		_ = cx.Env().PrimaryPaste()
		split := t.count.Get() > 1
		area := dock.Area{
			Ref:            t.area,
			Layout:         t.layout.Get,
			OnLayoutChange: t.layout.Set,
			OnDividerDrag:  func(d dock.DividerDrag) { w.onDividerDrag(d) },
			Panels:         t.panels,
			Style:          core.Style{FlexGrow: 1},
			ContentStyle:   core.Style{FlexGrow: 1},
			GroupStyleFunc: func() core.Style {
				return core.Style{Direction: core.Row, FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0)}
			},
			// The window's tab bar switches tabs; a group's own bar would repeat
			// them per split, so it takes no room and shows nothing.
			TabBarStyleFunc: func() core.Style { return core.Style{Display: core.DisplayNone} },
			// The panes are cards on one background: the gap between them is
			// the divider, so at rest the handle's 2pt line is invisible
			// and only the pointer's state lights it. The line is drawn on
			// a Canvas at an exact logical width so fractional display
			// scaling cannot alternate its thickness through layout
			// rounding. The dock reports each handle's own state, so
			// dragging stays lit after the pointer leaves the 3pt band and
			// never lights a sibling; only opacity changes, never the
			// thickness. The transition rides every state, so leaving a
			// state animates too, and it is zero under reduced motion.
			HandleStyleOf: func(h dock.Handle) core.Style {
				if !split {
					return core.Style{}
				}
				opacity := float32(0)
				switch h.State {
				case base.HandleHovered:
					opacity = 0.55
				case base.HandlePressed, base.HandleDragging:
					opacity = 1
				}
				return core.Style{Background: core.Transparent, Opacity: core.Alpha(opacity),
					Transition: design.AppFade(cx, design.MotionFast)}
			},
			RenderHandle: func(_ *core.Scope, h dock.Handle) core.Node {
				thickness := float32(design.ResizeLine)
				inset := core.Pt(-design.ResizeLine)
				if h.Axis == base.Horizontal {
					return core.Canvas{
						Style: core.Style{Position: core.Absolute, Left: inset, Right: inset, Top: core.Pt(0), Bottom: core.Pt(0),
							PointerEvents: core.PointerEventsNone},
						ElementsHidden: true,
						Draw: func(d *core.Drawing, size core.Size) {
							d.SetFillColor(core.ColorAccent).FillRect((float32(size.Width)-thickness)/2, 0, thickness, float32(size.Height))
						},
					}
				}
				return core.Canvas{
					Style: core.Style{Position: core.Absolute, Top: inset, Bottom: inset, Left: core.Pt(0), Right: core.Pt(0),
						PointerEvents: core.PointerEventsNone},
					ElementsHidden: true,
					Draw: func(d *core.Drawing, size core.Size) {
						d.SetFillColor(core.ColorAccent).FillRect(0, (float32(size.Height)-thickness)/2, float32(size.Width), thickness)
					},
				}
			},
			// The card's fill and rim, only once there is a split: a single pane
			// fills the window.
			DockStyleFunc: func() core.Style { return core.Style{FlexGrow: 1} },
			RenderPanel:   func(cx *core.Scope, key string) core.Node { return w.panel(cx, t, key, c, split) },
			OnPanelActiveChange: func(key string, active bool) {
				if active {
					t.activePanel.Set(key)
				}
			},
			OnPanelRemove: func(key string) {
				// A panel the dock dropped (a drag to nowhere, say): forget it,
				// and close its tab when it was the last.
				cx.Post(func() { w.panelGone(t, key) })
			},
		}
		if !split {
			return area
		}
		// Pull the whole dock back by splitWrapperShift: the dock insets
		// split content by dockSplitInset of its own, and the cards must
		// land one shared spacing (tabBarPadding) from the window edge,
		// as they are from each other. The overflow is clipped by the
		// terminal area.
		return core.View{Style: core.Style{FlexGrow: 1, Margin: core.All(-splitWrapperShift)}, Children: []core.Node{area}}
	})
}

// terminalPadding is the room around the terminal grid inside its view; the
// window-corner border uses the same inset so the gap to the rounded window
// contour matches the terminal's own padding.
const terminalPadding core.Points = 2

// terminalCornerSpec describes which corners of a pane get the rounded
// border treatment and their radii. A split card has its own 8pt card corners
// on all four corners; a single pane uses the window radius on the corners it
// owns, leaving corners against the sidebar square.
type terminalCornerSpec struct {
	rounded bool
	all     bool
	outerR  core.Points
	innerR  core.Points
}

func (w *Workspace) terminalCorners(cx *core.Scope, split bool) terminalCornerSpec {
	if split {
		return terminalCornerSpec{rounded: true, all: true, outerR: design.RadiusControl,
			innerR: max(design.RadiusControl-terminalPadding, 0)}
	}
	if desktop.FullScreen(cx) || w.fullscreenActive.Get() || desktop.Maximized(cx) {
		return terminalCornerSpec{}
	}
	return terminalCornerSpec{rounded: true, all: !w.sidebarOccupiesLayout(),
		outerR: design.RadiusWindowFallback,
		innerR: max(design.RadiusWindowFallback-terminalPadding, 0)}
}

func (w *Workspace) sidebarOccupiesLayout() bool {
	switch w.barMode.Get() {
	case sidebarFullscreenReveal:
		return true
	case sidebarRest:
		return w.reveal.Get() > 0
	default:
		return false
	}
}

// terminalOuterClip is the single pane's outer rounded shape on window
// corners; split cards keep their own CornerRadius clip.
func (w *Workspace) terminalOuterClip(cx *core.Scope) *core.ClipInset {
	spec := w.terminalCorners(cx, false)
	if !spec.rounded {
		return nil
	}
	radii := core.Corners{TopRight: spec.outerR, BottomRight: spec.outerR}
	if spec.all {
		radii.TopLeft, radii.BottomLeft = spec.outerR, spec.outerR
	}
	return &core.ClipInset{Radii: radii}
}

// terminalInnerClip is the content shape inside the border-like terminal
// background: inset by the terminal padding with concentric inner corners.
func (w *Workspace) terminalInnerClip(cx *core.Scope, split bool) *core.ClipInset {
	spec := w.terminalCorners(cx, split)
	if !spec.rounded {
		return nil
	}
	inset := core.Pt(terminalPadding)
	radii := core.Corners{TopRight: spec.innerR, BottomRight: spec.innerR}
	clip := core.ClipInset{Top: inset, Right: inset, Bottom: inset, Radii: radii}
	if spec.all {
		clip.Left = inset
		clip.Radii.TopLeft, clip.Radii.BottomLeft = spec.innerR, spec.innerR
	}
	return &clip
}

// terminalBackground is the current terminal theme's background, tinted with
// the window material like the terminal view itself.
func (w *Workspace) terminalBackground(cx *core.Scope) core.Color {
	light, dark := w.app.paletteSet().themes(cx)
	if cx.Env().Dark() {
		if dark != nil {
			return dark.Background
		}
		return terminal.DarkTheme().Background
	}
	if light != nil {
		return light.Background
	}
	return terminal.LightTheme().Background
}

// terminalBorder paints the terminal background in the band between the
// rounded outer contour and the inset content shape, like a rounded box's
// border. It lays out over the whole pane without moving the terminal.
func (w *Workspace) terminalBorder(key string, split bool) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		spec := w.terminalCorners(cx, split)
		if !spec.rounded {
			return core.View{Style: core.Style{Display: core.DisplayNone}}
		}
		bg := w.terminalBackground(cx)
		return core.Canvas{
			TestID: "terminal-border-" + key, ElementsHidden: true,
			Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
				PointerEvents: core.PointerEventsNone},
			Draw: func(d *core.Drawing, size core.Size) {
				width, height := float32(size.Width), float32(size.Height)
				outerR := float32(spec.outerR)
				innerR := float32(spec.innerR)
				inset := float32(terminalPadding)
				var outerTL, outerBL float32
				var innerLeft, innerTL, innerBL float32
				if spec.all {
					outerTL, outerBL = outerR, outerR
					innerLeft = inset
					innerTL, innerBL = innerR, innerR
				}
				d.SetFillColor(bg)
				d.BeginPath()
				d.RoundRectCorners(0, 0, width, height, outerTL, outerR, outerR, outerBL)
				d.RoundRectCorners(innerLeft, inset, width-innerLeft-inset, height-2*inset,
					innerTL, innerR, innerR, innerBL)
				d.FillEvenOdd()
			},
		}
	})
}

// panel renders one terminal, dimmed when it is not its tab's focused panel
// and the tab is split, or the error placeholder when it failed. A single
// pane fills its tab; a split gives each pane the card look.
func (w *Workspace) panel(cx *core.Scope, t *Tab, key string, c config.Config, split bool) core.Node {
	ts, ok := w.app.Terminal(key)
	if !ok {
		return core.View{Style: core.Style{FlexGrow: 1}}
	}
	// A restart replaces the terminal behind the same panel: read its
	// generation so the view renders again.
	ts.Gen()
	if msg := ts.Err(); msg != "" {
		return w.errorPanel(cx, key, msg)
	}
	fade := t.fades[key]
	if fade == nil {
		fade = core.NewSignal(cx, float32(0))
		if cx.Env().ReduceMotion() {
			fade.Set(1)
		} else {
			// On the workspace scope, not this build's: a rebuild that
			// discards the build scope within the same frame (the theme
			// flipping at startup, say) would drop a Post queued on it,
			// leaving the pane invisible forever. The workspace scope
			// itself is never discarded while the window lives.
			w.scope.Post(func() { fade.Set(1) })
		}
		t.fades[key] = fade
	}
	style := func() core.Style {
		dim := unfocusedOpacity
		bg := cx.Palette().Background
		if !split && desktop.ShowsMaterial(cx) {
			// A single pane fills with the terminal's own alpha, so the
			// material shows behind it. Split cards stay opaque; the gaps
			// around them carry the material.
			bg = core.Transparent
		}
		if !split {
			return core.Style{FlexGrow: 1, Overflow: core.Hidden, Background: bg, ClipPath: w.terminalOuterClip(cx),
				Opacity: core.Alpha(fade.Get()), Transition: design.AppFade(cx, paneFade)}
		}
		o := float32(dim)
		if t.activePanel.Get() == key && w.active.Get() == t.key {
			o = 1
		}
		o *= fade.Get()
		// No rim: the dimming alone marks the unfocused panes, and the
		// margin gap sets the cards apart.
		return core.Style{FlexGrow: 1, Opacity: core.Alpha(o), Margin: core.All(splitCardMargin), CornerRadius: design.RadiusControl,
			Overflow: core.Hidden, Background: bg, Transition: design.AppFade(cx, paneFade)}
	}
	ref := t.refs[key]
	middleClick := terminal.MiddleClickIgnore
	if cx.Env().PrimaryPaste() {
		middleClick = terminal.MiddleClickPasteFromSelection
	}
	termView := uiterminal.View{Terminal: ts.Term(), TestID: "terminal-" + key, AutoFocus: t.activePanel.Get() == key && w.active.Get() == t.key,
		Ref: ref, LabelFunc: func() string { return w.tabTitle(t) },
		// A click gives a pane the keyboard without always making it the
		// group's displayed tab: the focus itself says which pane is active,
		// so the others dim.
		OnFocus:            func() { t.activePanel.Set(key) },
		AllowClipboardRead: c.Terminal.ClipboardRead, AllowClipboardWrite: true,
		// Selections copy to the primary selection where the platform has
		// one; middle click follows the desktop preference, while
		// Shift+Insert always pastes it.
		CopyOnSelect:      terminal.CopyOnSelectPrimary,
		MiddleClickAction: middleClick,
		Keybinds:          []terminal.Keybind{{Key: "shift+insert", Action: terminal.PasteFromSelection}},
		// The app's shortcuts pass the terminal's own bindings, so they
		// still work while its input has the focus.
		PassKeys: appPassKeys,
		// The app's context menu supplies the terminal's editing items too.
		RightClickAction: terminal.RightClickIgnore,
		Font:             core.Font{Family: c.Font.Family, Size: core.Points(c.Font.Size)},
		// Two points around the grid, Ghostty's default padding. (NSGo's
		// zero would fall back to its own 6/4 default instead.)
		Padding: terminal.Padding{X: terminalPadding, Y: terminalPadding},
		Style:   core.Style{FlexGrow: 1},
	}
	termView.Theme, termView.DarkTheme = w.app.paletteSet().themes(cx)
	item := func(id string, label i18n.Msg, icon func() *core.SVG, disabled func() bool, fn func()) core.Node {
		return ui.MenuItem{Text: i18n.T(cx, label), Icon: icon, TestID: id + "-menu-" + key,
			Disabled: disabled, OnSelect: fn}
	}
	splitButton := func(id string, place core.Placement, label i18n.Msg, icon func() *core.SVG) core.Node {
		return ui.IconButton{Icon: icon, Label: i18n.T(cx, label), TestID: "split-" + id + "-menu-" + key,
			Size: shellButtonSize, IconSize: shellIconSize, Tint: func() core.Color { return cx.Palette().Text },
			OnPress: func() {
				w.menuOpen.Set("")
				w.app.splitPaneAt(cx, w, t, key, place)
			}}
	}
	// The four split buttons sit edge to edge, like the tab bar's own:
	// with 32pt buttons any gap reads as a hole between the glyphs.
	splitRow := core.View{Style: core.Style{Direction: core.Row,
		JustifyContent: core.JustifyStart, Padding: core.Symmetric(design.Space2, design.Space4)}, Children: []core.Node{
		splitButton("left", core.PlaceLeft, i18n.SplitLeft, lucide.PanelLeft),
		splitButton("up", core.PlaceTop, i18n.SplitUp, lucide.PanelTop),
		splitButton("down", core.PlaceBottom, i18n.SplitDown, lucide.PanelBottom),
		splitButton("right", core.PlaceRight, i18n.SplitRight, lucide.PanelRight),
	}}
	menu := base.ContextMenu{Trigger: termView, TestID: "terminal-clip-" + key,
		StyleFunc: func() core.Style {
			s := core.Style{FlexGrow: 1}
			if clip := w.terminalInnerClip(cx, split); clip != nil {
				s.ClipPath = clip
			}
			return s
		},
		Open: func() bool { return w.menuOpen.Get() == key },
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				w.menuOpen.Set(key)
			} else if w.menuOpen.Get() == key {
				w.menuOpen.Set("")
			}
		},
		PopupStyleFunc: func() core.Style {
			return ui.FinOf(cx).Menu().Over(core.Style{Padding: core.All(design.Space4),
				CornerRadius: design.RadiusOverlay, BorderWidth: 1, Color: ui.ColorsOf(cx).Text()})
		},
		Children: []core.Node{
			splitRow,
			ui.MenuSeparator{},
			item("copy", i18n.Copy, lucide.Copy, func() bool { return ref == nil || !ref.Selected() }, func() { ref.Copy() }),
			item("paste", i18n.Paste, lucide.ClipboardPaste, func() bool { return ref == nil }, func() { ref.Paste() }),
			item("select-all", i18n.SelectAll, lucide.CheckCheck, func() bool { return ref == nil }, func() { ref.SelectAll() }),
			item("clear", i18n.Clear, lucide.Eraser, func() bool { return ref == nil }, func() { ref.Perform(terminal.ClearScreen, 0) }),
		}}
	return core.View{TestID: "pane-" + key, StyleFunc: style,
		// Files dropped from a file manager land here: insert their
		// paths at the cursor as a paste (bracketed when the program
		// asked for it), the way Ghostty and xterm do — shells and
		// coding agents then see the paths as typed input.
		OnFileDrop: func(uris []string) {
			term := ts.Term()
			if term == nil {
				return
			}
			var paths []string
			for _, u := range uris {
				if p, ok := dropFilePath(u); ok {
					paths = append(paths, shellQuotePath(p))
				}
			}
			if len(paths) > 0 {
				term.Paste(strings.Join(paths, " "))
			}
		}, Children: paneChildren(w, key, split, menu)}
}

// paneChildren draws the border-like terminal background over the pane's
// outer band; split cards paint it within their own card shape, leaving the
// gaps between cards showing the window background/material.
func paneChildren(w *Workspace, key string, split bool, menu core.Node) []core.Node {
	return []core.Node{menu, w.terminalBorder(key, split)}
}

// errorPanel is a terminal that failed to start: its error and a button to
// try again.
func (w *Workspace) errorPanel(cx *core.Scope, key, msg string) core.Node {
	colors := cx.Palette()
	fade := core.NewSignal(cx, float32(0))
	if cx.Env().ReduceMotion() {
		fade.Set(1)
	} else {
		w.scope.Post(func() { fade.Set(1) })
	}
	button := func(id, label string, fn func()) core.Node {
		return base.Button{TestID: id + "-" + key, Label: label, OnPress: func(core.PressEvent) { fn() },
			Style: core.Style{MinHeight: core.Pt(30), Padding: core.Symmetric(5, design.Space12), CornerRadius: design.RadiusControl,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Background: colors.SurfacePressed,
				Hover: &core.Style{Background: colors.SurfaceHover}},
			Children: []core.Node{core.Text{Content: label, Style: core.Style{FontSize: ui.TypeBody.FontSize}, StyleFunc: func() core.Style {
				return core.Style{Color: colors.Text}
			}}}}
	}
	return core.View{TestID: "terminal-error-" + key, StyleFunc: func() core.Style {
		return core.Style{FlexGrow: 1, Direction: core.Column, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
			Opacity: core.Alpha(fade.Get()), Transition: design.AppFade(cx, panelFade),
			Gap: design.Space12, Padding: core.All(design.Space24), Background: colors.Background}
	}, Children: []core.Node{
		core.Text{Content: i18n.T(cx, i18n.StartupFailed), Style: design.TypeErrorTitle,
			StyleFunc: func() core.Style { return core.Style{Color: colors.Text} }},
		core.Text{Content: msg, MaxLines: 8, Style: core.Style{FontSize: ui.TypeBody.FontSize, MaxWidth: core.Pt(560)},
			StyleFunc: func() core.Style { return core.Style{Color: mutedInk(cx)} }},
		core.View{Style: core.Style{Direction: core.Row, Gap: design.Space8, AlignItems: core.AlignCenter}, Children: []core.Node{
			button("restart-terminal", i18n.T(cx, i18n.Restart), func() { w.app.restartPanel(key) }),
		}},
	}}
}

// appPassKeys are the single strokes the terminal leaves to the app while
// its input has the focus: the window's shortcuts, or the terminal's own
// bindings would take them first. They use core's key names, with mod as
// NSGo's platform modifier (Ctrl on Linux and Windows, Command on Apple
// platforms).
var appPassKeys = []string{
	"mod+shift+t", "mod+shift+w", "mod+shift+b", "mod+shift+n", "mod+shift+f",
	"mod+tab", "mod+shift+tab", "mod+pageup", "mod+pagedown",
	"alt+1", "alt+2", "alt+3", "alt+4", "alt+5", "alt+6", "alt+7", "alt+8", "alt+9",
	"mod+alt+left", "mod+alt+right", "mod+alt+up", "mod+alt+down",
	"f11",
}

// Tab bar metrics: the fixed left bar's width and the padding around its
// items.
const (
	// tabBarWidth is the sidebar's default width; dragged between
	// tabBarMinWidth and tabBarMaxWidth, double-clicked back to this.
	tabRowHeight = design.TabRowHeight
	// tabListGap is part of the tab pitch, a layout metric of the tab
	// list rather than generic chrome spacing.
	tabListGap = 4
	tabPitch   = tabRowHeight + tabListGap
	// tabScrollFade spans two thirds of a tab row, past the title's centre,
	// so the list's vertical edge fade reads clearly while leaving the
	// inner third opaque.
	tabScrollFade  = tabRowHeight * 2 / 3
	tabBarWidth    = 180
	tabBarMinWidth = 140
	tabBarMaxWidth = 400
	tabBarPadding  = 6
	// resizeStripWidth is the sidebar resize strip's width; the controls
	// row keeps its part past the bar's padding clear of the hit area.
	resizeStripWidth = 8
	// The split geometry shares the sidebar's spacing (tabBarPadding)
	// end to end: cards sit that far from the window edge and that far
	// from each other, each card contributing half of the inter-card gap.
	// dockSplitInset is the dock's own inset around split content
	// (measured; the dock exposes no override), and splitWrapperShift
	// pulls the area back by the difference so the nearest card lands
	// one shared spacing from the edge:
	// dockSplitInset - splitWrapperShift + splitCardMargin == tabBarPadding.
	splitCardMargin   = tabBarPadding / 2
	dockSplitInset    = 8
	splitWrapperShift = dockSplitInset - tabBarPadding + splitCardMargin
)

// Motion mapping, step 1 (move existing constants onto the design
// tokens without changing values): sidebarSlide 220ms = MotionSlow;
// topBarSlide, hudFadeIn and paneFade 120ms = MotionFast; panelFade
// 180ms = MotionBase. Step 2 (the agreed convergence, #53):
// searchShow 160ms -> 180ms (MotionBase), searchHide 140ms -> 120ms
// (MotionFast), hudFadeOut 150ms -> 120ms (MotionFast). Behavior
// timings below are not motion and stay outside the motion tokens.
const (
	sidebarSlide = design.MotionSlow
	topBarSlide  = design.MotionFast
	searchShow   = design.MotionBase // converged: was 160ms
	searchHide   = design.MotionFast // converged: was 140ms
	hudFadeIn    = design.MotionFast
	hudFadeOut   = design.MotionFast // converged: was 150ms
	// hudLinger is how long the divider shares stay up after release.
	hudLinger = 250 * time.Millisecond
	hudDwell  = 900 * time.Millisecond
	// sizeHUDFallback finishes a size pill request if no layout arrives.
	sizeHUDFallback = 100 * time.Millisecond
	paneFade        = design.MotionFast
	panelFade       = design.MotionBase
)

// animateTabList arms the layout animation for the next commit so a tab
// joining or leaving slides its neighbours instead of jumping them. It is
// the platform's compositor-side layout animation; reduced motion skips it.
func (w *Workspace) animateTabList() {
	if w.scope.Env().ReduceMotion() {
		return
	}
	// Convergence (#53): Update 200ms -> 180ms and Delete 150ms ->
	// 120ms, onto MotionBase and MotionFast; Create was already 180ms.
	w.tabContentRef.AnimateLayout(core.LayoutAnimation{
		Create: &core.LayoutTransition{Curve: core.LayoutEaseOut, Duration: design.MotionBase},
		Update: &core.LayoutTransition{Curve: core.LayoutEaseOut, Duration: design.MotionBase},
		Delete: &core.LayoutTransition{Curve: core.LayoutEaseOut, Duration: design.MotionFast},
	})
}

// TitleBarHeight is the room the platform's window controls take at the top,
// which main.go gives nsgo.WindowTitleBar.
const TitleBarHeight core.Points = design.TitleBarHeight

// The folded bar is as tall as the platform's title bar, so the toggle and
// the platform's own buttons share one center line.
const collapsedTitleBarHeight = TitleBarHeight

// The shell's icon buttons are Control across with an Icon glyph;
// the window's own buttons use the same geometry and the text color.
const (
	shellButtonSize core.Points = design.Control
	shellIconSize   core.Points = design.Icon
)

const (
	// materialTerminalOpacity leaves the terminal's own background readable
	// while the window material tints it.
	materialTerminalOpacity float32 = 0.80
	// Unfocused panes dim to this opacity over the workspace: Ghostty's
	// unfocused-split-opacity default, where the dimming stays a clear
	// step below the focused pane without dropping its text under
	// readable contrast. A lone pane is never dimmed. Fixed: not a setting.
	unfocusedOpacity float32 = 0.7
)

// workspaceBackground is the window's base fill: an accent tint over the
// theme, or clear when the window material shows behind it.
func workspaceBackground(cx *core.Scope) core.Color {
	if desktop.ShowsMaterial(cx) {
		return core.Transparent
	}
	colors := cx.Palette()
	return opaque(colors.Background, colors.Accent, 0.06)
}

// sidebarBackground is the tab bar's own ground: the workspace tone one
// step toward the theme's ink, so the bar reads as its own surface against
// the terminal beside it (the plain workspace tone measured only ~1.08:1
// against the terminal ground, in both themes). Clear under the window
// material, like the workspace, where the terminal's own alpha separates
// the two instead.
func sidebarBackground(cx *core.Scope) core.Color {
	if desktop.ShowsMaterial(cx) {
		return core.Transparent
	}
	colors := cx.Palette()
	base := opaque(colors.Background, colors.Accent, 0.06)
	if cx.Env().Dark() {
		return opaque(base, colors.Text, 0.06)
	}
	return opaque(base, ui.Black(1), 0.04)
}

// mutedInk is secondary text on chrome grounds (the sidebar, the search
// bar's glass, an error panel). The palette's muted ink is its text at
// 55% alpha, which measures under WCAG AA on those grounds; this raises
// the alpha until it clears 4.5:1 there while staying visibly below full
// text. The alphas are solved per theme: the same alpha lands darker on
// a light ground than on a dark one.
func mutedInk(cx *core.Scope) core.Color {
	alpha := float32(0.72)
	if cx.Env().Dark() {
		alpha = 0.65
	}
	return tint(cx.Palette().Text, alpha)
}

// chromeSurface is an opaque accent-tinted surface for chrome floating over
// the terminal: the folded title bar and the find bar.
func chromeSurface(cx *core.Scope, alpha float32) core.Color {
	colors := cx.Palette()
	return opaque(colors.Background, colors.Accent, alpha)
}

// tint is c at alpha, for layers over what is behind them: the tab bar's
// fills are the accent faded, so they follow the desktop's accent.
func tint(c core.Color, alpha float32) core.Color { return core.RGBA(uint32(c)>>8, alpha) }

// opaque blends c at alpha over base and returns an opaque color: what a
// tinted layer looks like on a solid window, without seeing through it.
func opaque(base, c core.Color, alpha float32) core.Color {
	mix := func(shift uint) uint32 {
		b := float32((uint32(base) >> shift) & 0xff)
		x := float32((uint32(c) >> shift) & 0xff)
		return uint32(b*(1-alpha)+x*alpha+0.5) & 0xff
	}
	return core.Color(mix(24)<<24 | mix(16)<<16 | mix(8)<<8 | 0xff)
}

// toggleIcon is the tab bar toggle's icon and whether the bar is collapsed.
func toggleIcon(collapsed bool) func() *core.SVG {
	if collapsed {
		return lucide.PanelLeftOpen
	}
	return lucide.PanelLeftClose
}

// toggleSidebar shows or hides the tab bar. Fullscreen and sidebar
// transitions lock it, so the toggle and its shortcut ignore those states.
func (w *Workspace) toggleSidebar() {
	if w.sidebarLocked() {
		return
	}
	w.topHover.Set(false)
	w.collapsed.Update(func(b bool) bool { return !b })
}

// toggleButton shows or hides the tab bar: the button at the window's top
// left, which stays there while the bar does.
func (w *Workspace) toggleButton(cx *core.Scope) core.Node {
	label := i18n.T(cx, i18n.HideTabBar)
	if w.collapsed.Get() {
		label = i18n.T(cx, i18n.ShowTabBar)
	}
	return ui.IconButton{Icon: toggleIcon(w.collapsed.Get()), Label: label, TestID: "tab-bar-toggle",
		Size: shellButtonSize, IconSize: shellIconSize, Tint: func() core.Color { return cx.Palette().Text },
		OnPress: w.toggleSidebar}
}

// tabBar is the window's one tab bar, fixed on the left: its controls, the
// tabs, and the search button. Its blank room drags the
// window.
func (w *Workspace) tabBar(cx *core.Scope) core.Node {
	colors := cx.Palette()
	iconTint := func() core.Color { return colors.Text }

	// The bar keeps its full width inside the slot: at rest the slot is the
	// bar's width (or nothing when folded), and while sliding the slot rides
	// over the terminal and translates instead. In fullscreenReveal the slot
	// is fixed at the final width while the inner surface slides in clipped.
	tabs := core.Each(w.tabs.Get, func(t *Tab) string { return t.key },
		func(cx *core.Scope, t func() *Tab, _ func() int) core.Node { return w.tabItem(cx, t()) })
	// The content view fills at least the viewport and drags the window on
	// its blank room. It must be the nearest WindowDrag owner: the Scroll
	// itself counts as press-taking, so WindowDragOn only on the outer list
	// would be blocked by it.
	tabContent := core.View{TestID: "tab-list-content", Ref: w.tabContentRef, Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style: core.Style{Direction: core.Column, Gap: tabListGap, MinHeight: core.Pct(100),
			AlignItems: core.AlignStretch, Width: core.Pct(100)},
		Children: []core.Node{tabs}}
	tabScroll := core.Scroll{TestID: "tab-scroll", Ref: w.tabScrollRef,
		Behavior: core.ScrollBehavior{FadingEdge: core.FadingEdgeBoth(tabScrollFade)},
		OnScroll: w.tabScrollChanged,
		Style:    core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Width: core.Pct(100)},
		Children: []core.Node{tabContent}}
	// The tab list takes the height the controls and footer leave, so the
	// footer stays at the bottom; its blank room is the window's drag
	// handle, the tabs in it being controls of their own.
	tabListStyle := core.Style{MinWidth: core.Pt(0), MinHeight: core.Pt(0), FlexGrow: 1, Position: core.Relative,
		Overflow: core.Hidden, AlignItems: core.AlignStretch, Width: core.Pct(100)}
	search := ui.IconButton{Icon: lucide.Search, Label: i18n.T(cx, i18n.Search), TestID: "search-toggle", Size: shellButtonSize,
		IconSize: shellIconSize, Tint: iconTint, Selected: w.searchOpen.Get, OnPress: func() {
			if w.sidebarLocked() {
				return
			}
			w.toggleSearch()
		}}
	footer := core.View{TestID: "tab-bar-footer", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: design.Space4,
		FlexShrink: core.Shrink(0)}, Children: []core.Node{search}}

	inner := core.View{TestID: "tab-bar-inner", StyleFunc: func() core.Style {
		o, drift := sidebarInnerFade(float32(w.reveal.Get()))
		return core.Style{Opacity: core.Alpha(o), Transform: core.Transform{TranslateX: drift},
			Direction: core.Column, Gap: design.Space6, FlexGrow: 1, MinHeight: core.Pt(0)}
	}, Children: []core.Node{
		w.tabBarControls(cx),
		core.View{TestID: "tab-list", Role: core.RoleTabList, Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn,
			DropValueTypes:   []string{tabDragType},
			DropValueActions: core.DragActionMove,
			OnValueDragEnter: func(ev core.ValueDropEvent) {
				// Wayland may report the initial enter at (0,0) before motion.
				if ev.Position != (core.Point{}) {
					w.valueDragMoved(ev)
				}
			},
			OnValueDragMove:  func(ev core.ValueDropEvent) { w.valueDragMoved(ev) },
			OnValueDragLeave: func(ev core.ValueDropEvent) { w.valueDragLeft(ev) },
			OnValueDrop:      func(ev core.ValueDropEvent) { w.valueDropped(ev) },
		},
			OnLayout: func(b core.Bounds) { w.tabListSize = b.Size },
			Style:    tabListStyle, Children: []core.Node{tabScroll, w.tabDragGhostView(cx), w.tabDragIndicator(cx), w.tabDragInIndicator(cx)}},
		footer,
	}}
	barBody := core.View{StyleFunc: func() core.Style {
		mode := w.barMode.Get()
		s := core.Style{Direction: core.Column, Gap: design.Space6, FlexGrow: 1, MinHeight: core.Pt(0), Position: core.Relative, Overflow: core.Hidden, Height: core.Pct(100)}
		if mode == sidebarFullscreenReveal {
			bw := w.barWidth(cx)
			p := float32(w.reveal.Get())
			s.Width = core.Pt(bw)
			s.FlexShrink = core.Shrink(0)
			s.Background = sidebarBackground(cx)
			s.Padding = core.Edges{Left: tabBarPadding, Right: tabBarPadding, Bottom: tabBarPadding}
			s.Transform = core.Transform{TranslateX: core.Points(-float32(bw) * (1 - p))}
		}
		return s
	}, Children: []core.Node{inner}}

	bar := core.View{TestID: "tab-bar", Ref: w.sidebarRef, StyleFunc: func() core.Style {
		bw := w.barWidth(cx)
		mode := w.barMode.Get()
		if mode == sidebarFullscreenReveal {
			s := core.Style{Position: core.Relative, Width: core.Pt(bw), Height: core.Pct(100), FlexShrink: core.Shrink(0), Overflow: core.Hidden}
			if w.sidebarLocked() {
				s.PointerEvents = core.PointerEventsNone
			}
			return s
		}
		s := core.Style{Direction: core.Column, Gap: design.Space6, Background: sidebarBackground(cx),
			Padding:    core.Edges{Left: tabBarPadding, Right: tabBarPadding, Bottom: tabBarPadding},
			AlignItems: core.AlignStretch, Height: core.Pct(100), Overflow: core.Hidden}
		if w.sidebarLocked() {
			s.PointerEvents = core.PointerEventsNone
		}
		if mode == sidebarManualOverlay || mode == sidebarFullscreenHide {
			// Riding over the terminal at full size: only its position
			// moves, so nothing relayouts frame by frame.
			left := -float32(bw) * (1 - float32(w.reveal.Get()))
			s.Position = core.Absolute
			s.Left, s.Top = core.Pt(core.Points(left)), core.Pt(0)
			s.Width, s.ZIndex = core.Pt(bw), 5
			return s
		}
		s.Position = core.Relative
		s.Width = core.Pt(core.Points(float32(bw) * float32(w.reveal.Get())))
		// The bar's own padding is part of its width now: folded to nothing,
		// the padding goes with it.
		pad := core.Points(float32(tabBarPadding) * float32(w.reveal.Get()))
		s.Padding = core.Edges{Left: pad, Right: pad, Bottom: pad}
		s.FlexShrink = core.Shrink(0)
		return s
	}, Children: []core.Node{
		barBody,
		core.Show{When: func() bool { return w.barMode.Get() != sidebarFullscreenReveal },
			Then: func(cx *core.Scope) core.Node { return w.barResizeHandle(cx) }},
	}}
	return bar
}

// tabBarControls is the active tab's title between the platform's window
// controls and xTTY's own toggle and new-tab buttons. The left inset follows
// the window controls' width, so a desktop that puts all three on the left
// does not squeeze the title and buttons together.
func (w *Workspace) tabBarControls(cx *core.Scope) core.Node {
	// The toggle and new-tab buttons sit edge to edge: with 32pt buttons
	// and 16pt glyphs any gap reads as a hole between the glyphs.
	const buttonGap = 0
	left := float32(desktop.TitleBar(cx).Left)
	name := core.Text{Content: "xTTY", MaxLines: 1, TestID: "app-name",
		Style:     design.TypeWindowTitle.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), TextAlign: core.TextAlignCenter}),
		StyleFunc: func() core.Style { return core.Style{Color: cx.Palette().Text} }}
	plus := ui.IconButton{Icon: lucide.Plus, Label: i18n.T(cx, i18n.NewTab), TestID: "new-tab", Size: shellButtonSize, IconSize: shellIconSize,
		Tint: func() core.Color { return cx.Palette().Text }, OnPress: func() {
			if w.sidebarLocked() {
				return
			}
			w.app.newTabAfterActive(w)
		}}
	return core.View{TestID: "tab-bar-controls", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter,
		Height: core.Pt(TitleBarHeight), Gap: 0, FlexShrink: core.Shrink(0), Width: core.Pct(100)},
		StyleFunc: func() core.Style {
			// Keep the buttons clear of the full-height resize strip at the
			// sidebar's right edge; the reveal has no strip to clear.
			if w.barMode.Get() == sidebarFullscreenReveal {
				return core.Style{}
			}
			return core.Style{Padding: core.Edges{Right: resizeStripWidth - tabBarPadding}}
		},
		Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(core.Points(left)), FlexShrink: core.Shrink(0)}},
			name,
			core.View{Style: core.Style{Direction: core.Row, Gap: buttonGap, FlexShrink: core.Shrink(0)}, Children: []core.Node{
				w.toggleButton(cx), plus}},
		}}
}

// sidebarInnerFade is the sliding contents' fade and lag at slide
// fraction frac (0 folded, 1 open): opacity runs ahead of the motion
// (full by frac 0.8), drift trails up to 20pt behind.
func sidebarInnerFade(frac float32) (float32, core.Points) {
	o := frac * 1.25
	if o > 1 {
		o = 1
	}
	return o, core.Points(-20 * (1 - frac))
}

// barWidth is the sidebar's width: the chosen width, plus the title bar's
// left inset when the desktop puts the window controls on the left, whose
// room the controls row shares.
func (w *Workspace) barWidth(cx *core.Scope) core.Points {
	bw := w.barWidthSig.Get()
	if left := float32(desktop.TitleBar(cx).Left); left > 0 {
		return core.Points(left) + bw
	}
	return bw
}

// clampBarWidth keeps a chosen sidebar width between its smallest usable
// and largest sane values.
func clampBarWidth(v core.Points) core.Points {
	return max(core.Points(tabBarMinWidth), min(core.Points(tabBarMaxWidth), v))
}

// setBarWidth chooses this window's sidebar width, clamped. It is
// persisted when the window is disposed (see NewWorkspace's Cleanup),
// so the last window to close wins, not the last drag to settle.
func (w *Workspace) setBarWidth(width core.Points) {
	w.barWidthSig.Set(clampBarWidth(width))
}

// barResizeHandle is the sidebar's right-edge drag strip: dragging it
// resizes the bar live (the root view tracks the pointer), and a double
// click puts the default width back. It spans the sidebar's full height;
// the controls row reserves the strip's overlap on the right so the
// new-tab button never sits under the hit area.
func (w *Workspace) barResizeHandle(cx *core.Scope) core.Node {
	line := core.Canvas{TestID: "tab-bar-resize-line", ElementsHidden: true,
		Draw: func(d *core.Drawing, size core.Size) {
			thickness := float32(design.ResizeLine)
			d.SetFillColor(core.ColorAccent).FillRect(float32(size.Width)-thickness, 0, thickness, float32(size.Height))
		},
		StyleFunc: func() core.Style {
			hover := w.barHandleHover.Get()
			dragging := w.barDragging.Get()
			opacity := float32(0)
			switch {
			case dragging:
				opacity = 1
			case hover:
				opacity = 0.55
			}
			return core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0),
				PointerEvents: core.PointerEventsNone, Opacity: core.Alpha(opacity),
				Transition: design.AppFade(cx, design.MotionFast)}
		}}
	return core.View{TestID: "tab-bar-resize", Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff},
		Style:        core.Style{Position: core.Absolute, Right: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(resizeStripWidth), ZIndex: 10, Cursor: core.CursorColResize},
		OnMouseEnter: func(core.MouseEvent) { w.barHandleHover.Set(true) },
		OnMouseLeave: func(core.MouseEvent) { w.barHandleHover.Set(false) },
		OnMouseDown: func(ev core.MouseButtonEvent) {
			if ev.Button != core.MouseButtonLeft {
				return
			}
			if w.sidebarLocked() {
				return
			}
			w.clearSizeHUD()
			if ev.Clicks >= 2 {
				w.barDragging.Set(false)
				w.setBarWidth(core.Points(tabBarWidth))
				return
			}
			if w.reveal.Get() != 1 {
				return
			}
			w.barDragging.Set(true)
			w.barDragX = ev.PagePosition.X
			w.barDragStart = w.barWidthSig.Get()
		},
		OnMouseUp: func(ev core.MouseButtonEvent) {
			if ev.Button != core.MouseButtonLeft {
				return
			}
			if w.barDragging.GetUntracked() {
				w.barDragging.Set(false)
			}
		},
		Children: []core.Node{line}}
}

// tabDragThreshold is how far a tab press must travel before it counts
// as a drag rather than a click.
const tabDragThreshold core.Points = 6

// Drag auto-scroll: near either edge a 16ms tick moves the list from min to
// max points per tick as the pointer nears the edge.
const (
	tabDragScrollTick             = 16 * time.Millisecond
	tabDragScrollZone core.Points = 24
	tabDragScrollMin  core.Points = 4
	tabDragScrollMax  core.Points = 12
)

// tabDragType is the payload type of a cross-window tab drag.
const tabDragType = config.AppID + ".tab"

// snapshotDragStart records the press geometry and the tab a desktop drag
// would carry. The press becomes a drag only once it passes
// tabDragThreshold; a shorter release clears the snapshot as a click.
// Presses on the close button (rightmost 32pt), double clicks and presses
// while the bar slides never snapshot. A lone tab can still be dragged out
// (Firefox semantics), closing its source window when it lands elsewhere.
func (w *Workspace) snapshotDragStart(t *Tab, ev core.MouseButtonEvent) {
	if ev.Button != core.MouseButtonLeft || ev.Clicks != 1 {
		return
	}
	if w.dragActive {
		return
	}
	if w.dragTab != nil {
		w.clearTabDrag()
	}
	if w.barMode.Get() != sidebarRest || w.sidebarLocked() {
		return
	}
	tabs := w.tabs.Get()
	idx := -1
	for i, x := range tabs {
		if x == t {
			idx = i
		}
	}
	if idx < 0 {
		return
	}
	b, ok := w.tabBounds[t.key]
	if ok && ev.Position.X >= b.Size.Width-32 {
		return
	}
	w.dragTab = t
	w.dragStart = ev.PagePosition
	w.dragDown = ev.Position
	if ok {
		w.dragGrabY = b.Origin.Y + ev.Position.Y
	} else {
		w.dragGrabY = core.Points(idx)*tabPitch + ev.Position.Y
	}
	// Fill every row's bounds from its layout when built, else from the
	// fixed row pitch: lazy Each placeholders far from the viewport have no
	// layout to report, yet drag slots and the indicator still need them.
	w.dragBounds = make(map[string]core.Bounds, len(tabs))
	for i, x := range tabs {
		if bb, ok := w.tabBounds[x.key]; ok {
			w.dragBounds[x.key] = bb
			continue
		}
		w.dragBounds[x.key] = core.Bounds{
			Origin: core.Point{Y: core.Points(i) * tabPitch},
			Size:   core.Size{Width: w.tabListSize.Width, Height: tabRowHeight},
		}
	}
	w.dragOthers = nil
	for _, x := range tabs {
		if x != t {
			w.dragOthers = append(w.dragOthers, x)
		}
	}
}

// tabDragMove advances a press that may become a drag. Past the threshold
// it starts the explicit desktop drag session (once); the session owns
// completion from then on.
func (w *Workspace) tabDragMove(cx *core.Scope, p core.Point) {
	if w.dragTab == nil || w.dragActive {
		return
	}
	dx, dy := p.X-w.dragStart.X, p.Y-w.dragStart.Y
	if dx*dx+dy*dy < tabDragThreshold*tabDragThreshold {
		return
	}
	if w.tab(w.dragTab.key) != w.dragTab {
		w.clearTabDrag()
		return
	}
	w.startTabDrag(cx, dy)
}

// setTabDragOffset moves the source row's ghost and insertion indicator.
func (w *Workspace) setTabDragOffset(tab *Tab, dy core.Points) {
	w.dragKey.Set(tab.key)
	w.dragDY.Set(dy)
	w.dragSlot.Set(w.tabDragSlot(dy))
}

// startTabDrag opens the desktop drag session for dragTab. OnEnd owns the
// single completion callback, even if the source tab or window disappears
// during the drop.
func (w *Workspace) startTabDrag(cx *core.Scope, dy core.Points) {
	tab := w.dragTab
	if tab == nil || w.dragActive {
		return
	}
	w.dragActive = true
	w.dragSeq++
	token := w.dragSeq
	w.setTabDragOffset(tab, dy)
	sess, err := desktop.StartDrag(cx, desktop.DragOptions{
		Type:    tabDragType,
		Data:    []byte(tab.key),
		Value:   tabDragPayload{tab: tab, from: w, grab: w.dragDown},
		Actions: desktop.DragActionMove,
		OnEnd: func(res desktop.DragResult) {
			w.finishTabDrag(tab, token, res)
		},
	})
	if err != nil {
		w.clearTabDrag()
		return
	}
	if w.dragSeq != token {
		return // ended synchronously during StartDrag
	}
	w.dragSess = sess
}

// finishTabDrag is the desktop drag session's OnEnd. It cleans up every
// window's ghost/claim and, when the drag ended where no target accepted
// it (not a user cancel), detaches the tab into a new window. The token
// rejects a stale callback from a cancelled session after a newer drag
// started on the same tab.
func (w *Workspace) finishTabDrag(tab *Tab, token uint64, res desktop.DragResult) {
	if w.dragTab != tab || w.dragSeq != token {
		return
	}
	w.clearTabDrag()
	live := w.app.tabLive(w, tab)
	if res.Reason == desktop.DragEndNoTarget {
		if live {
			w.app.detachTabToNewWindow(tab, w)
		}
		return
	}
	// A cross-window drop already moved the tab and focused the target;
	// refocusing the active terminal here would steal focus back.
	if live {
		w.refocusActive()
	}
}

// clearDragHover drops this window's cross-window claim and ghost.
func (w *Workspace) clearDragHover() {
	w.stopDragScrollTimer()
	w.dragHover, w.dragHoverMine, w.dragHoverY = false, false, 0
	if w.dragInSlot.Get() != -1 {
		w.dragInSlot.Set(-1)
	}
	if w.dragGhost.Get() != nil {
		w.dragGhost.Set(nil)
	}
}

// forgetTabDrag drops a closed tab from the drag snapshot: if it is the
// dragged tab the whole drag aborts, otherwise its sibling geometry is
// removed so slot math does not count a tab that no longer exists.
func (w *Workspace) forgetTabDrag(t *Tab) {
	if w.dragTab == t {
		w.abortTabDrag()
		return
	}
	delete(w.dragBounds, t.key)
	if len(w.dragOthers) == 0 {
		return
	}
	others := w.dragOthers[:0]
	for _, x := range w.dragOthers {
		if x != t {
			others = append(others, x)
		}
	}
	w.dragOthers = others
	if w.dragActive {
		w.dragSlot.Set(w.tabDragSlot(w.dragDY.Get()))
	}
}

// tabContentHeight is the logical height of count tab rows, independent of
// which rows Each has built near the viewport.
func tabContentHeight(count int) core.Points {
	if count <= 0 {
		return 0
	}
	return core.Points(count)*tabPitch - tabListGap
}

// tabSlotAtContentY counts the tab row centres above content-local y.
func tabSlotAtContentY(y core.Points, count int) int {
	slot := 0
	for i := range count {
		if core.Points(i)*tabPitch+tabRowHeight/2 < y {
			slot++
		} else {
			break
		}
	}
	return slot
}

// tabSlotTop is the insertion line's content-local top for full-list slot,
// centered in the 4pt gap above the row at that slot (or below the last row).
func tabSlotTop(slot, count int) core.Points {
	if count <= 0 {
		return 0
	}
	slot = min(max(slot, 0), count)
	return max(core.Points(slot)*tabPitch-3, 0)
}

// tabRevealOffset returns the nearest scroll offset that shows row index of
// count whole in a viewport, clamped to the scrollable range.
func tabRevealOffset(index, count int, offset, viewport core.Points) core.Points {
	if index < 0 || index >= count || viewport <= 0 {
		return offset
	}
	top := core.Points(index) * tabPitch
	bottom := top + tabRowHeight
	to := offset
	if top < offset {
		to = top
	} else if bottom > offset+viewport {
		to = bottom - viewport
	}
	return min(max(to, 0), max(tabContentHeight(count)-viewport, 0))
}

// tabScrollChanged records a fresh scroll offset. Stale reports still carry
// the pre-command offset before an app-requested scroll lands, so they must
// not regress tabScrollY.
func (w *Workspace) tabScrollChanged(e core.ScrollEvent) {
	if e.Stale {
		return
	}
	w.tabScrollY.Set(e.Offset.Y)
	if w.dragHover {
		w.syncDragAfterScroll()
	}
}

// revealTab scrolls key's row into the tab viewport if it is active and
// not already visible. It works from the fixed row pitch so unbuilt lazy
// rows can still be revealed.
func (w *Workspace) revealTab(key string) {
	if w.active.Get() != key || w.tabListSize.Height <= 0 {
		return
	}
	tabs := w.tabs.Get()
	idx := -1
	for i, t := range tabs {
		if t.key == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	from := w.tabScrollY.Get()
	to := tabRevealOffset(idx, len(tabs), from, w.tabListSize.Height)
	if to == from {
		return
	}
	animated := !w.scope.Env().ReduceMotion()
	w.tabScrollRef.ScrollTo(core.Point{Y: to}, animated)
	// Keep the logical offset in step with the request; fresh reports
	// confirm it once the platform applies it.
	w.tabScrollY.Set(to)
}

// clearTabDrag forgets the press snapshot and clears every window's
// cross-window hover claim/ghost. It is idempotent and safe on a disposed
// source window.
func (w *Workspace) clearTabDrag() {
	w.stopDragScrollTimer()
	w.dragHover, w.dragHoverMine, w.dragHoverY = false, false, 0
	w.dragSeq++
	w.dragTab = nil
	w.dragActive = false
	w.dragSess = nil
	w.dragBounds = nil
	w.dragOthers = nil
	if !w.scope.Disposed() {
		w.dragKey.Set("")
		w.dragDY.Set(0)
		w.dragSlot.Set(0)
	}
	w.app.clearDragTargets()
}

// tabDragSlot is the insertion index among the non-dragged tabs for a
// pointer that has travelled dy from the dragged row's start: other
// rows whose centre the dragged row's centre has passed count before it.
func (w *Workspace) tabDragSlot(dy core.Points) int {
	if w.dragTab == nil {
		return 0
	}
	b, ok := w.dragBounds[w.dragTab.key]
	if !ok {
		return 0
	}
	centre := b.Origin.Y + b.Size.Height/2 + dy
	slot := 0
	for _, x := range w.dragOthers {
		ob, ok := w.dragBounds[x.key]
		if !ok {
			continue
		}
		if ob.Origin.Y+ob.Size.Height/2 < centre {
			slot++
		}
	}
	return slot
}

// slotAtContentY is the insertion index among this window's tabs for a
// pointer at scroll-content Y: rows whose centre is above it count before it.
func (w *Workspace) slotAtContentY(y core.Points) int {
	return tabSlotAtContentY(y, len(w.tabs.Get()))
}

// tabDragScrollSpeed is how far one auto-scroll tick moves the list with the
// pointer at viewport-local pointerY: zero outside the edge bands, ramping
// from min at their inner edge to max at the viewport edge.
func tabDragScrollSpeed(pointerY, height core.Points) core.Points {
	if height <= 0 {
		return 0
	}
	// Keep the top and bottom bands from overlapping on a tiny viewport.
	inner := min(tabDragScrollZone, height/4)
	if inner <= 0 {
		return 0
	}
	ramp := func(past core.Points) core.Points {
		t := min(max(past/inner, 0), 1)
		return tabDragScrollMin + t*(tabDragScrollMax-tabDragScrollMin)
	}
	switch {
	case pointerY < inner:
		return -ramp(inner - pointerY)
	case pointerY > height-inner:
		return ramp(pointerY - (height - inner))
	}
	return 0
}

// armDragScroll starts the single auto-scroll timer on the workspace scope
// when the pointer is in an edge band and none is armed.
func (w *Workspace) armDragScroll() {
	if w.dragScrollStop != nil || !w.dragHover {
		return
	}
	if tabDragScrollSpeed(w.dragHoverY, w.tabListSize.Height) == 0 {
		return
	}
	w.scope.Run(func() {
		w.dragScrollStop = w.scope.AfterFunc(tabDragScrollTick, w.dragScrollTick)
	})
}

// stopDragScrollTimer cancels the auto-scroll timer without touching the
// pointer-hover state that OnScroll syncing still needs.
func (w *Workspace) stopDragScrollTimer() {
	if w.dragScrollStop != nil {
		w.dragScrollStop()
		w.dragScrollStop = nil
	}
}

// updateDragScroll stops the timer outside the edge bands and arms it inside.
func (w *Workspace) updateDragScroll() {
	if tabDragScrollSpeed(w.dragHoverY, w.tabListSize.Height) == 0 {
		w.stopDragScrollTimer()
		return
	}
	w.armDragScroll()
}

// dragScrollTick moves the list by one step while the pointer stays in an
// edge band, stopping at the content ends until the pointer moves again.
func (w *Workspace) dragScrollTick() {
	w.dragScrollStop = nil
	if !w.dragHover {
		return
	}
	speed := tabDragScrollSpeed(w.dragHoverY, w.tabListSize.Height)
	if speed == 0 {
		return
	}
	cur := w.tabScrollY.Get()
	maxScroll := max(tabContentHeight(len(w.tabs.Get()))-w.tabListSize.Height, 0)
	to := min(max(cur+speed, 0), maxScroll)
	if to == cur {
		return
	}
	w.tabScrollRef.ScrollTo(core.Point{Y: to}, false)
	w.tabScrollY.Set(to)
	w.syncDragAfterScroll()
	w.armDragScroll()
}

// syncDragAfterScroll re-evaluates the drag slot from the pointer at the
// viewport position it was last seen, using the new scroll offset.
func (w *Workspace) syncDragAfterScroll() {
	if !w.dragHover {
		return
	}
	y := w.dragHoverY + w.tabScrollY.Get()
	if w.dragHoverMine {
		if w.dragTab != nil && w.dragActive {
			w.setTabDragOffset(w.dragTab, y-w.dragGrabY)
		}
		return
	}
	if w.dragGhost.Get() != nil {
		w.dragInSlot.Set(w.slotAtContentY(y))
	}
}

// pointerInTab reports whether p (tab-local points) is still over t's row.
// Mouse-up goes to the pressed view even if the pointer moved off it.
func (w *Workspace) pointerInTab(t *Tab, p core.Point) bool {
	b, ok := w.tabBounds[t.key]
	return ok && p.X >= 0 && p.X <= b.Size.Width && p.Y >= 0 && p.Y <= b.Size.Height
}

// tabDragGhostView is the dragged row's mirror in another window's tab list.
func (w *Workspace) tabDragGhostView(cx *core.Scope) core.Node {
	ghost := func() *tabDragGhost {
		g := w.dragGhost.Get()
		if g == nil || g.tab == nil || g.from == nil {
			return nil
		}
		return g
	}
	return core.Show{When: func() bool { return ghost() != nil }, Then: func(*core.Scope) core.Node {
		colors := cx.Palette()
		return core.View{TestID: "tab-drag-ghost", StyleFunc: func() core.Style {
			g := ghost()
			if g == nil {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{Position: core.Absolute,
				Left: core.Pt(g.pos.X - g.grab.X), Top: core.Pt(g.pos.Y - g.grab.Y),
				Width: core.Pt(w.tabListSize.Width), Height: core.Pt(tabRowHeight),
				CornerRadius: design.RadiusControl, Background: tint(colors.Accent, 0.22),
				Padding: core.Symmetric(design.Space6, design.Space8), Direction: core.Row, AlignItems: core.AlignCenter,
				ZIndex: 6, PointerEvents: core.PointerEventsNone}
		}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				if g := ghost(); g != nil {
					return g.from.tabTitle(g.tab)
				}
				return ""
			}, MaxLines: 1,
				Style: design.TypeTabTitle.Merge(core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), Color: colors.Text})},
		}}
	}}
}

// tabDragInIndicator is the insertion line in a window that is claiming
// a cross-window drop (dragInSlot >= 0).
func (w *Workspace) tabDragInIndicator(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return w.dragInSlot.Get() >= 0 }, Then: func(*core.Scope) core.Node {
		return core.View{TestID: "tab-drag-in-indicator", StyleFunc: func() core.Style {
			top := tabSlotTop(w.dragInSlot.Get(), len(w.tabs.Get())) - w.tabScrollY.Get()
			if top < 0 {
				top = 0
			}
			if max := w.tabListSize.Height - 2; max > 0 && top > max {
				top = max
			}
			return core.Style{Position: core.Absolute, Top: core.Pt(top), Left: core.Pt(0), Right: core.Pt(0), Height: core.Pt(2), Background: cx.Palette().Accent, CornerRadius: 1, ZIndex: 5, PointerEvents: core.PointerEventsNone}
		}}
	}}
}

// tabDragPayloadOf extracts the in-process tab payload. A drop without one
// came from another process (or something else) and is ignored.
func tabDragPayloadOf(ev core.ValueDropEvent) (tabDragPayload, bool) {
	p, ok := ev.Value.(tabDragPayload)
	return p, ok && p.tab != nil && p.from != nil
}

// live requires the source window to still own the tab and the matching
// live desktop session, so a late event from a cancelled or replaced
// session cannot move a tab or draw a ghost.
func (p tabDragPayload) live(ev core.ValueDropEvent) bool {
	src := p.from
	return src != nil && src.dragActive && src.dragTab == p.tab && src.dragSess != nil &&
		ev.SessionID == src.dragSess.ID() && src.app.tabLive(src, p.tab)
}

// valueDragMoved tracks a value drag over this window's tab list: on the
// source it drives the ghost row and slot, elsewhere it is this window's
// claim on the drop.
func (w *Workspace) valueDragMoved(ev core.ValueDropEvent) {
	p, ok := tabDragPayloadOf(ev)
	if !ok || !p.live(ev) {
		w.clearDragHover()
		return
	}
	if p.from == w {
		w.dragHover, w.dragHoverMine, w.dragHoverY = true, true, ev.Position.Y
		w.setTabDragOffset(p.tab, ev.Position.Y+w.tabScrollY.Get()-w.dragGrabY)
		w.updateDragScroll()
		return
	}
	if w.barMode.Get() != sidebarRest || w.sidebarLocked() || w.barDragging.GetUntracked() {
		w.clearDragHover()
		return
	}
	w.dragHover, w.dragHoverMine, w.dragHoverY = true, false, ev.Position.Y
	w.dragInSlot.Set(w.slotAtContentY(ev.Position.Y + w.tabScrollY.Get()))
	w.dragGhost.Set(&tabDragGhost{tabDragPayload: p, pos: ev.Position})
	w.updateDragScroll()
}

// valueDragLeft clears a target window's hover claim/ghost. Leaving the
// source's own list stops auto-scroll but keeps its ghost/indicator until
// the session ends.
func (w *Workspace) valueDragLeft(ev core.ValueDropEvent) {
	if w.dragSess != nil && ev.SessionID == w.dragSess.ID() {
		w.stopDragScrollTimer()
		w.dragHover, w.dragHoverMine, w.dragHoverY = false, false, 0
		return
	}
	w.clearDragHover()
}

// valueDropped completes a value drop on this window's list: a drop back
// on the source reorders, a drop on another window moves the tab there.
func (w *Workspace) valueDropped(ev core.ValueDropEvent) {
	if w.sidebarLocked() {
		return
	}
	p, ok := tabDragPayloadOf(ev)
	if !ok || !p.live(ev) {
		return
	}
	tab, owner := p.tab, p.from
	if owner == w {
		if _, ok := w.dragBounds[tab.key]; !ok {
			return
		}
		w.reorderTab(tab, w.tabDragSlot(ev.Position.Y+w.tabScrollY.Get()-w.dragGrabY))
		return
	}
	if w.app.moveTabTo(tab, owner, w, w.slotAtContentY(ev.Position.Y+w.tabScrollY.Get())) {
		w.clearDragHover()
	}
}

// reorderTab moves tab to othersSlot (its index among the other tabs)
// inside this window's bar, under the list animation.
func (w *Workspace) reorderTab(tab *Tab, othersSlot int) {
	tabs := w.tabs.Get()
	idx := -1
	for i, x := range tabs {
		if x == tab {
			idx = i
		}
	}
	if idx < 0 {
		return
	}
	if othersSlot < 0 {
		othersSlot = 0
	}
	if othersSlot > len(tabs)-1 {
		othersSlot = len(tabs) - 1
	}
	if othersSlot == idx {
		return
	}
	next := make([]*Tab, 0, len(tabs))
	next = append(next, tabs[:idx]...)
	next = append(next, tabs[idx+1:]...)
	next = append(next, nil)
	copy(next[othersSlot+1:], next[othersSlot:])
	next[othersSlot] = tab
	w.animateTabList()
	w.tabs.Set(next)
}

// tabDragIndicator is the insertion line shown at the slot a dragged
// tab would land in: a 2pt accent bar in the 4pt gap above the row at
// that slot (below the last row when the slot is at the end).
func (w *Workspace) tabDragIndicator(cx *core.Scope) core.Node {
	return core.Show{When: func() bool { return w.dragKey.Get() != "" }, Then: func(*core.Scope) core.Node {
		return core.View{TestID: "tab-drag-indicator", StyleFunc: func() core.Style {
			slot := w.dragSlot.Get()
			top := core.Points(0)
			if len(w.dragOthers) > 0 {
				if slot < len(w.dragOthers) {
					top = w.dragBounds[w.dragOthers[slot].key].Origin.Y - 3
				} else {
					last := w.dragBounds[w.dragOthers[len(w.dragOthers)-1].key]
					top = last.Origin.Y + last.Size.Height + 1
				}
			}
			top -= w.tabScrollY.Get()
			if top < 0 {
				top = 0
			}
			if max := w.tabListSize.Height - 2; max > 0 && top > max {
				top = max
			}
			return core.Style{Position: core.Absolute, Top: core.Pt(top), Left: core.Pt(0), Right: core.Pt(0), Height: core.Pt(2), Background: cx.Palette().Accent, CornerRadius: 1, ZIndex: 5, PointerEvents: core.PointerEventsNone}
		}}
	}}
}

// dropFilePath extracts the local path from a dropped file: URL.
// Folders count (dropping a folder inserts its path); anything that is
// not a plain local file URL is skipped.
func dropFilePath(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	if u.Host != "" && u.Host != "localhost" {
		return "", false
	}
	if u.Path == "" {
		return "", false
	}
	return u.Path, true
}

// shellQuotePath returns p unchanged when a POSIX shell needs no
// quoting for it, else single-quoted (embedded quotes escaped the
// POSIX way). Dropped paths land as typed input, so they must survive
// word splitting in the shell (and read back as one path in agents
// that parse dropped images).
func shellQuotePath(p string) string {
	safe := true
	for _, r := range p {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_@%+=:,./-", r):
		default:
			safe = false
		}
	}
	if safe {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// tabItem is one tab in the global bar: its title over its directory, and a
// close button shown on the selected tab or under the pointer. Pressing it
// shows the tab.
func (w *Workspace) tabItem(cx *core.Scope, t *Tab) core.Node {
	colors := cx.Palette()
	selected := func() bool { return w.active.Get() == t.key }
	fill := func(alpha float32) core.Color { return tint(colors.Accent, alpha) }
	const (
		tabCloseSize    = design.ControlCompact
		tabCloseGap     = 4
		tabCloseReserve = tabCloseSize + tabCloseGap
	)
	// Fixed height: the close button comes and goes with hover, and a row
	// that grew for it would push the tabs below down and back.
	style := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(tabRowHeight),
		Padding: core.Symmetric(design.Space6, design.Space8), CornerRadius: design.RadiusControl, Overflow: core.Hidden, Width: core.Pct(100)}
	textStyle := func() core.Style {
		s := design.TypeTabTitle.Merge(core.Style{Color: mutedInk(cx)})
		if selected() {
			s.Color = colors.Text
		} else {
			s.FontWeight = core.FontWeightNormal
		}
		return s
	}
	closeShown := func() bool {
		if w.dragKey.Get() != "" && w.dragKey.Get() != t.key {
			return false
		}
		return selected() || t.hover.Get()
	}
	close := ui.IconButton{Icon: lucide.X, Label: i18n.T(cx, i18n.CloseTab), TestID: "tab-close-" + t.key,
		Size: tabCloseSize, IconSize: shellIconSize, Tint: func() core.Color { return colors.Text },
		// Keep Disabled on the old condition rather than closeShown: a selected
		// tab's button stays enabled (though hidden and untargetable) during a
		// sibling drag, preserving enablement semantics.
		Disabled: func() bool { return !(selected() || t.hover.Get()) },
		OnPress: func() {
			if w.sidebarLocked() {
				return
			}
			w.app.requestCloseTab(cx, w, t)
		}}
	// When the title is trimmed to fit, hanging the pointer over the tab
	// shows the whole of it, as a button's tip does. The Show gates the tip
	// on the title actually overflowing its visible width: the box's
	// laid-out width (reported by the title's OnLayout) less the room the
	// shown close button needs, against the title's measured width.
	titleFunc := func() string { return w.tabTitle(t) }
	titleWidth := core.NewSignal(cx, core.Points(0))
	visibleTitleWidth := func() core.Points {
		width := titleWidth.Get()
		if width <= 0 {
			return 0
		}
		if !closeShown() {
			return width
		}
		return max(width-tabCloseReserve, 0)
	}
	titleOverflows := func() bool {
		width := visibleTitleWidth()
		if width <= 0 {
			return false
		}
		font := core.Font{Size: design.TypeTabTitle.FontSize}
		if selected() {
			font.Weight = core.FontWeightMedium
		}
		return core.Points(cx.MeasureText(titleFunc(), font).Width) > width
	}
	truncated := titleOverflows
	uiColors := ui.ColorsOf(cx)
	tip := core.Show{When: truncated, Then: func(*core.Scope) core.Node {
		return core.View{Style: core.Style{CornerRadius: design.RadiusNested, Padding: core.Symmetric(design.Space4, design.Space8), MaxWidth: core.Pt(280)},
			StyleFunc: func() core.Style {
				return core.Style{Background: uiColors.Text(), Shadows: ui.FinOf(cx).Raised().Shadows}
			},
			Children: []core.Node{core.Text{ContentFunc: titleFunc, Style: ui.TypeCaption,
				StyleFunc: func() core.Style { return core.Style{Color: uiColors.Background()} }}}}
	}}
	return core.View{TestID: "tab-" + t.key, Role: core.RoleTab, Label: t.key, Selected: selected, Tooltip: tip,
		Desktop: core.DesktopViewProps{
			// The list is a window drag handle; the row must opt out or a
			// press on a tab starts moving the window before the drag
			// threshold is reached.
			WindowDrag: core.WindowDragOff,
		},
		OnLayout: func(b core.Bounds) {
			w.tabBounds[t.key] = b
		},
		OnMouseDown: func(ev core.MouseButtonEvent) { w.snapshotDragStart(t, ev) },
		OnMouseUp: func(ev core.MouseButtonEvent) {
			// A synthetic release on focus loss has Clicks 0: it is never a click.
			clicked := ev.Clicks > 0
			// Middle click closes the tab on release, as tab bars do, but only
			// while the pointer is still on the row it pressed.
			if ev.Button == core.MouseButtonMiddle {
				if clicked && !w.sidebarLocked() && w.pointerInTab(t, ev.Position) {
					w.app.requestCloseTab(cx, w, t)
				}
				return
			}
			// A left release before the drag threshold is a click: clear
			// the press snapshot and let OnPress select the tab. Once the
			// desktop drag started, the platform consumes the release and
			// OnEnd owns cleanup.
			if ev.Button == core.MouseButtonLeft && w.dragTab == t && !w.dragActive {
				w.clearTabDrag()
			}
		},
		OnPress: func(core.PressEvent) {
			if !w.sidebarLocked() {
				w.selectTab(t)
			}
		},
		OnMouseEnter: func(core.MouseEvent) { t.hover.Set(true) },
		OnMouseLeave: func(core.MouseEvent) { t.hover.Set(false) },
		Style:        style,
		StyleFunc: func() core.Style {
			s := core.Style{Hover: &core.Style{Background: fill(0.12)}}
			if selected() {
				s.Background, s.Hover = fill(0.22), &core.Style{Background: fill(0.26)}
			}
			if w.dragKey.Get() != "" {
				// While a row is being dragged, hover belongs to the drag:
				// siblings stop lighting up, the dragged row follows.
				s.Hover = nil
				if w.dragKey.Get() == t.key {
					s.Transform = core.Transform{TranslateY: w.dragDY.Get()}
				}
			}
			return s
		},
		Children: []core.Node{
			// ContentFunc, not a captured string: the title and directory
			// signals change as the program runs, long after the tab is built.
			core.Text{ContentFunc: titleFunc, MaxLines: 1, EllipsizeMode: core.EllipsizeClip,
				OnLayout: func(b core.Bounds) { titleWidth.Set(b.Size.Width) },
				Style:    core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
				StyleFunc: func() core.Style {
					s := textStyle()
					if titleOverflows() {
						// Fade only the overflow edge over the last 1em; the other side stays opaque,
						// and when the close button shows, the mask clears its trailing room.
						angle := float32(90) // left to right: right edge fades in LTR
						if cx.Env().RTL() {
							angle = 270 // right to left: left edge fades in RTL
						}
						opaque, clear := core.RGBA(0xffffff, 1), core.RGBA(0xffffff, 0)
						width := visibleTitleWidth()
						s.Mask = &core.Gradient{Kind: core.GradientLinear, Angle: angle, Stops: []core.ColorStop{
							{Color: opaque, At: core.Pt(max(width-design.TypeTabTitle.FontSize, 0))},
							{Color: clear, At: core.Pt(width)},
						}}
					}
					return s
				}},
			// Overlay the close button on the trailing edge instead of
			// taking row width, so the title uses the whole tab and never
			// reflows when the button fades in or out.
			core.View{StyleFunc: func() core.Style {
				shown := closeShown()
				o := float32(0)
				if shown {
					o = 1
				}
				pointer := core.PointerEventsNone
				if shown {
					pointer = core.PointerEventsOn
				}
				return core.Style{Position: core.Absolute, Top: core.Pt((tabRowHeight - tabCloseSize) / 2), Right: core.Pt(design.Space8),
					Width: core.Pt(tabCloseSize), Height: core.Pt(tabCloseSize), ZIndex: 1,
					Opacity: core.Alpha(o), PointerEvents: pointer, Transition: design.AppFade(cx, paneFade)}
			}, Children: []core.Node{close}},
		}}
}

// searchInputWidth fits the field to its text, or the placeholder when it is
// empty, so the bar grows with the query instead of holding a fixed blank.
func (w *Workspace) searchInputWidth(cx *core.Scope) core.Points {
	text := w.searchText.Get()
	if text == "" {
		text = i18n.T(cx, i18n.SearchPlaceholder)
	}
	return core.Points(cx.MeasureText(text, core.Font{Size: ui.TypeBody.FontSize}).Width) + 28
}

// searchBar is the find field over the terminal: Enter finds the text (the
// next match after that), Shift+Enter the one before, Escape closes it.
func (w *Workspace) searchBar(cx *core.Scope) core.Node {
	colors := cx.Palette()
	// Escape closes the bar before the field or the window takes it; the
	// binding goes away with the bar.
	if w.searchKeyStop == nil {
		w.searchKeyStop = cx.OnKeySequence([]string{"escape"}, w.closeSearch)
	}
	muted := func() core.Color { return mutedInk(cx) }
	iconTint := func() core.Color { return colors.Text }
	// The count is computed when the text renders, not when the bar is
	// built: the bar does not rebuild on search updates, so a captured
	// string would stay empty forever and reserve its width for nothing.
	countText := func() string {
		status := w.searchStatus()
		if status.Text == "" {
			return ""
		}
		count := fmt.Sprintf("%d/%d", status.Selected, status.Total)
		if status.Searching {
			count += "…"
		}
		return count
	}
	input := ui.Input{Value: func() string { return w.searchText.Get() }, OnChange: w.searchText.Set,
		OnSubmit:    func(string) { w.submitSearch(core.KeyHeld(cx, "shift")) },
		AutoFocus:   true,
		Placeholder: i18n.T(cx, i18n.SearchPlaceholder),
		Role:        core.RoleSearchField,
		TestID:      "search-input",
		// CornerRadius is the find bar's RadiusOverlay minus its Space6
		// padding, so the input's curve shares the bar rim's centre.
		// The minimum width is twenty characters of the field's font, the
		// search entry convention Ghostty uses (width-chars: 20); it grows
		// with the text past that, to the container's edge.
		Style: core.Style{Height: core.Pt(30), MinWidth: core.Pt(core.Points(cx.MeasureText("00000000000000000000", core.Font{Size: ui.TypeBody.FontSize}).Width) + 28),
			FlexShrink: core.Shrink(1), CornerRadius: design.RadiusNested},
		StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(w.searchInputWidth(cx))}
		}}
	button := func(id string, icon func() *core.SVG, label i18n.Msg, fn func()) core.Node {
		return ui.IconButton{Icon: icon, Label: i18n.T(cx, label), TestID: id, Size: design.ControlCompact, IconSize: shellIconSize, Tint: iconTint, OnPress: fn}
	}
	children := []core.Node{input,
		// The match count takes room only once there is a count to show, at its
		// natural width: with borderless buttons around it, spacing is judged
		// by the glyphs, and a minimum-width box would float the digits away
		// from the field and crowd them against the buttons.
		core.Show{When: func() bool { return countText() != "" },
			Then: func(*core.Scope) core.Node {
				return core.Text{ContentFunc: countText, TestID: "search-count",
					Style: core.Style{FontSize: ui.TypeCaption.FontSize}, StyleFunc: func() core.Style { return core.Style{Color: muted()} }}
			}},
	}
	// The three icon buttons sit edge to edge in their own group, like the
	// tab bar's: at 24pt across, a gap between them reads as a hole
	// between the glyphs. The bar's own gap still separates the group
	// from the field and the count.
	group := core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter}, Children: []core.Node{
		button("search-prev", lucide.ChevronUp, i18n.PreviousMatch, func() { w.submitSearch(true) }),
		button("search-next", lucide.ChevronDown, i18n.NextMatch, func() { w.submitSearch(false) }),
		button("search-close", lucide.X, i18n.CloseSearch, w.closeSearch)}}
	children = append(children, group)
	return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(design.Space12), Right: core.Pt(design.Space12), Bottom: core.Pt(design.Space12), ZIndex: 10},
		Children: []core.Node{core.View{TestID: "search-bar", OnPress: func(core.PressEvent) {},
			StyleFunc: func() core.Style {
				return ui.FinOf(cx).Glass().Over(core.Style{Width: core.FitContent, MaxWidth: core.Pct(100), Overflow: core.Hidden,
					Opacity: core.Alpha(w.searchReveal.Get()), Transform: core.Transform{TranslateY: core.Points(6 * (1 - w.searchReveal.Get()))},
					Direction: core.Row, AlignItems: core.AlignCenter, Gap: design.Space4, Padding: core.All(design.Space6), CornerRadius: design.RadiusOverlay,
					BorderWidth: 0, Background: ui.Alpha(chromeSurface(cx, 0.06), 0.92),
					Shadows: []core.BoxShadow{{Color: core.RGBA(0, 0.3), Offset: core.Point{Y: 4}, Blur: 16}}})
			},
			Children: children}}}
}

// searchTerm is the active tab's focused terminal, or nil.
func (w *Workspace) searchTerm() *terminal.Terminal {
	t := w.activeTab()
	if t == nil {
		return nil
	}
	if ts, ok := w.app.Terminal(t.activePanel.Get()); ok {
		return ts.Term()
	}
	return nil
}

// searchStatus is the active terminal's search status.
func (w *Workspace) searchStatus() terminal.SearchStatus {
	t := w.activeTab()
	if t == nil {
		return terminal.SearchStatus{}
	}
	if ts, ok := w.app.Terminal(t.activePanel.Get()); ok {
		return ts.SearchStatus()
	}
	return terminal.SearchStatus{}
}

// toggleSearch opens or closes the search bar.
func (w *Workspace) toggleSearch() {
	if w.searchOpen.Get() {
		w.closeSearch()
		return
	}
	w.searchOpen.Set(true)
}

// submitSearch searches the active terminal for the field's text, or moves to
// the previous or next match when it already searched it.
func (w *Workspace) submitSearch(previous bool) {
	term := w.searchTerm()
	if term == nil {
		return
	}
	q := w.searchText.Get()
	if q == "" {
		term.EndSearch()
		w.lastQuery = ""
		return
	}
	if q != w.lastQuery {
		term.Search(q)
		w.lastQuery = q
	} else if previous {
		term.SearchPrevious()
	} else {
		term.SearchNext()
	}
}

// closeSearch ends the search, closes its bar and gives the keyboard back to
// the terminal.
func (w *Workspace) closeSearch() {
	if !w.searchOpen.Get() {
		return
	}
	w.searchOpen.Set(false)
	w.lastQuery = ""
	if w.searchKeyStop != nil {
		w.searchKeyStop()
		w.searchKeyStop = nil
	}
	if term := w.searchTerm(); term != nil {
		term.EndSearch()
	}
	if t := w.activeTab(); t != nil {
		w.focusPanel(t, t.activePanel.Get())
	}
}

// selectTab shows tab t, moving the keyboard to its focused terminal.
func (w *Workspace) selectTab(t *Tab) {
	w.lastQuery = ""
	w.activateTab(t.key)
	w.focusPanel(t, t.activePanel.Get())
}

// focusPanel moves the keyboard to panel key's terminal once the frame that
// shows it is built.
func (w *Workspace) focusPanel(t *Tab, key string) {
	w.scope.Post(func() {
		if r := t.refs[key]; r != nil {
			r.Focus()
		}
	})
}

// focusWindow raises and activates the window this workspace belongs to.
func (w *Workspace) focusWindow() {
	if win := w.scope.CurrentWindow(); win != nil {
		win.Focus()
	}
}

// cycleTab shows the tab delta places after the active one, wrapping.
// gotoTab shows the nth tab (1-based), or the last when there are fewer.
func (w *Workspace) gotoTab(n int) {
	tabs := w.tabs.Get()
	if len(tabs) == 0 {
		return
	}
	w.selectTab(tabs[min(n-1, len(tabs)-1)])
}

// gotoLastTab shows the last tab.
func (w *Workspace) gotoLastTab() {
	tabs := w.tabs.Get()
	if len(tabs) == 0 {
		return
	}
	w.selectTab(tabs[len(tabs)-1])
}

func (w *Workspace) cycleTab(delta int) {
	tabs := w.tabs.Get()
	if len(tabs) == 0 {
		return
	}
	i := 0
	for j, t := range tabs {
		if t.key == w.active.Get() {
			i = j
			break
		}
	}
	n := (i + delta) % len(tabs)
	if n < 0 {
		n += len(tabs)
	}
	w.selectTab(tabs[n])
}

// tabTitle names a tab: its focused terminal's program title, else the
// directory's name, else the shell's name, else the tab's key.
func (w *Workspace) tabTitle(t *Tab) string {
	key := t.activePanel.Get()
	if ts, ok := w.app.Terminal(key); ok {
		return tabLabel(ts.Title(), ts.Dir(), xtterm.ShellName(w.app.cfgValue.Terminal.Shell), t.key)
	}
	return t.key
}

// windowTitle is the active tab's title, for the title bar.
func (w *Workspace) windowTitle() string {
	if t := w.activeTab(); t != nil {
		return w.tabTitle(t)
	}
	return ""
}

// tabLabel names a tab: the program's title, else the directory's name (the
// home directory is ~), else the shell's name, else the panel's key.
func tabLabel(title, dir, shell, key string) string {
	if title != "" {
		return title
	}
	if d := dirName(dir); d != "" {
		return d
	}
	if shell != "" {
		return shell
	}
	return key
}

// dirName is a directory's last part for a tab's name: ~ for the home
// directory, "" for none.
func dirName(dir string) string {
	if dir == "" {
		return ""
	}
	d := strings.TrimSuffix(dir, "/")
	if d == "" {
		return "/"
	}
	if home, err := os.UserHomeDir(); err == nil && d == strings.TrimSuffix(home, "/") {
		return "~"
	}
	if i := strings.LastIndex(d, "/"); i >= 0 {
		d = d[i+1:]
	}
	return d
}
