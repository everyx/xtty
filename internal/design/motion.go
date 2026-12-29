package design

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Motion durations for chrome. Behavior timings (how long a HUD
// lingers, a fallback that finishes a pending size report, a drag
// auto-scroll tick) are not motion and stay with their owners in
// internal/app. There are deliberately no user-facing animation
// settings: reduced motion, from the platform, is the only switch.
const (
	MotionInstant time.Duration = 0
	MotionFast    time.Duration = 120 * time.Millisecond
	MotionBase    time.Duration = 180 * time.Millisecond
	MotionSlow    time.Duration = 220 * time.Millisecond
)

// Easings for chrome. Chrome never springs.
var (
	EaseEnter = core.EaseOut
	EaseExit  = core.EaseIn
	EaseMove  = core.EaseInOut
)

// AppStateTransition is the transition of a control's fill and edge
// between states: quick, easing out, background and border only —
// never a wide (Properties: 0) transition and never a layout one, so
// it is safe on chrome and cannot animate a terminal's layout. It is
// the zero transition under reduced motion. Read it in a StyleFunc so
// a runtime change of reduced motion follows in place.
func AppStateTransition(cx *core.Scope) core.Transition {
	if cx.Env().ReduceMotion() {
		return core.Transition{}
	}
	return core.Transition{Duration: MotionFast, Easing: EaseEnter,
		Properties: core.TransitionBackground | core.TransitionBorder}
}

// AppFade is the platform-run opacity fade for a style flip (a pane
// appearing, a panel, a close button) over d: no per-frame work in the
// app. It is the zero transition under reduced motion (and for a
// non-positive duration). Read it in a StyleFunc so a runtime change
// of reduced motion follows in place.
func AppFade(cx *core.Scope, d time.Duration) core.Transition {
	if d > MotionInstant && !cx.Env().ReduceMotion() {
		return core.Transition{Duration: d, Easing: EaseEnter, Properties: core.TransitionOpacity}
	}
	return core.Transition{}
}
