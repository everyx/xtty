package app

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/dock"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"

	"xtty/internal/i18n"
	xtterm "xtty/internal/terminal"
)

// newTabAfterActive opens a terminal in a new tab immediately after the
// active tab, in the active one's directory. UI actions use this; launches
// without a current-tab context use addTab, which appends.
func (a *App) newTabAfterActive(w *Workspace) {
	if w == nil {
		return
	}
	w.newTabAfterActive(a.cfgValue, w.activeDir())
}

// addTab opens a terminal in a new tab of w in dir, or the window's active
// directory when dir is empty.
func (a *App) addTab(w *Workspace, dir string) *Tab {
	return a.addTabWith(w, xtterm.StartOptions{Dir: dir})
}

// addTabWith opens a terminal in a new tab of w using opts; an empty opts.Dir
// uses the window's active directory.
func (a *App) addTabWith(w *Workspace, opts xtterm.StartOptions) *Tab {
	if w == nil {
		return nil
	}
	if opts.Dir == "" {
		opts.Dir = w.activeDir()
	}
	return w.newTabWith(a.cfgValue, opts)
}

// split splits the active tab's focused terminal's group: beside it when
// side is true, under it otherwise, in its directory.
func (a *App) split(cx *core.Scope, w *Workspace, side bool) {
	t := w.activeTab()
	if t == nil {
		return
	}
	a.splitPane(cx, w, t, t.activePanel.Get(), side)
}

// splitPane splits pane key of tab t to the right or below it, in that pane's
// directory.
func (a *App) splitPane(cx *core.Scope, w *Workspace, t *Tab, key string, side bool) {
	place := core.PlaceRight
	if !side {
		place = core.PlaceBottom
	}
	a.splitPaneAt(cx, w, t, key, place)
}

// splitPaneAt splits pane key of tab t in place's direction, in that pane's
// directory. A control on a pane names that pane, so the new split follows
// the terminal the user pointed at, not another one that happens to hold the
// focus.
func (a *App) splitPaneAt(cx *core.Scope, w *Workspace, t *Tab, key string, place core.Placement) {
	if t == nil || t.area == nil {
		return
	}
	if _, ok := t.panels[key]; !ok {
		return
	}
	newKey := a.sessions.NewKey()
	_, _ = a.NewTerminal(newKey, a.cfgValue, xtterm.StartOptions{Dir: w.panelDir(key)})
	t.panels[newKey] = dock.PanelOptions{}
	t.parents[newKey] = key
	t.refs[newKey] = &terminal.Ref{}
	t.count.Set(len(t.panels))
	if g, ok := t.area.GroupOf(key); ok {
		t.area.SplitAt(g, newKey, place)
		t.area.SelectPanel(newKey)
	} else {
		axis := base.Horizontal
		after := place == core.PlaceRight
		switch place {
		case core.PlaceLeft, core.PlaceRight:
			axis = base.Horizontal
		case core.PlaceTop, core.PlaceBottom:
			axis = base.Vertical
		}
		t.layout.Update(func(l dock.Layout) dock.Layout {
			splitAt(&l.Center, key, newKey, axis, after)
			return l
		})
	}
	t.activePanel.Set(newKey)
	w.focusPanel(t, newKey)
}

// panelDir is the directory of pane key's shell, or "" for the home
// directory.
func (w *Workspace) panelDir(key string) string {
	if ts, ok := w.app.Terminal(key); ok && ts.Term() != nil {
		return ts.Term().Dir()
	}
	return ""
}

// splitAt splits the tab group holding anchor along axis, putting a tab
// group of key beside it. It reports whether anchor was found.
func splitAt(n *dock.Node, anchor, key string, axis base.Axis, after bool) bool {
	if n.Tabs {
		for _, k := range n.Panels {
			if k == anchor {
				old := *n
				if after {
					*n = dock.Split(axis, old, dock.Tabs(key))
				} else {
					*n = dock.Split(axis, dock.Tabs(key), old)
				}
				return true
			}
		}
		return false
	}
	for i := range n.Children {
		if splitAt(&n.Children[i], anchor, key, axis, after) {
			return true
		}
	}
	return false
}

// activeDir is the directory of the active tab's focused terminal, the
// shell's as it last reported it, or "" for the home directory.
func (w *Workspace) activeDir() string {
	t := w.activeTab()
	if t == nil {
		return ""
	}
	return w.panelDir(t.activePanel.Get())
}

// requestCloseTab closes tab t, asking first when a program in it still runs
// and confirm_close says to.
func (a *App) requestCloseTab(cx *core.Scope, w *Workspace, t *Tab) {
	if t == nil {
		return
	}
	if !a.cfgValue.Terminal.ConfirmClose || !w.tabRunning(t) {
		w.closeTabNow(t)
		return
	}
	a.confirmClose(cx, func(ok bool) {
		if ok {
			w.closeTabNow(t)
		}
	})
}

// closeTabNow removes t and closes its terminals; the window goes with its
// last tab, as terminals do on Linux. Closing the active tab shows the most
// recently active survivor (see tabAfterRemove), falling back to the tab at
// its old index when no previous active tab survives; closing an inactive
// tab leaves the active one alone and only prunes the closed key from the
// history, so it cannot be picked later.
func (w *Workspace) closeTabNow(t *Tab) {
	// A tab closed mid-drag (Mod+Shift+W) must not leave its drag
	// session running or stale sibling geometry in the slot math.
	w.forgetTabDrag(t)
	tabs := w.tabs.Get()
	idx := -1
	for i, x := range tabs {
		if x.key == t.key {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	next := append([]*Tab(nil), tabs[:idx]...)
	next = append(next, tabs[idx+1:]...)
	wasActive := w.active.Get() == t.key
	w.forgetTabMRU(t.key)
	w.animateTabList()
	w.tabs.Set(next)
	for key := range t.panels {
		w.app.discardPanel(key)
	}
	t.panels = map[string]dock.PanelOptions{}
	clear(t.fades)
	t.count.Set(0)
	if len(next) == 0 {
		w.activateTab("")
		// Close THIS workspace's window, whoever asked: CloseWindow
		// acts on the caller's tree, so an anchor-scoped caller (the
		// terminal-exit path) would otherwise close the main window
		// and, on Linux, take the whole app with it.
		w.scope.CloseWindow()
		return
	}
	if wasActive {
		w.activateTab(w.tabAfterRemove(next, idx))
	}
}

// closePanelNow takes panel key out of tab t: its terminal, its panel, and its
// place in the split tree. The tab closes with its last panel.
func (w *Workspace) closePanelNow(t *Tab, key string) {
	if _, ok := t.panels[key]; !ok {
		return
	}
	wasActive := t.activePanel.Get() == key
	delete(t.panels, key)
	delete(t.fades, key)
	t.count.Set(len(t.panels))
	w.app.discardPanel(key)
	parent := t.detachPanel(key)
	t.layout.Update(func(l dock.Layout) dock.Layout {
		prunePanel(&l, key)
		return l
	})
	if len(t.panels) == 0 {
		w.closeTabNow(t)
		return
	}
	if wasActive {
		if next := w.focusHeir(t, parent); next != "" {
			t.activePanel.Set(next)
			w.focusPanel(t, next)
		}
	}
}

// detachPanel forgets key's creator link and climbs its children to key's
// own creator, so a later exit still finds the nearest surviving ancestor.
// It returns the creator ("" when key was split from nothing).
func (t *Tab) detachPanel(key string) string {
	parent := t.parents[key]
	for child, p := range t.parents {
		if p == key {
			if parent == "" {
				delete(t.parents, child)
			} else {
				t.parents[child] = parent
			}
		}
	}
	delete(t.parents, key)
	return parent
}

// focusHeir picks the pane that takes the keyboard after a pane split from
// parent exits: the nearest surviving creator, climbing past the dead,
// else the layout's first pane.
func (w *Workspace) focusHeir(t *Tab, parent string) string {
	for p := parent; p != ""; p = t.parents[p] {
		if _, ok := t.panels[p]; ok {
			return p
		}
	}
	if ps := layoutPanels(t.layout.Get()); len(ps) > 0 {
		return ps[0]
	}
	return ""
}

// panelGone follows a panel the dock dropped from t: it forgets the panel,
// and closes the tab when it was the last one.
func (w *Workspace) panelGone(t *Tab, key string) {
	// A panel that now lives in another window (tab migrated) must not
	// be discarded by the source area's diff: the registry owner wins.
	if owner := w.app.wsOfPanel(key); owner != nil && owner != w {
		return
	}
	if _, ok := t.panels[key]; !ok {
		return
	}
	if w.menuOpen.Get() == key {
		w.menuOpen.Set("")
	}
	wasActive := t.activePanel.Get() == key
	delete(t.panels, key)
	delete(t.fades, key)
	t.count.Set(len(t.panels))
	w.app.discardPanel(key)
	parent := t.detachPanel(key)
	if len(t.panels) == 0 {
		w.closeTabNow(t)
		return
	}
	if wasActive {
		if next := w.focusHeir(t, parent); next != "" {
			t.activePanel.Set(next)
			w.focusPanel(t, next)
		}
	}
}

// prunePanel takes panel key out of a layout, dropping tab groups and splits
// left empty and collapsing a split to its last child.
func prunePanel(l *dock.Layout, key string) {
	pruneNode(&l.Center, key)
	for _, p := range []dock.Placement{dock.Left, dock.Right, dock.Bottom} {
		r := l.Region(p)
		if r == nil {
			continue
		}
		pruneNode(&r.Root, key)
		if !r.Root.Tabs && len(r.Root.Children) == 0 {
			switch p {
			case dock.Left:
				l.Left = nil
			case dock.Right:
				l.Right = nil
			case dock.Bottom:
				l.Bottom = nil
			}
		}
	}
}

// pruneNode is prunePanel on one node of a layout tree.
func pruneNode(n *dock.Node, key string) {
	if n.Tabs {
		idx := -1
		for i, k := range n.Panels {
			if k == key {
				idx = i
				break
			}
		}
		if idx < 0 {
			return
		}
		n.Panels = append(n.Panels[:idx], n.Panels[idx+1:]...)
		if n.Active > idx {
			n.Active--
		}
		if n.Active >= len(n.Panels) {
			n.Active = max(len(n.Panels)-1, 0)
		}
		return
	}
	kids := n.Children[:0]
	for _, c := range n.Children {
		c := c
		pruneNode(&c, key)
		if c.Tabs && len(c.Panels) == 0 || !c.Tabs && len(c.Children) == 0 {
			continue
		}
		kids = append(kids, c)
	}
	n.Children = kids
	if len(n.Sizes) != len(n.Children) {
		n.Sizes = nil
	}
	for len(n.Children) == 1 {
		*n = n.Children[0]
	}
}

// tabRunning reports whether a program in t still runs: a terminal that is
// not at a prompt, or that has no shell integration to say so.
func (w *Workspace) tabRunning(t *Tab) bool {
	for key := range t.panels {
		if ts, ok := w.app.Terminal(key); ok && ts.Running() {
			return true
		}
	}
	return false
}

// running reports whether a program in the tab is still running.
func (w *Workspace) running() bool {
	for _, t := range w.tabs.Get() {
		if w.tabRunning(t) {
			return true
		}
	}
	return false
}

// running reports whether ts's program still runs: it has a terminal that
// has not exited, and is not at a prompt.
// confirmClose asks before ending programs, and answers true when the user
// says to close.
func (a *App) confirmClose(cx *core.Scope, answer func(bool)) {
	cx.ShowAlert(core.AlertConfig{
		Title:      i18n.T(cx, i18n.CloseTerminal),
		Message:    i18n.T(cx, i18n.CloseTerminalBody),
		Actions:    []core.AlertAction{{Label: i18n.T(cx, i18n.Cancel), Role: core.AlertCancel}, {Label: i18n.T(cx, i18n.Close), Role: core.AlertDefault}},
		Cancelable: true,
	}, func(i int) { answer(i == 1) })
}

// focusDirection moves the focus to the pane nearest in direction
// (dx, dy): overlapping panes first, then the smallest gap along the
// direction, then the closest perpendicular centre. At the edge it stays:
// there is no wrap-around. This is weft's geometry, over rects computed
// from the layout tree inside the terminal area.
func (a *App) focusDirection(w *Workspace, dx, dy int) {
	t := w.activeTab()
	if t == nil {
		return
	}
	frames := panelRectsOf(w.contentRect(t), t.layout.Get())
	cur := t.activePanel.Get()
	next := nearestInDirection(frames, cur, dx, dy)
	if next == "" || next == cur {
		return
	}
	t.activePanel.Set(next)
	if t.area != nil {
		t.area.SelectPanel(next)
	}
	w.focusPanel(t, next)
}

// contentRect is the dock content's rect inside the terminal area: the
// area inset by the dock's split inset less the wrapper's pull-back when
// the tab is split, the area itself when it is not.
func (w *Workspace) contentRect(t *Tab) core.Bounds {
	r := w.areaFrame.Get()
	if len(t.panels) < 2 {
		return r
	}
	p := core.Points(dockSplitInset - splitWrapperShift)
	return core.Bounds{
		Origin: core.Point{X: r.Origin.X + p, Y: r.Origin.Y + p},
		Size:   core.Size{Width: r.Size.Width - 2*p, Height: r.Size.Height - 2*p},
	}
}

// panelRectsOf turns a layout tree into each visible pane's rect inside
// area: splits divide their slot by their Sizes (a zero size shares what
// the fixed ones leave), a tab group shows its active pane.
func panelRectsOf(area core.Bounds, l dock.Layout) map[string]core.Bounds {
	out := map[string]core.Bounds{}
	var walk func(n dock.Node, r core.Bounds)
	walk = func(n dock.Node, r core.Bounds) {
		if n.Tabs {
			if n.Active >= 0 && n.Active < len(n.Panels) {
				out[n.Panels[n.Active]] = r
			}
			return
		}
		if len(n.Children) == 0 {
			return
		}
		horizontal := n.Axis == base.Horizontal
		total := r.Size.Width
		if !horizontal {
			total = r.Size.Height
		}
		var fixed core.Points
		zeros := 0
		for _, sz := range n.Sizes {
			if sz > 0 {
				fixed += sz
			} else {
				zeros++
			}
		}
		var share core.Points
		if zeros > 0 {
			share = (total - fixed) / core.Points(zeros)
		}
		pos := r.Origin.X
		if !horizontal {
			pos = r.Origin.Y
		}
		for i, c := range n.Children {
			size := share
			if i < len(n.Sizes) && n.Sizes[i] > 0 {
				size = n.Sizes[i]
			}
			var cr core.Bounds
			if horizontal {
				cr = core.Bounds{Origin: core.Point{X: pos, Y: r.Origin.Y}, Size: core.Size{Width: size, Height: r.Size.Height}}
			} else {
				cr = core.Bounds{Origin: core.Point{X: r.Origin.X, Y: pos}, Size: core.Size{Width: r.Size.Width, Height: size}}
			}
			pos += size
			walk(c, cr)
		}
	}
	walk(l.Center, area)
	return out
}

// nearestInDirection returns the pane nearest to cur in direction (dx, dy)
// among frames, or "" when there is none. Ranking: panes overlapping cur
// on the perpendicular axis first, then the smallest gap along the
// direction, then the closest perpendicular centre, then the longest
// overlap; exact ties go to the smaller key, so the answer never depends
// on map order.
func nearestInDirection(frames map[string]core.Bounds, cur string, dx, dy int) string {
	cf, ok := frames[cur]
	if !ok {
		return ""
	}
	const eps = core.Points(1)
	best := ""
	var bestOverlap bool
	var bestGap, bestPerp, bestLen core.Points
	for key, f := range frames {
		if key == cur {
			continue
		}
		var gap, overlap, perp core.Points
		switch {
		case dx > 0:
			gap = f.Origin.X - (cf.Origin.X + cf.Size.Width)
			overlap = spanOverlap(cf.Origin.Y, cf.Origin.Y+cf.Size.Height, f.Origin.Y, f.Origin.Y+f.Size.Height)
			perp = absPts((f.Origin.Y + f.Size.Height/2) - (cf.Origin.Y + cf.Size.Height/2))
		case dx < 0:
			gap = cf.Origin.X - (f.Origin.X + f.Size.Width)
			overlap = spanOverlap(cf.Origin.Y, cf.Origin.Y+cf.Size.Height, f.Origin.Y, f.Origin.Y+f.Size.Height)
			perp = absPts((f.Origin.Y + f.Size.Height/2) - (cf.Origin.Y + cf.Size.Height/2))
		case dy > 0:
			gap = f.Origin.Y - (cf.Origin.Y + cf.Size.Height)
			overlap = spanOverlap(cf.Origin.X, cf.Origin.X+cf.Size.Width, f.Origin.X, f.Origin.X+f.Size.Width)
			perp = absPts((f.Origin.X + f.Size.Width/2) - (cf.Origin.X + cf.Size.Width/2))
		case dy < 0:
			gap = cf.Origin.Y - (f.Origin.Y + f.Size.Height)
			overlap = spanOverlap(cf.Origin.X, cf.Origin.X+cf.Size.Width, f.Origin.X, f.Origin.X+f.Size.Width)
			perp = absPts((f.Origin.X + f.Size.Width/2) - (cf.Origin.X + cf.Size.Width/2))
		}
		if gap < -eps {
			continue
		}
		if gap < 0 {
			gap = 0
		}
		hasOverlap := overlap > eps
		better := best == ""
		if !better {
			switch {
			case hasOverlap != bestOverlap:
				better = hasOverlap
			case absPts(gap-bestGap) > eps:
				better = gap < bestGap
			case absPts(perp-bestPerp) > eps:
				better = perp < bestPerp
			case absPts(overlap-bestLen) > eps:
				better = overlap > bestLen
			default:
				better = key < best
			}
		}
		if better {
			best, bestOverlap, bestGap, bestPerp, bestLen = key, hasOverlap, gap, perp, overlap
		}
	}
	return best
}

func spanOverlap(a0, a1, b0, b1 core.Points) core.Points {
	lo := max(a0, b0)
	hi := min(a1, b1)
	if hi < lo {
		return 0
	}
	return hi - lo
}

func absPts(v core.Points) core.Points {
	if v < 0 {
		return -v
	}
	return v
}

// layoutPanels lists a layout's panels: the center's, then the docks'.
func layoutPanels(l dock.Layout) []string {
	var out []string
	out = append(out, nodePanels(l.Center)...)
	for _, p := range []dock.Placement{dock.Left, dock.Right, dock.Bottom} {
		if r := l.Region(p); r != nil {
			out = append(out, nodePanels(r.Root)...)
		}
	}
	return out
}

// nodePanels lists a layout tree's panels, depth first.
func nodePanels(n dock.Node) []string {
	if n.Tabs {
		return append([]string(nil), n.Panels...)
	}
	var out []string
	for _, c := range n.Children {
		out = append(out, nodePanels(c)...)
	}
	return out
}
