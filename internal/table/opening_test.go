package table

import (
	"path/filepath"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestEveryDrawnCampaignOpensOnAPicture(t *testing.T) {
	dirs, err := filepath.Glob("../../campaigns/*/art/places")
	if err != nil {
		t.Fatal(err)
	}
	for _, places := range dirs {
		dir := filepath.Dir(filepath.Dir(places))
		t.Run(filepath.Base(dir), func(t *testing.T) {
			gallery, err := art.Load(dir)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, ok := gallery.Shown(game.OpeningPlace, game.Look{}); !ok {
				t.Errorf("nothing is shown for %q: one place.json should list it under called", game.OpeningPlace)
			}
		})
	}
}
