// Command genicon rasterizes the editable SVG app icon into the 1024x1024
// PNG that NSGo packages.
package main

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo/image/svg"
)

const (
	sourcePath = "assets/Icon.svg"
	outputPath = "build/Icon.png"
	iconSize   = 1024
)

func main() {
	if err := generate(sourcePath, outputPath); err != nil {
		fmt.Fprintln(os.Stderr, "genicon:", err)
		os.Exit(1)
	}
}

// generate rasterizes srcPath into a square PNG at outPath, creating parent
// directories and writing only after the PNG encodes successfully.
func generate(srcPath, outPath string) error {
	src, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", srcPath, err)
	}
	icon, err := svg.Rasterize(src, iconSize, iconSize)
	if err != nil {
		return fmt.Errorf("rasterize %s: %w", srcPath, err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, icon); err != nil {
		return fmt.Errorf("encode %s: %w", outPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(outPath), err)
	}
	if err := os.WriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}
