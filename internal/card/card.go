// Package card draws a result as a picture that is ready to post.
package card

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
)

const (
	width, height = 1200, 675 // The shape that social networks show in full.
	artSize       = 620
	margin        = (height - artSize) / 2
	left          = margin + artSize + 44
	right         = width - 48
	address       = "github.com/akram-jemal/lynceus"
)

//go:embed watchman.png
var artwork []byte

var (
	ink    = color.RGBA{0x0b, 0x0b, 0x0b, 0xff}
	paper  = color.RGBA{0xff, 0xff, 0xff, 0xff}
	soft   = color.RGBA{0xb4, 0xb4, 0xb4, 0xff}
	faint  = color.RGBA{0x55, 0x55, 0x55, 0xff}
	green  = color.RGBA{0x5b, 0xe3, 0xb0, 0xff}
	amber  = color.RGBA{0xf4, 0xc8, 0x6a, 0xff}
	red    = color.RGBA{0xff, 0x7a, 0x85, 0xff}
	assets = sync.OnceValues(load)
)

type loaded struct {
	art           image.Image
	bold, regular *opentype.Font
}

func load() (l loaded, err error) {
	if l.art, err = png.Decode(bytes.NewReader(artwork)); err != nil {
		return l, err
	}
	if l.bold, err = opentype.Parse(gobold.TTF); err != nil {
		return l, err
	}
	l.regular, err = opentype.Parse(goregular.TTF)
	return l, err
}

// Write draws the report as a PNG. It holds only the verdicts: no addresses
// and none of the evidence, so that it is safe to post.
func Write(w io.Writer, r report.Report) error {
	a, err := assets()
	if err != nil {
		return err
	}
	c := canvas{image.NewRGBA(image.Rect(0, 0, width, height)), a, map[style]font.Face{}}
	draw.Draw(c, c.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	draw.Draw(c, image.Rect(margin, margin, margin+artSize, margin+artSize), a.art, image.Point{}, draw.Src)
	if len(r.Results) == 1 {
		c.site(r.Results[0])
	} else {
		c.network(r)
	}
	c.text(address, a.regular, 21, left, height-margin-8, soft)
	return png.Encode(w, c.RGBA)
}

// Save writes the picture to a folder and returns its path.
func Save(dir string, r report.Report) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "lynceus-"+r.Created.Format("2006-01-02-150405")+".png")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err := Write(f, r); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

type style struct {
	font *opentype.Font
	size float64
}

type canvas struct {
	*image.RGBA
	loaded
	faces map[style]font.Face
}

// site shows one website's verdict and the point where the path breaks.
func (c canvas) site(r diagnose.Result) {
	y := 132
	c.fit(diagnose.Target{Host: r.Host, Port: r.Port}.Addr(), c.regular, 34, y, 1, soft)
	tone := tint(r.Verdict.Code.Group())
	y = c.fit(r.Verdict.Title, c.bold, 64, y+82, 3, tone)
	sure := map[diagnose.Confidence]string{diagnose.Proven: "Proven", diagnose.Likely: "Likely", diagnose.Unsure: "Not certain"}[r.Verdict.Confidence]
	c.text(sure, c.bold, 26, left, y+46, paper)
	c.path(r.Steps, 500)
}

// path draws the route from this computer to the page.
func (c canvas) path(steps []diagnose.Step, y int) {
	const radius = 9
	gap := (right - left - 2*radius) / len(steps)
	x := left + radius
	c.dot(x, y, radius, paper)
	c.text("You", c.regular, 20, x-radius, y+42, soft)
	for _, s := range steps {
		tone := faint
		switch s.Status {
		case diagnose.Pass:
			tone = green
		case diagnose.Warn:
			tone = amber
		case diagnose.Fail:
			tone = red
		}
		end := x + gap
		stop := end - radius - 6
		if s.Status == diagnose.Fail {
			stop = x + gap/2 // The line ends where the connection does.
		}
		if s.Outside { // Dashed, as in the app: this only worked by another route.
			for at := x + radius + 6; at < stop; at += 14 {
				c.box(at, y-2, min(at+8, stop), y+2, tone)
			}
		} else {
			c.box(x+radius+6, y-2, stop, y+2, tone)
		}
		x = end
		if s.Status == diagnose.Fail {
			c.cross(x, y, radius, tone)
		} else {
			c.dot(x, y, radius, tone)
		}
		label := s.ID.Label()
		c.text(label, c.regular, 20, min(x-c.measure(label, c.regular, 20)/2, right-c.measure(label, c.regular, 20)), y+42, soft)
	}
}

// network shows the grade and which sites are blocked.
func (c canvas) network(r report.Report) {
	totals := report.Count(r.Results)
	c.fit(r.Label, c.regular, 34, 132, 1, soft)
	y, headline := 214, fmt.Sprintf("%d of %d sites blocked", totals.Blocked, len(r.Results))
	if totals.Blocked == 0 {
		headline = fmt.Sprintf("%d of %d sites open", totals.Open, len(r.Results))
	}
	tone := green
	switch r.Grade.Letter {
	case "C", "D":
		tone = amber
	case "F":
		tone = red
	}
	if r.Grade.Letter != "" {
		c.text(r.Grade.Letter, c.bold, 170, left-6, 290, tone)
		x := left + c.measure(r.Grade.Letter, c.bold, 170) + 18
		c.text("Network", c.regular, 30, x, 226, soft)
		c.text("grade", c.regular, 30, x, 264, soft)
		y = 362
	}
	y = c.fit(headline, c.bold, 40, y, 2, paper)
	if by := report.Filters(r.Results); len(by) > 0 {
		y = c.fit("Filter: "+strings.Join(by, ", "), c.regular, 27, y+46, 1, soft)
	}
	var names []string
	for _, one := range r.Results {
		if one.Verdict.Code.Group() == diagnose.GroupBlocked {
			names = append(names, strings.TrimPrefix(one.Name, "www."))
		}
	}
	const shown = 3
	y += 12
	for i, name := range names {
		if i == shown || y+38 > height-margin-50 {
			c.text(fmt.Sprintf("+%d more", len(names)-i), c.regular, 25, left, y+38, soft)
			break
		}
		y += 38
		c.cross(left+8, y-8, 6, red)
		c.text(c.cut(name, c.regular, 25, right-left-30), c.regular, 25, left+30, y, paper)
	}
}

func tint(g diagnose.Group) color.RGBA {
	switch g {
	case diagnose.GroupOpen:
		return green
	case diagnose.GroupBlocked:
		return red
	}
	return amber
}

func (c canvas) face(f *opentype.Font, size float64) font.Face {
	key := style{f, size}
	if c.faces[key] == nil {
		// The only possible error is a size that is not positive.
		c.faces[key], _ = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	}
	return c.faces[key]
}

func (c canvas) measure(s string, f *opentype.Font, size float64) int {
	return font.MeasureString(c.face(f, size), s).Ceil()
}

func (c canvas) text(s string, f *opentype.Font, size float64, x, y int, tone color.Color) {
	d := font.Drawer{Dst: c.RGBA, Src: image.NewUniform(tone), Face: c.face(f, size), Dot: fixed.P(x, y)}
	d.DrawString(s)
}

// fit draws text in the right column on at most the given number of lines. It
// shrinks long text down to two thirds before cutting it. It returns the
// baseline of the last line.
func (c canvas) fit(s string, f *opentype.Font, size float64, y, most int, tone color.Color) int {
	room := right - left
	lines := c.wrap(s, f, size, room)
	for smallest := size * 2 / 3; size > smallest && !c.fits(lines, f, size, room, most); lines = c.wrap(s, f, size, room) {
		size -= 2
	}
	if len(lines) > most {
		lines = append(lines[:most-1:most-1], strings.Join(lines[most-1:], " "))
	}
	for i, line := range lines {
		if i > 0 {
			y += int(size * 1.12)
		}
		c.text(c.cut(line, f, size, room), f, size, left, y, tone)
	}
	return y
}

func (c canvas) fits(lines []string, f *opentype.Font, size float64, room, most int) bool {
	for _, line := range lines {
		if c.measure(line, f, size) > room {
			return false
		}
	}
	return len(lines) <= most
}

func (c canvas) wrap(s string, f *opentype.Font, size float64, room int) []string {
	var lines []string
	for _, word := range strings.Fields(s) {
		if n := len(lines); n > 0 && c.measure(lines[n-1]+" "+word, f, size) <= room {
			lines[n-1] += " " + word
		} else {
			lines = append(lines, word)
		}
	}
	return lines
}

func (c canvas) cut(s string, f *opentype.Font, size float64, room int) string {
	if c.measure(s, f, size) <= room {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && c.measure(string(r)+"…", f, size) > room {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (c canvas) box(x0, y0, x1, y1 int, tone color.Color) {
	draw.Draw(c, image.Rect(x0, y0, x1, y1), image.NewUniform(tone), image.Point{}, draw.Src)
}

// shape fills an outline given around a center.
func (c canvas) shape(x, y int, tone color.Color, outline func(z *vector.Rasterizer, center float32)) {
	const half = 16
	z := vector.NewRasterizer(2*half, 2*half)
	outline(z, half)
	z.Draw(c, image.Rect(x-half, y-half, x+half, y+half), image.NewUniform(tone), image.Point{})
}

func (c canvas) dot(x, y, radius int, tone color.Color) {
	c.shape(x, y, tone, func(z *vector.Rasterizer, m float32) {
		r := float32(radius)
		k := r * 0.5523 // makes four curves into a circle
		z.MoveTo(m+r, m)
		z.CubeTo(m+r, m+k, m+k, m+r, m, m+r)
		z.CubeTo(m-k, m+r, m-r, m+k, m-r, m)
		z.CubeTo(m-r, m-k, m-k, m-r, m, m-r)
		z.CubeTo(m+k, m-r, m+r, m-k, m+r, m)
		z.ClosePath()
	})
}

func (c canvas) cross(x, y, radius int, tone color.Color) {
	c.shape(x, y, tone, func(z *vector.Rasterizer, m float32) {
		r, t := float32(radius), float32(radius)/4
		for _, side := range []float32{1, -1} {
			z.MoveTo(m-r-t*side, m-r*side+t)
			z.LineTo(m-r+t*side, m-r*side-t)
			z.LineTo(m+r+t*side, m+r*side-t)
			z.LineTo(m+r-t*side, m+r*side+t)
			z.ClosePath()
		}
	})
}
