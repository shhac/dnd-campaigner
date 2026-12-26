package artist

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/image/draw"

	"github.com/shhac/dnd-campaigner/internal/art"
)

var lamplighter = art.Looks{People: "human", Sex: "man", Age: "old", Build: "stooped", Hair: "white", Skin: "pale", Clothes: "a long grey coat"}

// doll draws a head and body on green.
func doll(file string, w, h int) error {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.Color) { draw.Draw(im, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(im.Bounds(), color.NRGBA{G: 255, A: 255})
	fill(image.Rect(w*4/10, h/10, w*6/10, h*4/10), color.NRGBA{R: 200, G: 160, B: 130, A: 255})
	fill(image.Rect(w/4, h*4/10, w*3/4, h), color.NRGBA{R: 90, G: 90, B: 100, A: 255})
	return write(file, func(f io.Writer) error { return png.Encode(f, im) })
}

func TestSomeoneDrawnJoinsTheExtras(t *testing.T) {
	var attempts atomic.Int32
	a := Artist{Style: "STYLE", Stock: t.TempDir(), Paint: func(_ context.Context, job Job) error {
		mood := filepath.Base(job.Dir)
		if (mood == art.Neutral) == (job.From != "") {
			t.Errorf("%s was drawn from %q", mood, job.From)
		}
		switch {
		case mood == "sad":
			return errors.New("no")
		case mood == art.Neutral && attempts.Add(1) == 1:
			return doll(filepath.Join(job.Dir, "picture.png"), 600, 400) // lying down
		case mood == art.Neutral && (!strings.Contains(job.Prompt, "STYLE") || !strings.Contains(job.Prompt, "long grey coat")):
			t.Errorf("the prompt leaves out what matters:\n%s", job.Prompt)
		}
		return doll(filepath.Join(job.Dir, "picture.png"), 400, 600)
	}}
	id, err := a.Draw(t.Context(), lamplighter)
	if err != nil {
		t.Fatal(err)
	}
	gallery, err := art.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copied := gallery
	if err := gallery.Stock(a.Stock); err != nil {
		t.Fatal(err)
	}
	p, ok := copied.Extra(id)
	if !ok || attempts.Load() != 2 {
		t.Fatalf("%s isn't there, after %d attempts", id, attempts.Load())
	}
	if ids, close := copied.Suiting(lamplighter, func(string) bool { return false }); close != 1 || ids[0] != id {
		t.Errorf("nobody would find them again: %v", ids)
	}
	if math.Abs(p.Head.X-.5) > .01 || math.Abs(p.Head.Top-.035) > .01 {
		t.Errorf("the head is at %v", p.Head)
	}
	if moods := copied.MoodsOf(id, art.Usual); len(moods) != len(art.Moods)-1 {
		t.Errorf("one mood failed, and these are left: %v", moods)
	}
	if im, err := open(p.File); err != nil || im.Bounds() != image.Rect(0, 0, wide, tall) {
		t.Errorf("the picture is wrong: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(a.Stock, ".drawing-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSomebodyIsDrawnInOtherClothes(t *testing.T) {
	var fails atomic.Bool
	a := Artist{Paint: func(_ context.Context, job Job) error {
		if fails.Load() {
			return errors.New("no")
		}
		if filepath.Base(job.Dir) == art.Neutral && (!strings.Contains(job.Prompt, "a blue gown") || job.From == "") {
			t.Errorf("drawn from %q:\n%s", job.From, job.Prompt)
		}
		if err := usable(job.From); err != nil {
			t.Errorf("%s was drawn from something of the wrong shape: %v", filepath.Base(job.Dir), err)
		}
		return doll(filepath.Join(job.Dir, "picture.png"), 400, 600)
	}}
	picture, to := filepath.Join(t.TempDir(), "usual.png"), t.TempDir()
	if err := doll(picture, wide, tall); err != nil {
		t.Fatal(err)
	}
	f := art.Fitting{Face: "party/ossara", Picture: picture, Look: "worn-7", Clothes: "a blue gown", Shows: map[string]string{"hair": "red", "clothes": "a coat"}}
	if err := a.Outfit(t.Context(), f, to); err != nil {
		t.Fatal(err)
	}
	gallery, err := art.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := gallery.Dress(to); err != nil {
		t.Fatal(err)
	}
	p, ok := gallery.Of("ossara", "worn-7", "angry")
	if !ok || p.Shows["clothes"] != "a blue gown" || p.Shows["hair"] != "red" || f.Shows["clothes"] != "a coat" {
		t.Errorf("found %v: %+v", ok, p.Tags)
	}
	if owned := gallery.Wardrobe("ossara"); len(owned) != 0 {
		t.Errorf("it's in their wardrobe: %+v", owned)
	}
	fails.Store(true)
	f.Look = "worn-9"
	if err := a.Outfit(t.Context(), f, to); err == nil {
		t.Error("nothing was said of a drawing that failed")
	}
	if left, _ := filepath.Glob(filepath.Join(to, "*", "*", "*")); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
}

func TestNobodyIsHalfDrawn(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	a := Artist{Stock: t.TempDir(), Paint: func(_ context.Context, job Job) error {
		if job.From != "" {
			stop()
		}
		return doll(filepath.Join(job.Dir, "picture.png"), 400, 600)
	}}
	if _, err := a.Draw(ctx, lamplighter); err == nil {
		t.Error("the game stopped, but the drawing didn't")
	}
	if left, _ := os.ReadDir(a.Stock); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
