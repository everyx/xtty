// Package design holds xTTY's own design tokens: spacing, radii, sizes
// and typography for the window chrome. Where a token is identical to an
// NSGo ui token it reuses that value instead of restating it (for
// example ui.TypeBody, ui.TypeCaption and ui.TypeTitle stay NSGo's, and
// plain chrome text sized at the body size references ui.TypeBody's
// font size); the tokens here are the combinations xTTY's chrome
// actually uses that NSGo does not already name.
//
// Layout-specific metrics that are not part of the generic scale
// (the tab bar's padding, the split cards' margin) stay with the
// layout that owns them in internal/app, not here.
package design

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Spacing scale for chrome layout: gaps, padding and insets.
const (
	Space2  core.Points = 2
	Space4  core.Points = 4
	Space6  core.Points = 6
	Space8  core.Points = 8
	Space12 core.Points = 12
	Space16 core.Points = 16
	Space24 core.Points = 24
)

// Corner radii. RadiusControl reuses NSGo's control radius; it is not
// ui.RadiusInset, which is also 8 but names an inset surface's radius
// in NSGo, a different role that happens to share the value.
const (
	RadiusControl        core.Points = ui.RadiusControl // 8
	RadiusNested         core.Points = ui.RadiusSmall   // 4, a mark nested inside a control
	RadiusOverlay        core.Points = 10               // floating chrome: search bar, popup menu
	RadiusPill           core.Points = ui.RadiusFull    // capsules and circles
	RadiusWindowFallback core.Points = 15               // default window clip radius fallback (#45)
)

// Component sizes.
const (
	Control        core.Points = 32    // shell icon buttons
	ControlCompact core.Points = 24    // tab close button, search bar buttons
	Icon           core.Points = 16.25 // glyph inside a shell icon button
	TabRowHeight   core.Points = 36
	TitleBarHeight core.Points = 40
	// ResizeLine is the logical thickness of the sidebar and split resize
	// feedback lines, drawn on a Canvas so fractional scaling cannot
	// alternate the rendered width through layout rounding.
	ResizeLine core.Points = 2
)

// Typography combinations used by xTTY chrome that NSGo's type tokens
// (ui.TypeCaption, ui.TypeBody, ui.TypeTitle, ui.TypeLabel) do not
// already name. Each matches the style its consumer used before the
// migration, including which fields it leaves unset.
var (
	// TypeWindowTitle is the tab bar's "xTTY" app name: body size and
	// line height, bold.
	TypeWindowTitle = core.Style{FontSize: 13, LineHeight: 18, FontWeight: core.FontWeightBold}
	// TypeTabTitle is the selected tab's title (and the drag ghost's,
	// and the collapsed bar's window title): body size, medium, no
	// line height of its own. An unselected tab title is the same size
	// at the regular weight.
	TypeTabTitle = core.Style{FontSize: 13, FontWeight: core.FontWeightMedium}
	// TypeErrorTitle is the startup-failure heading: title size at the
	// medium weight, where ui.TypeTitle is semibold with a line height.
	TypeErrorTitle = core.Style{FontSize: 15, FontWeight: core.FontWeightMedium}
	// TypeHUD is the size pill's text: body size, semibold, monospace,
	// tabular figures so changing digits do not jitter.
	TypeHUD = core.Style{FontSize: 13, FontWeight: core.FontWeightSemibold, FontFamily: ui.Mono, FontVariant: core.FontTabularNums}
)
