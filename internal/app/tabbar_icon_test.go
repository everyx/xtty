package app

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"xtty/internal/config"
)

// frameRect is b as an image rectangle.
func frameRect(b core.Bounds) image.Rectangle {
	return image.Rect(int(b.Origin.X), int(b.Origin.Y), int(b.Origin.X+b.Size.Width), int(b.Origin.Y+b.Size.Height))
}

// decodePNG decodes a capture, failing the test when it is not one.
func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode capture: %v", err)
	}
	return img
}

// distinctColors counts the colors in img's box b, which a button showing only
// its background has one of and one with a glyph has many.
func distinctColors(img image.Image, b image.Rectangle) int {
	seen := map[uint32]bool{}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			seen[uint32(r)<<16|uint32(g)<<8|uint32(bl)] = true
		}
	}
	return len(seen)
}

// TestTabBarIconsPaintOnFirstFrame reproduces the report that the tab bar's
// icons are missing when the window first opens: nsgo mounts icons that were
// parsed before the process has parsed any SVG as plain views with no
// drawing, and never redraws them. Each button must show its glyph on the
// first captured frame, before any pointer moves over it.
func TestTabBarIconsPaintOnFirstFrame(t *testing.T) {
	app, _ := start(t, config.Default())
	if nsgotest.Target() == "" {
		t.Skip("no pixels headless; run under nsgo test -target")
	}
	first := decodePNG(t, app.CapturePNG())
	for _, id := range []string{"tab-bar-toggle", "new-tab", "search-toggle"} {
		v := app.Find("id:" + id)
		if v == nil {
			t.Fatalf("%s is not shown", id)
		}
		// The icon is the button's only child: a canvas once it draws.
		if len(v.Children) == 0 || v.Children[0].Kind != nsgotest.KindCanvas || v.Children[0].Drawing == nil {
			t.Fatalf("%s's icon is not a drawn canvas", id)
		}
		n := distinctColors(first, frameRect(v.WindowFrame()))
		t.Logf("%s: %d colors in its first frame", id, n)
		if n < 2 {
			t.Errorf("%s shows no glyph on the first frame: %d colors", id, n)
		}
	}
}
