// Command mkicon makes the app's icon files from the design: docs/icon.svg
// and its export docs/icon.png (a square PNG, edge to edge).
//
//	go run ./tools/mkicon -web web/src/assets/icon.svg
//	    the UI's icon (sidebar logo, favicon): the SVG without editor data
//	go run ./tools/mkicon -macos packaging/icon-macos.png
//	    the macOS icon: 1024 px, with the transparent margin of Apple's
//	    icon grid, so it is as big as other apps' icons in the Dock
//	go run ./tools/mkicon -syso cmd/voice-pack-manager
//	    the Windows icon, as resources the Go linker puts into the .exe
package main

import (
	"flag"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	src := flag.String("src", "docs/icon.png", "the icon design, a square PNG")
	svg := flag.String("svg", "docs/icon.svg", "the icon design as SVG, for -web")
	web := flag.String("web", "", "write the UI's SVG icon to this file")
	macos := flag.String("macos", "", "write the macOS icon PNG to this file")
	sysoDir := flag.String("syso", "", "write rsrc_windows_<arch>.syso files with the icon into this folder")
	arches := flag.String("arch", "amd64,arm64", "architectures for -syso")
	flag.Parse()
	if *web == "" && *macos == "" && *sysoDir == "" {
		flag.Usage()
		os.Exit(2)
	}

	if *web != "" {
		src, err := os.ReadFile(*svg)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(*web, []byte(webSVG(string(src))), 0o644); err != nil {
			log.Fatal(err)
		}
		if *macos == "" && *sysoDir == "" {
			return
		}
	}

	icon, err := load(*src)
	if err != nil {
		log.Fatal(err)
	}

	if *macos != "" {
		// Apple's grid: on a 1024 canvas the icon's square is 824 wide.
		canvas := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
		draw.Draw(canvas, image.Rect(100, 100, 924, 924), scale(icon, 824), image.Point{}, draw.Src)
		if err := writePNG(*macos, canvas); err != nil {
			log.Fatal(err)
		}
	}

	if *sysoDir != "" {
		res := iconResources(icon, []int{16, 24, 32, 48, 64, 128, 256})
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
	}
}

func load(name string) (image.Image, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if b := img.Bounds(); b.Dx() != b.Dy() {
		log.Printf("warning: %s is %dx%d, not square; it will be stretched", name, b.Dx(), b.Dy())
	}
	return img, nil
}

func writePNG(name string, img image.Image) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// scale shrinks (or grows) an image to size×size. Each target pixel is the
// average of the source area it covers, weighted by overlap and computed with
// premultiplied alpha, so edges stay smooth and transparent parts don't
// darken. Done in two passes, across and then down.
func scale(src image.Image, size int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	// Premultiplied RGBA as floats, 0..1.
	px := make([][4]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r, g, bl, a := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
			px[y*w+x] = [4]float64{float64(r) / 0xffff, float64(g) / 0xffff, float64(bl) / 0xffff, float64(a) / 0xffff}
		}
	}
	across := make([][4]float64, size*h)
	for y := 0; y < h; y++ {
		resample(px[y*w:(y+1)*w], 1, across[y*size:], 1, w, size)
	}
	out := make([][4]float64, size*size)
	for x := 0; x < size; x++ {
		resample(across[x:], size, out[x:], size, h, size)
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i, p := range out {
		a := p[3]
		if a <= 0 {
			continue
		}
		for c := 0; c < 3; c++ {
			img.Pix[i*4+c] = to8(p[c] / a)
		}
		img.Pix[i*4+3] = to8(a)
	}
	return img
}

// resample maps n source values (every stride-th of src) onto m target
// values (every dstStride-th of dst) by area averaging. When growing, it
// takes the nearest source value.
func resample(src [][4]float64, stride int, dst [][4]float64, dstStride, n, m int) {
	ratio := float64(n) / float64(m)
	for i := 0; i < m; i++ {
		lo, hi := float64(i)*ratio, float64(i+1)*ratio
		var sum [4]float64
		var total float64
		for j := int(lo); j < n && float64(j) < hi; j++ {
			wgt := min(hi, float64(j+1)) - max(lo, float64(j))
			if wgt <= 0 {
				continue
			}
			for c := range sum {
				sum[c] += src[j*stride][c] * wgt
			}
			total += wgt
		}
		for c := range sum {
			dst[i*dstStride][c] = sum[c] / total
		}
	}
}

func to8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(v*255 + 0.5)
}
