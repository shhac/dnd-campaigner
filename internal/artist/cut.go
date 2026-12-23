package artist

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/png" // what is drawn arrives as PNG
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"

	"github.com/shhac/dnd-campaigner/internal/art"
)

// Everybody stands on the bottom edge of a picture this size, and fills this
// much of its height, so that people are the same size on the page.
const (
	wide, tall = 1000, 1140
	height     = 1100
	quality    = 86
	solid      = 128 // an alpha that counts as part of the figure
)

func open(file string) (*image.NRGBA, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	im, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), im, im.Bounds().Min, draw.Src)
	return out, nil
}

func write(file string, encode func(io.Writer) error) error {
	f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(encode(f), f.Close())
}

// usable says whether a drawing can be cut out: upright, on plain green, with a
// person in it.
func usable(file string) error {
	im, err := open(file)
	if err != nil {
		return err
	}
	b := im.Bounds()
	if b.Dy()*10 < b.Dx()*12 {
		return fmt.Errorf("the drawing is %d by %d, not upright", b.Dx(), b.Dy())
	}
	green, corners := 0, true
	for y := b.Min.Y; y < b.Max.Y; y += 4 {
		for x := b.Min.X; x < b.Max.X; x += 4 {
			r, g, bl := rgb(im, x, y)
			if is := g-max(r, bl) > 90; is {
				green++
			} else if y < b.Min.Y+12 && (x < b.Min.X+12 || x >= b.Max.X-12) {
				corners = false
			}
		}
	}
	share := float64(green*16) / float64(b.Dx()*b.Dy())
	if !corners || share < .15 || share > .85 {
		return fmt.Errorf("the backdrop isn't plain green (%.0f%% is)", share*100)
	}
	return nil
}

func rgb(im *image.NRGBA, x, y int) (r, g, b float64) {
	c := im.NRGBAAt(x, y)
	return float64(c.R), float64(c.G), float64(c.B)
}

// key takes away the green.
func key(im *image.NRGBA) *image.RGBA {
	b := im.Bounds()
	out := image.NewRGBA(b)
	for y := range b.Dy() {
		for x := range b.Dx() {
			r, g, bl := rgb(im, x, y)
			alpha := 1 - min(max((g-max(r, bl)-20)/95, 0), 1)
			if alpha < .06 {
				alpha = 0
			}
			out.Set(x, y, color.NRGBA{R: uint8(r), G: uint8(min(g, max(r, bl))), B: uint8(bl), A: uint8(math.Round(alpha * 255))})
		}
	}
	return out
}

// figure is where somebody is in a picture: from the top of their head to its
// lower edge, and the middle of them there.
type figure struct {
	top, foot int
	middle    float64
}

func find(im *image.RGBA) (figure, error) {
	f := figure{top: -1}
	b := im.Bounds()
	for y := range b.Dy() {
		n := 0
		for x := range b.Dx() {
			if im.RGBAAt(x, y).A > solid {
				n++
			}
		}
		if n <= 4 {
			continue
		}
		if f.top < 0 {
			f.top = y
		}
		f.foot = y + 1
	}
	if f.foot-f.top < b.Dy()/4 {
		return f, errors.New("nobody is in the drawing")
	}
	left, right := b.Dx(), 0
	for y := f.foot - f.foot/8; y < f.foot; y++ {
		for x := range b.Dx() {
			if im.RGBAAt(x, y).A > solid {
				left, right = min(left, x), max(right, x)
			}
		}
	}
	f.middle = float64(left+right) / 2
	return f, nil
}

// cutOut writes everybody's pictures to a folder, all on the scale of the
// neutral one, and says where the head is in each.
func cutOut(drawn map[string]string, to string) (map[string]art.Head, error) {
	first, err := open(drawn[art.Neutral])
	if err != nil {
		return nil, err
	}
	base, err := find(key(first))
	if err != nil {
		return nil, err
	}
	scale := height / float64(base.foot-base.top)
	var (
		wait  sync.WaitGroup
		mu    sync.Mutex
		heads = map[string]art.Head{}
		wrong error
	)
	for mood, file := range drawn {
		wait.Go(func() {
			at, err := cutOne(file, filepath.Join(to, mood+".webp"), first.Bounds().Dx(), scale)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				wrong = errors.Join(wrong, fmt.Errorf("%s: %w", mood, err))
				return
			}
			heads[mood] = at
		})
	}
	wait.Wait()
	return heads, wrong
}

func cutOne(from, to string, width int, scale float64) (art.Head, error) {
	raw, err := open(from)
	if err != nil {
		return art.Head{}, err
	}
	out, err := place(key(raw), scale*float64(width)/float64(raw.Bounds().Dx()))
	if err != nil {
		return art.Head{}, err
	}
	return head(out), write(to, func(w io.Writer) error {
		return webp.Encode(w, out, webp.Options{Quality: quality, Method: webp.DefaultMethod})
	})
}

// place stands a figure in the middle of the bottom edge.
func place(im *image.RGBA, scale float64) (*image.RGBA, error) {
	f, err := find(im)
	if err != nil {
		return nil, err
	}
	scale *= min(1, (tall-6)/(float64(f.foot-f.top)*scale))
	b := im.Bounds()
	x, y := int(math.Round(wide/2-f.middle*scale)), int(math.Round(tall-float64(f.foot)*scale))
	out := image.NewRGBA(image.Rect(0, 0, wide, tall))
	draw.CatmullRom.Scale(out, image.Rect(x, y, x+int(math.Round(float64(b.Dx())*scale)), y+int(math.Round(float64(b.Dy())*scale))), im, b, draw.Src, nil)
	return out, nil
}

// head finds the top of the head and the middle of what is just below it.
func head(im *image.RGBA) art.Head {
	top := 0
	for ; top < tall; top++ {
		if left, right := span(im, top, 0, wide); right >= left {
			break
		}
	}
	left, right := span(im, top, 0, wide)
	middle := (left + right) / 2
	covered := func(x int) bool {
		n := 0
		for y := top + 40; y < min(top+190, tall); y++ {
			if im.RGBAAt(x, y).A > solid {
				n++
			}
		}
		return n > 75
	}
	left, right = middle, middle
	for left > 0 && covered(left-1) {
		left--
	}
	for right < wide-1 && covered(right+1) {
		right++
	}
	return art.Head{X: round(float64(left+right) / 2 / wide), Top: round(float64(top) / tall)}
}

func span(im *image.RGBA, y, from, to int) (left, right int) {
	left, right = to, from-1
	for x := from; x < to; x++ {
		if im.RGBAAt(x, y).A > solid {
			left, right = min(left, x), max(right, x)
		}
	}
	return left, right
}

func round(f float64) float64 { return math.Round(f*1000) / 1000 }

// reference keeps the drawing the others were made from, untouched.
func reference(from, to string) error {
	im, err := open(from)
	if err != nil {
		return err
	}
	return write(to, func(w io.Writer) error {
		return webp.Encode(w, im, webp.Options{Quality: 90, Method: webp.DefaultMethod})
	})
}
