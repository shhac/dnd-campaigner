package web

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// The page has the instruments and the server checks their names, so one that
// only one of them knows would be refused, or be silent.
func TestThePageHasEveryInstrumentAThemeCanName(t *testing.T) {
	raw, err := files.ReadFile("page/band.js")
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`(?m)^  ([a-z]+)[(:]`)
	for what, want := range map[string][]string{"scales": scales, "pads": pads, "leads": leads, "airs": airs} {
		_, rest, ok := strings.Cut(string(raw), "export const "+what+" = {\n")
		if !ok {
			t.Fatalf("band.js has no %s", what)
		}
		table, _, _ := strings.Cut(rest, "\n}\n")
		var got []string
		for _, m := range name.FindAllStringSubmatch(table, -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		if !slices.Equal(got, slices.Sorted(slices.Values(want))) {
			t.Errorf("%s: the page has %v and a theme may name %v", what, got, want)
		}
	}
}

func TestAThemeSaysWhatIsWrongWithItsMusic(t *testing.T) {
	for theme, want := range map[string]string{
		`{"music": {"lead": "kazoo"}}`: "kazoo",
		`{"music": {"pace": 900}}`:     "pace",
		`{"music": {"beats": 1}}`:      "beats",
		`{"music": {"air": "wind"}}`:   "",
	} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "art"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "art", "theme.json"), []byte(theme), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ReadTheme(dir)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", theme, err)
		}
	}
}

func TestThePageKnowsWhenItIsDark(t *testing.T) {
	who := []string{"verdakho"}
	for light, want := range map[string]bool{game.Day: false, game.Night: true} {
		s := open(t, "the-ember-tithe",
			game.Event{Kind: game.Session, Who: who, SeenBy: withGM(who...)},
			game.Event{Kind: game.Arrival, Who: who, Place: "the road", SeenBy: withGM(who...)},
			game.Event{Kind: game.Setting, Actor: game.GM, Place: "the road", Look: "trade-road", Light: light, SeenBy: withGM(who...)},
			game.Event{Kind: game.Narration, Actor: game.GM, Text: "Ash.", SeenBy: withGM(who...)},
		)
		p := through(s, "verdakho")
		p.catchUp()
		if p.view.stage.Picture == "" || p.view.stage.Night != want {
			t.Errorf("%s: %+v", light, p.view.stage)
		}
	}
}
