// Program genicon generates build/appicon.png (1024x1024) for Savepoint.
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	const size = 1024
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	bg := color.NRGBA{R: 18, G: 21, B: 30, A: 255}
	border := color.NRGBA{R: 46, G: 54, B: 74, A: 255}
	accent := color.NRGBA{R: 76, G: 141, B: 255, A: 255}
	accentInner := color.NRGBA{R: 138, G: 180, B: 255, A: 255}

	const cornerR = 180.0
	const pad = 48.0

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			fx, fy := float64(x), float64(y)
			if !inRoundedRect(fx, fy, pad, pad, size-2*pad, size-2*pad, cornerR) {
				continue
			}
			c := bg
			if !inRoundedRect(fx, fy, pad+16, pad+16, size-2*(pad+16), size-2*(pad+16), cornerR-16) {
				c = border
			}

			// Bold diamond savepoint glyph centered at (512, 512)
			dx := math.Abs(fx - 512)
			dy := math.Abs(fy - 512)
			if dx+dy <= 265 {
				c = accent
				if dx+dy <= 115 {
					c = accentInner
				}
			}
			img.SetNRGBA(x, y, c)
		}
	}

	_ = os.MkdirAll("build", 0o755)
	f, err := os.Create(filepath.Join("build", "appicon.png"))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func inRoundedRect(x, y, rx, ry, w, h, r float64) bool {
	if x < rx || x >= rx+w || y < ry || y >= ry+h {
		return false
	}
	cx, cy := x, y
	if x < rx+r {
		cx = rx + r
	} else if x > rx+w-r {
		cx = rx + w - r
	}
	if y < ry+r {
		cy = ry + r
	} else if y > ry+h-r {
		cy = ry + h - r
	}
	dx := x - cx
	dy := y - cy
	return dx*dx+dy*dy <= r*r
}
