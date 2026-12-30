// Command icons-gen draws the icons of tools.exe from the Font Awesome Free
// "screwdriver-wrench" glyph (CC BY 4.0) into ../*.png, for go-winres.
//
//	cd winres\icons-gen; go run .
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

const (
	orange = "#FF8C00"
	navy   = "#1F3A5F"
	white  = "#FFFFFF"
	black  = "#1A1A1A"
)

// Small icon sizes of the notification area at 100, 125, 150 and 200 % scale.
var traySizes = []int{16, 20, 24, 32}

func main() {
	src, err := os.ReadFile("screwdriver-wrench.svg")
	if err != nil {
		log.Fatal(err)
	}
	m := regexp.MustCompile(`<path d="([^"]+)"`).FindSubmatch(src)
	if m == nil {
		log.Fatal("no path in screwdriver-wrench.svg")
	}
	glyph := string(m[1])

	write("../app.png", draw256(glyph))
	for _, theme := range []struct{ name, color string }{{"d", white}, {"l", black}} {
		for _, keep := range []bool{false, true} {
			for _, flash := range []bool{false, true} {
				for _, n := range traySizes {
					name := fmt.Sprintf("../tray_%s%s%s_%d.png", theme.name, bit(keep), bit(flash), n)
					write(name, trayIcon(glyph, n, theme.color, keep, flash))
				}
			}
		}
	}
}

func bit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// layout returns the border width, the corner radius and the glyph inset.
func layout(n int) (border, radius, inset float64) {
	f := float64(n)
	border = f / 12
	return border, f * 0.22, border + f/16
}

func frame(n int, background string) string {
	b, radius, _ := layout(n)
	f := float64(n)
	var s strings.Builder
	if background != "" {
		fmt.Fprintf(&s, `<rect x="0" y="0" width="%d" height="%d" rx="%g" ry="%g" fill="%s"/>`, n, n, radius, radius, background)
	}
	fmt.Fprintf(&s, `<rect x="%g" y="%g" width="%g" height="%g" rx="%g" ry="%g" fill="none" stroke="%s" stroke-width="%g"/>`,
		b/2, b/2, f-b, f-b, radius-b/2, radius-b/2, orange, b)
	return s.String()
}

func glyphSVG(glyph string, n int, fill string) string {
	_, _, inset := layout(n)
	return fmt.Sprintf(`<g transform="translate(%g %g) scale(%g)"><path d="%s" fill="%s"/></g>`,
		inset, inset, (float64(n)-2*inset)/512, glyph, fill)
}

// trayIcon draws the glyph filled (keep-awake active) or hollow (stopped),
// with the orange border while FlashAlert is active.
func trayIcon(glyph string, n int, fill string, filled, border bool) *image.RGBA {
	img := render(n, glyphSVG(glyph, n, fill))
	if !filled {
		hollow(img, math.Max(1, float64(n)/16))
	}
	if border {
		draw.Draw(img, img.Bounds(), render(n, frame(n, "")), image.Point{}, draw.Over)
	}
	return img
}

func draw256(glyph string) *image.RGBA {
	img := render(256, frame(256, navy))
	draw.Draw(img, img.Bounds(), render(256, glyphSVG(glyph, 256, white)), image.Point{}, draw.Over)
	return img
}

func render(n int, body string) *image.RGBA {
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d">%s</svg>`, n, n, n, n, body)
	ic, err := oksvg.ReadIconStream(strings.NewReader(svg))
	if err != nil {
		log.Fatal(err)
	}
	ic.SetTarget(0, 0, float64(n), float64(n))
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	ic.Draw(rasterx.NewDasher(n, n, rasterx.NewScannerGV(n, n, img, img.Bounds())), 1)
	return img
}

// hollow keeps a ring of about width pixels along the edge of the shape: each
// pixel loses the smallest alpha found within width around it.
func hollow(img *image.RGBA, width float64) {
	n := img.Bounds().Dx()
	alpha := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= n || y >= n {
			return 0
		}
		return float64(img.RGBAAt(x, y).A) / 255
	}
	r := int(math.Ceil(width))
	out := image.NewRGBA(img.Bounds())
	for y := range n {
		for x := range n {
			c := img.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			inner := 1.0
			for dy := -r; dy <= r; dy++ {
				for dx := -r; dx <= r; dx++ {
					if math.Hypot(float64(dx), float64(dy)) <= width+0.01 {
						inner = math.Min(inner, alpha(x+dx, y+dy))
					}
				}
			}
			k := 1 - inner
			// Premultiplied colors: every channel scales with alpha.
			out.SetRGBA(x, y, color.RGBA{uint8(float64(c.R) * k), uint8(float64(c.G) * k), uint8(float64(c.B) * k), uint8(float64(c.A) * k)})
		}
	}
	copy(img.Pix, out.Pix)
}

func write(path string, img *image.RGBA) {
	out, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer out.Close()
	if err := png.Encode(out, img); err != nil {
		log.Fatal(err)
	}
}
