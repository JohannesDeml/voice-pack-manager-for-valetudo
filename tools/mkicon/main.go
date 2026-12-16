// Command mkicon draws the app icon: the speaker of the UI's logo, white on a
// blue rounded square, with the margins macOS icons have. It writes a PNG of
// the given size, or with -syso the icon as Windows resources for the Go
// linker.
//
//	go run ./tools/mkicon -size 1024 -o packaging/icon.png
//	go run ./tools/mkicon -syso cmd/voice-pack-manager
package main

import (
	"flag"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	size := flag.Int("size", 1024, "width and height in pixels")
	out := flag.String("o", "icon.png", "output file")
	sysoDir := flag.String("syso", "", "write rsrc_windows_<arch>.syso files with the icon into this folder instead")
	arches := flag.String("arch", "amd64,arm64", "architectures for -syso")
	flag.Parse()

	if *sysoDir != "" {
		res := iconResources([]int{16, 24, 32, 48, 64, 128, 256})
		for _, arch := range strings.Split(*arches, ",") {
			m, ok := machines[arch]
			if !ok {
				log.Fatalf("unknown architecture %q", arch)
			}
			file := filepath.Join(*sysoDir, "rsrc_windows_"+arch+".syso")
			if err := os.WriteFile(file, syso(res, m), 0o644); err != nil {
				log.Fatal(err)
			}
		}
		return
	}

	img := render(*size)
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

type vec struct{ x, y float64 }

func sub(a, b vec) vec                { return vec{a.x - b.x, a.y - b.y} }
func dot(a, b vec) float64            { return a.x*b.x + a.y*b.y }
func length(a vec) float64            { return math.Hypot(a.x, a.y) }
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// Shapes are signed distance functions in a 1024×1024 design space:
// negative inside, positive outside.

func roundedRect(p, center, half vec, r float64) float64 {
	q := vec{math.Abs(p.x-center.x) - half.x + r, math.Abs(p.y-center.y) - half.y + r}
	outside := length(vec{math.Max(q.x, 0), math.Max(q.y, 0)})
	return outside + math.Min(math.Max(q.x, q.y), 0) - r
}

func segment(p, a, b vec) float64 {
	pa, ba := sub(p, a), sub(b, a)
	h := clamp(dot(pa, ba)/dot(ba, ba), 0, 1)
	return length(sub(pa, vec{ba.x * h, ba.y * h}))
}

// polygon is the distance to a convex or concave polygon.
func polygon(p vec, pts []vec) float64 {
	d := math.Inf(1)
	inside := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		a, b := pts[i], pts[j]
		d = math.Min(d, segment(p, a, b))
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			inside = !inside
		}
	}
	if inside {
		return -d
	}
	return d
}

// arc is a stroke along a circle around c with radius r, between the angles
// ±span (radians, opening to the right), with round caps.
func arc(p, c vec, r, span, width float64) float64 {
	v := sub(p, c)
	ang := math.Atan2(v.y, v.x)
	if math.Abs(ang) <= span {
		return math.Abs(length(v)-r) - width/2
	}
	end := func(s float64) vec { return vec{c.x + r*math.Cos(s), c.y + r*math.Sin(s)} }
	return math.Min(length(sub(p, end(span))), length(sub(p, end(-span)))) - width/2
}

var (
	blue  = color.NRGBA{0x1d, 0x6f, 0xe0, 0xff}
	white = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := 1024 / float64(size)
	const ss = 4 // supersampling per axis
	// Speaker: a box and a cone, then two sound waves.
	speaker := []vec{{250, 420}, {370, 420}, {530, 290}, {530, 734}, {370, 604}, {250, 604}}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var bg, fg float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					p := vec{(float64(x) + (float64(sx)+0.5)/ss) * scale, (float64(y) + (float64(sy)+0.5)/ss) * scale}
					if roundedRect(p, vec{512, 512}, vec{412, 412}, 185) <= 0 {
						bg++
						d := polygon(p, speaker) - 18 // rounded corners
						d = math.Min(d, arc(p, vec{540, 512}, 110, 0.85, 56))
						d = math.Min(d, arc(p, vec{540, 512}, 230, 0.85, 56))
						if d <= 0 {
							fg++
						}
					}
				}
			}
			n := float64(ss * ss)
			if bg == 0 {
				continue
			}
			a := bg / n
			f := fg / math.Max(bg, 1)
			c := color.NRGBA{
				R: uint8(float64(blue.R)*(1-f) + float64(white.R)*f),
				G: uint8(float64(blue.G)*(1-f) + float64(white.G)*f),
				B: uint8(float64(blue.B)*(1-f) + float64(white.B)*f),
				A: uint8(255 * a),
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}
