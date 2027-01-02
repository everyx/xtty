package design

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestSpacingScale(t *testing.T) {
	scale := []core.Points{Space2, Space4, Space6, Space8, Space12, Space16, Space24}
	want := []core.Points{2, 4, 6, 8, 12, 16, 24}
	for i, got := range scale {
		if got != want[i] {
			t.Errorf("spacing[%d] = %v, want %v", i, got, want[i])
		}
		if i > 0 && got <= scale[i-1] {
			t.Errorf("spacing[%d] = %v does not follow %v", i, got, scale[i-1])
		}
	}
}

func TestRadii(t *testing.T) {
	if ui.RadiusControl != 8 {
		t.Fatalf("NSGo ui.RadiusControl = %v, want 8", ui.RadiusControl)
	}
	if RadiusControl != ui.RadiusControl {
		t.Errorf("RadiusControl = %v, want NSGo ui.RadiusControl (8)", RadiusControl)
	}
	if ui.RadiusSmall != 4 {
		t.Fatalf("NSGo ui.RadiusSmall = %v, want 4", ui.RadiusSmall)
	}
	if RadiusNested != ui.RadiusSmall {
		t.Errorf("RadiusNested = %v, want NSGo ui.RadiusSmall (4)", RadiusNested)
	}
	if RadiusOverlay != 10 {
		t.Errorf("RadiusOverlay = %v, want 10", RadiusOverlay)
	}
	if RadiusPill != ui.RadiusFull {
		t.Errorf("RadiusPill = %v, want NSGo ui.RadiusFull", RadiusPill)
	}
	if RadiusWindowFallback != 15 {
		t.Errorf("RadiusWindowFallback = %v, want 15", RadiusWindowFallback)
	}
	// Same value, different role: RadiusControl must not be read as
	// ui.RadiusInset even though NSGo also values that at 8.
	if ui.RadiusInset != 8 {
		t.Fatalf("NSGo ui.RadiusInset = %v, want 8 (the collision this guards)", ui.RadiusInset)
	}
}

func TestSizes(t *testing.T) {
	for name, got := range map[string]struct {
		got  core.Points
		want core.Points
	}{
		"Control":        {Control, 32},
		"ControlCompact": {ControlCompact, 24},
		"Icon":           {Icon, 16.25},
		"TabRowHeight":   {TabRowHeight, 36},
		"TitleBarHeight": {TitleBarHeight, 40},
		"ResizeLine":     {ResizeLine, 2},
	} {
		if got.got != got.want {
			t.Errorf("%s = %v, want %v", name, got.got, got.want)
		}
	}
}

func TestTypography(t *testing.T) {
	if s := TypeWindowTitle; s.FontSize != 13 || s.LineHeight != 18 || s.FontWeight != core.FontWeightBold {
		t.Errorf("TypeWindowTitle = %v/%v/%v, want 13/18/Bold", s.FontSize, s.LineHeight, s.FontWeight)
	}
	if s := TypeTabTitle; s.FontSize != 13 || s.FontWeight != core.FontWeightMedium || s.LineHeight != 0 {
		t.Errorf("TypeTabTitle = %v/%v/%v, want 13/Medium/no line height", s.FontSize, s.FontWeight, s.LineHeight)
	}
	if s := TypeErrorTitle; s.FontSize != 15 || s.FontWeight != core.FontWeightMedium || s.LineHeight != 0 {
		t.Errorf("TypeErrorTitle = %v/%v/%v, want 15/Medium/no line height", s.FontSize, s.FontWeight, s.LineHeight)
	}
	if s := TypeHUD; s.FontSize != 13 || s.FontWeight != core.FontWeightSemibold ||
		s.FontFamily != ui.Mono || s.FontVariant != core.FontTabularNums {
		t.Errorf("TypeHUD = %v/%v/%q/%v, want 13/Semibold/mono/tabular", s.FontSize, s.FontWeight, s.FontFamily, s.FontVariant)
	}
	// The NSGo tokens xTTY reuses where they are already identical.
	if ui.TypeBody.FontSize != 13 || ui.TypeBody.LineHeight != 18 {
		t.Fatal("ui.TypeBody changed; the reuse assumptions in this package need rechecking")
	}
	if ui.TypeCaption.FontSize != 12 || ui.TypeTitle.FontSize != 15 {
		t.Fatal("ui.TypeCaption/ui.TypeTitle changed; the reuse assumptions in this package need rechecking")
	}
}

func TestMotionTokens(t *testing.T) {
	if MotionInstant != 0 || MotionFast != 120*time.Millisecond ||
		MotionBase != 180*time.Millisecond || MotionSlow != 220*time.Millisecond {
		t.Errorf("motion = %v/%v/%v/%v, want 0/120ms/180ms/220ms",
			MotionInstant, MotionFast, MotionBase, MotionSlow)
	}
	if EaseEnter != core.EaseOut || EaseExit != core.EaseIn || EaseMove != core.EaseInOut {
		t.Errorf("easings = %v/%v/%v, want core EaseOut/EaseIn/EaseInOut", EaseEnter, EaseExit, EaseMove)
	}
}

// transitions records what the helpers return for a scope built under
// env, evaluated during the build as a StyleFunc would read them.
func transitions(t *testing.T, env core.Environment) (state, fade, instant core.Transition) {
	t.Helper()
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		state = AppStateTransition(cx)
		fade = AppFade(cx, MotionBase)
		instant = AppFade(cx, MotionInstant)
		return core.View{Style: core.Style{Transition: state}}
	}, nsgotest.Environment(env))
	return state, fade, instant
}

func TestMotionHelpers(t *testing.T) {
	state, fade, instant := transitions(t, core.Environment{Idiom: core.IdiomDesktop})
	if state.Duration != MotionFast || state.Easing != EaseEnter ||
		state.Properties != core.TransitionBackground|core.TransitionBorder {
		t.Errorf("AppStateTransition = %+v, want 120ms EaseOut Background|Border", state)
	}
	if state.Properties&core.TransitionLayout != 0 {
		t.Errorf("AppStateTransition animates layout: %+v", state)
	}
	if fade.Duration != MotionBase || fade.Easing != EaseEnter || fade.Properties != core.TransitionOpacity {
		t.Errorf("AppFade(180ms) = %+v, want 180ms EaseOut Opacity only", fade)
	}
	if instant != (core.Transition{}) {
		t.Errorf("AppFade(0) = %+v, want the zero transition", instant)
	}
}

func TestMotionHelpersReducedMotion(t *testing.T) {
	state, fade, _ := transitions(t, core.Environment{Idiom: core.IdiomDesktop, ReduceMotion: true})
	if state != (core.Transition{}) {
		t.Errorf("AppStateTransition under reduced motion = %+v, want zero", state)
	}
	if fade != (core.Transition{}) {
		t.Errorf("AppFade under reduced motion = %+v, want zero", fade)
	}
}
