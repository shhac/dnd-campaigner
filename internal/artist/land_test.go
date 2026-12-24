package artist

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestAPlaceIsDrawnAndThenLitAgain(t *testing.T) {
	var prompts []string
	a := Artist{Land: "LAND", Stock: t.TempDir()}
	a.Paint = func(_ context.Context, job Job) error {
		prompts = append(prompts, job.Prompt)
		w := 1600
		if len(prompts) == 1 {
			w = 900 // too narrow, so it's drawn again
		}
		if job.From != "" {
			if _, err := open(job.From); err != nil || filepath.Ext(job.From) != ".png" {
				t.Errorf("lit from %s: %v", job.From, err)
			}
		}
		return doll(filepath.Join(job.Dir, "picture.png"), w, 1000)
	}
	gallery, err := art.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.Place(t.Context(), art.Scene{Sort: "a cramped cobbler's shop", What: "Boots to the ceiling.", Light: game.Day})
	if err != nil || gallery.Stock(a.Stock) != nil {
		t.Fatal(err)
	}
	p, ok := gallery.Place(id)
	if !ok || !p.Stocked || !slices.Equal(p.Lights, []string{game.Day}) || !strings.HasPrefix(id, "a-cramped-cobbler-s-shop-") {
		t.Fatalf("%s is %+v", id, p)
	}
	if len(prompts) != 2 || !strings.Contains(prompts[1], "LAND") || !strings.Contains(prompts[1], "Boots to the ceiling.") {
		t.Errorf("drawn from %q", prompts)
	}
	if im, err := open(p.File(game.Day)); err != nil || im.Bounds() != image.Rect(0, 0, 1600, 900) {
		t.Errorf("the picture is wrong: %v", err)
	}
	if err := a.Relight(t.Context(), p, game.Night); err != nil || gallery.Stock(a.Stock) != nil {
		t.Fatal(err)
	}
	if _, light, _ := gallery.Shown("anywhere", game.Look{Picture: id, Light: game.Night}); light != game.Night {
		t.Errorf("at night it's shown by %s", light)
	}
	if left, _ := filepath.Glob(filepath.Join(a.Stock, ".drawing-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
