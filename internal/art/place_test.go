package art

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func drawn(t *testing.T, places map[string]string, pictures ...string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string) {
		name = filepath.Join(dir, "art", "places", name)
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for id, tags := range places {
		write(id+"/place.json", tags)
	}
	for _, p := range pictures {
		write(p, "x")
	}
	return dir
}

func TestAPlaceIsShownOnlyByItsOwnNameOrTheGamesChoice(t *testing.T) {
	g, err := Load(drawn(t, map[string]string{
		"square": `{"name": "The Market Square", "called": ["the square"], "lights": ["day", "night"], "approved": true}`,
		"cellar": `{"name": "The Cellar", "lights": ["dark"], "approved": true}`,
		"tower":  `{"name": "The Tower", "lights": ["day"], "approved": false}`,
	}, "square/day.webp", "square/night.webp", "cellar/dark.webp", "tower/day.webp"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name   string
		chosen game.Look
		want   string
	}{
		{"market square", game.Look{}, "square day"},
		{"The Square", game.Look{Light: "night"}, "square night"},
		{"behind the square", game.Look{}, ""},
		{"behind the square", game.Look{Picture: "square", Light: "night"}, "square night"},
		{"The Square", game.Look{Picture: "cellar", Light: "night"}, "cellar dark"},
		{"The Tower", game.Look{}, ""}, // nobody approved it
	} {
		got := ""
		if p, light, ok := g.Shown(c.name, c.chosen); ok {
			got = p.ID + " " + light
		}
		if got != c.want {
			t.Errorf("%s, chosen %v, is shown as %q, not %q", c.name, c.chosen, got, c.want)
		}
	}
}

func TestPlacesMustBeWholeAndTellApart(t *testing.T) {
	square := `{"name": "The Square", "lights": ["day"], "approved": true}`
	if _, err := Load(drawn(t, map[string]string{"square": square})); err == nil {
		t.Error("a place without its picture was taken")
	}
	if _, err := Load(drawn(t, map[string]string{"square": square, "yard": `{"name": "The Yard", "called": ["square"], "lights": ["day"], "approved": true}`}, "square/day.webp", "yard/day.webp")); err == nil {
		t.Error("two places had the same name")
	}
}
