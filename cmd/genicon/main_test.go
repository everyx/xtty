package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateWritesSquarePNG(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "icon.svg")
	out := filepath.Join(dir, "nested", "Icon.png")
	if err := os.WriteFile(src, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8" viewBox="0 0 8 8"><rect width="8" height="8" fill="#1d242e"/></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(src, out); err != nil {
		t.Fatalf("generate: %v", err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode generated PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != iconSize || b.Dy() != iconSize {
		t.Fatalf("generated icon is %dx%d, want %dx%d", b.Dx(), b.Dy(), iconSize, iconSize)
	}
	if r, g, b, a := img.At(iconSize/2, iconSize/2).RGBA(); r != 0x1d1d || g != 0x2424 || b != 0x2e2e || a != 0xffff {
		t.Fatalf("center pixel = %#x %#x %#x %#x, want opaque #1d242e", r, g, b, a)
	}
}

func TestGenerateRejectsUnsupportedSVG(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "bad.svg")
	out := filepath.Join(dir, "Icon.png")
	if err := os.WriteFile(src, []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><text>x</text></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := generate(src, out); err == nil {
		t.Fatal("generate accepted SVG with <text>")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed generate left output: %v", err)
	}
}

// TestRepoIconMatchesExpectedAppearance pins the committed SVG's rasterized
// appearance: full 1024x1024 canvas, transparent margins matching the artwork's
// 8..120 x 16..112 tile at 8x, and the theme colors at each feature.
func TestRepoIconMatchesExpectedAppearance(t *testing.T) {
	out := filepath.Join(t.TempDir(), "Icon.png")
	if err := generate(filepath.Join("..", "..", "assets", "Icon.svg"), out); err != nil {
		t.Fatalf("generate repo icon: %v", err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode repo icon: %v", err)
	}
	if b := img.Bounds(); b.Dx() != iconSize || b.Dy() != iconSize {
		t.Fatalf("repo icon is %dx%d, want %dx%d", b.Dx(), b.Dy(), iconSize, iconSize)
	}
	minX, minY, maxX, maxY := iconSize, iconSize, 0, 0
	for y := range iconSize {
		for x := range iconSize {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x+1), max(maxY, y+1)
			}
		}
	}
	if minX != 64 || minY != 128 || maxX != 960 || maxY != 896 {
		t.Fatalf("icon artwork bounds = (%d,%d)-(%d,%d), want (64,128)-(960,896)", minX, minY, maxX, maxY)
	}
	for _, tc := range []struct {
		name string
		x, y int
		want color.RGBA
	}{
		{"transparent corner", 0, 0, color.RGBA{0, 0, 0, 0}},
		{"terminal background", 512, 512, color.RGBA{0x1d, 0x24, 0x2e, 0xff}},
		{"title bar", 512, 208, color.RGBA{0x39, 0x46, 0x5a, 0xff}},
		{"red light", 160, 208, color.RGBA{0xff, 0x5f, 0x57, 0xff}},
		{"yellow light", 240, 208, color.RGBA{0xfe, 0xbc, 0x2e, 0xff}},
		{"green light", 320, 208, color.RGBA{0x28, 0xc8, 0x40, 0xff}},
		{"prompt stroke", 210, 430, color.RGBA{0x7e, 0xe0, 0xa3, 0xff}},
		{"cursor", 500, 550, color.RGBA{0xc9, 0xd6, 0xe5, 0xff}},
	} {
		if got := pixelAt(img, tc.x, tc.y); got != tc.want {
			t.Errorf("%s at (%d,%d) = %v, want %v", tc.name, tc.x, tc.y, got, tc.want)
		}
	}
}

func pixelAt(img image.Image, x, y int) color.RGBA {
	r, g, b, a := img.At(x, y).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}
