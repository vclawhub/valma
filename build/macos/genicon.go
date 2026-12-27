// genicon.go — generate the Valma iconset (all macOS icon_*.png sizes) with
// zero dependencies: stdlib image/png + a hand-rolled box-filter downscaler.
//
// Design: rounded-square plate, vertical navy→blue gradient, thick white "V"
// drawn as two capsule strokes. Run: go run genicon.go -out <iconsetdir>
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const base = 1024

var (
	bgTop    = color.RGBA{0x0e, 0x15, 0x26, 0xff} // deep navy
	bgBottom = color.RGBA{0x17, 0x41, 0xc9, 0xff} // accent blue
	vein     = color.RGBA{0xf8, 0xfa, 0xfc, 0xff} // near-white
)

func inRoundedRect(x, y, size, radius float64) bool {
	if x < 0 || y < 0 || x >= size || y >= size {
		return false
	}
	r := radius
	cx := math.Min(math.Max(x, r), size-r)
	cy := math.Min(math.Max(y, r), size-r)
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r || (x >= r && x <= size-r) || (y >= r && y <= size-r)
}

func lerp(a, b uint8, t float64) uint8 {
	return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t))
}

func render(size int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	s := float64(size)
	radius := 0.225 * s // ~22% corner radius, macOS-style plate

	// gradient plate + rounded-corner alpha
	for y := range size {
		for x := range size {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if !inRoundedRect(fx, fy, s, radius) {
				continue
			}
			t := fy / s
			c := color.RGBA{
				R: lerp(bgTop.R, bgBottom.R, t),
				G: lerp(bgTop.G, bgBottom.G, t),
				B: lerp(bgTop.B, bgBottom.B, t),
				A: 0xff,
			}
			img.SetRGBA(x, y, c)
		}
	}

	// white "V": two capsule strokes (thick segments rendered as discs)
	stroke := 0.115 * s // stroke thickness
	pts := [][4]float64{
		{0.215 * s, 0.24 * s, 0.5 * s, 0.78 * s},  // down-right stroke
		{0.5 * s, 0.78 * s, 0.785 * s, 0.24 * s}, // up-right stroke
	}
	for _, seg := range pts {
		x0, y0 := seg[0], seg[1]
		x1, y1 := seg[2], seg[3]
		steps := int(s * 4)
		for i := range steps + 1 {
			t := float64(i) / float64(steps)
			cx := x0 + (x1-x0)*t
			cy := y0 + (y1-y0)*t
			r := stroke / 2
			lo, hi := int(math.Floor(cx-r)), int(math.Ceil(cx+r))
			loY, hiY := int(math.Floor(cy-r)), int(math.Ceil(cy+r))
			for yy := max(loY, 0); yy <= hiY; yy++ {
				for xx := max(lo, 0); xx <= hi; xx++ {
					if xx >= size || yy >= size {
						continue
					}
					dx, dy := float64(xx)+0.5-cx, float64(yy)+0.5-cy
					if dx*dx+dy*dy <= r*r {
						img.SetRGBA(xx, yy, vein)
					}
				}
			}
		}
	}
	return img
}

// boxDownscale average-pools src (must be an integer multiple of dst).
func boxDownscale(src *image.RGBA, dstSize int) *image.RGBA {
	f := src.Bounds().Dx() / dstSize
	dst := image.NewRGBA(image.Rect(0, 0, dstSize, dstSize))
	for dy := range dstSize {
		for dx := range dstSize {
			var rs, gs, bs, as, n uint64
			for yy := range f {
				for xx := range f {
					r, g, b, a := src.At(dx*f+xx, dy*f+yy).RGBA()
					rs += uint64(r >> 8)
					gs += uint64(g >> 8)
					bs += uint64(b >> 8)
					as += uint64(a >> 8)
					n++
				}
			}
			dst.SetRGBA(dx, dy, color.RGBA{
				R: uint8(rs / n), G: uint8(gs / n), B: uint8(bs / n), A: uint8(as / n),
			})
		}
	}
	return dst
}

func main() {
	out := flag.String("out", "Valma.iconset", "iconset output directory")
	flag.Parse()
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	baseImg := render(base)
	sizes := []struct{ name string; px int }{
		{"icon_16x16.png", 16}, {"icon_16x16@2x.png", 32},
		{"icon_32x32.png", 32}, {"icon_32x32@2x.png", 64},
		{"icon_128x128.png", 128}, {"icon_128x128@2x.png", 256},
		{"icon_256x256.png", 256}, {"icon_256x256@2x.png", 512},
		{"icon_512x512.png", 512}, {"icon_512x512@2x.png", 1024},
	}
	for _, sz := range sizes {
		var img image.Image = baseImg
		if sz.px != base {
			img = boxDownscale(baseImg, sz.px)
		}
		f, err := os.Create(filepath.Join(*out, sz.name))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := png.Encode(f, img); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		f.Close()
		fmt.Println("wrote", sz.name, sz.px)
	}
}
