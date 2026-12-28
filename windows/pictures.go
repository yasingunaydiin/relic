package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"strings"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

var notAPicture = errors.New("This isn't a picture RELIC can read.")

func readPicture(d []byte) (image.Image, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(d))
	if err != nil || c.Width < 1 || c.Height < 1 {
		return nil, notAPicture
	}
	if c.Width*c.Height > 100_000_000 {
		return nil, errors.New("This picture is too big.")
	}
	i, _, err := image.Decode(bytes.NewReader(d))
	if err != nil {
		return nil, notAPicture
	}
	return i, nil
}
func canvas(w, h int, c color.Color) *image.NRGBA {
	r := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(r, r.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return r
}
func place(on *image.NRGBA, i image.Image, fill bool) {
	b, r := i.Bounds(), on.Bounds()
	x, y := float64(r.Dx())/float64(b.Dx()), float64(r.Dy())/float64(b.Dy())
	k := math.Min(x, y)
	if fill {
		k = math.Max(x, y)
	}
	w, h := int(math.Round(float64(b.Dx())*k)), int(math.Round(float64(b.Dy())*k))
	at := image.Pt((r.Dx()-w)/2, (r.Dy()-h)/2)
	draw.CatmullRom.Scale(on, image.Rect(at.X, at.Y, at.X+w, at.Y+h), i, b, draw.Over, nil)
}
func toPNG(i image.Image) []byte {
	var b bytes.Buffer
	if png.Encode(&b, i) != nil {
		return nil
	}
	return b.Bytes()
}

// Nearly square pictures fill the cover, others keep their edges.
func coverFrom(d []byte) ([]byte, error) {
	i, err := readPicture(d)
	if err != nil {
		return nil, err
	}
	c := canvas(512, 512, color.Black)
	ratio := float64(i.Bounds().Dx()) / float64(i.Bounds().Dy())
	place(c, i, ratio > 0.87 && ratio < 1.15)
	return toPNG(c), nil
}
func detailsFrom(d []byte) ([]byte, error) {
	i, err := readPicture(d)
	if err != nil {
		return nil, err
	}
	c := canvas(400, 300, color.Black)
	place(c, i, false)
	return toPNG(c), nil
}

var bold = func() *opentype.Font { f, _ := opentype.Parse(gobold.TTF); return f }()

// Writes text in the middle of a picture, in lines that fit.
func write(on *image.NRGBA, s string, size float64, room int) {
	f, err := opentype.NewFace(bold, &opentype.FaceOptions{Size: size, DPI: 72})
	if err != nil {
		return
	}
	defer f.Close()
	s = strings.Map(func(r rune) rune {
		if _, ok := f.GlyphAdvance(r); !ok {
			return -1
		}
		return r
	}, s)
	var lines []string
	line := ""
	for _, w := range strings.Fields(s) {
		next := strings.TrimSpace(line + " " + w)
		if line != "" && font.MeasureString(f, next).Ceil() > room {
			lines = append(lines, line)
			next = w
		}
		line = next
	}
	lines = append(lines, line)
	high := int(size * 1.2)
	if most := on.Bounds().Dy() * 6 / 7 / high; len(lines) > most {
		lines = lines[:most]
	}
	y := (on.Bounds().Dy()-high*len(lines))/2 + int(size*0.95)
	for i, l := range lines {
		w := font.MeasureString(f, l).Ceil()
		d := font.Drawer{Dst: on, Src: image.White, Face: f, Dot: fixed.P((on.Bounds().Dx()-w)/2, y+i*high)}
		d.DrawString(l)
	}
}
func emptyDetails(console string) []byte {
	c := canvas(400, 300, color.NRGBA{230, 0, 18, 255})
	write(c, console, 34, 370)
	return toPNG(c)
}
func emptyCover(title string) []byte {
	n := 7
	for _, r := range title {
		n = (n*31 + int(r)) & 0xFFFF
	}
	h := float64(n%360) / 60 // a colour of its own for every title
	x := func(k float64) uint8 {
		k = math.Mod(k+h, 6)
		return uint8(math.Round(255 * 0.55 * (1 - 0.55*math.Max(0, math.Min(1, math.Min(k, 4-k))))))
	}
	c := canvas(512, 512, color.NRGBA{x(5), x(3), x(1), 255})
	write(c, title, 52, 440)
	return toPNG(c)
}
