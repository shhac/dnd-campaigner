package web

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func shown(l Line) string {
	var b strings.Builder
	for _, s := range l.Text {
		switch {
		case s.Is != "":
			b.WriteString("<" + s.Is + " " + s.Text + ">")
		case s.Person != "":
			b.WriteString("[" + s.Text + "]")
		default:
			b.WriteString(s.Text)
		}
	}
	return b.String()
}

func TestPlacesAndSkillsAreMarked(t *testing.T) {
	s := open(t, "the-rot-beneath")
	v := newView(Viewer{}, s.Campaign, s.look)
	v.look.words = map[string]bool{"gate": true}
	v.learn(known{id: "cast/a", name: "Upper Tom"})
	v.learnNames(game.Name{Name: "the back booth", Is: game.Place}, game.Name{Name: "the yard", Is: game.Place}, game.Name{Name: "Wren Oak", Is: game.Person}, game.Name{Name: "Rust", Is: ""})
	for text, want := range map[string]string{
		"The Blushing Mermaid’s door":           "The <place Blushing Mermaid>’s door",
		"Up in the Upper City, Upper Tom waits": "Up in the <place Upper City>, [Upper Tom] waits",
		"Gate or no Gate":                       "Gate or no <place Gate>", // at the start it may be any gate
		"in the back booth, by the yard":        "in the <place back booth>, by the yard",
		"a performance, by Performance":         "a performance, by <skill Performance>",
		"Performance matters":                   "Performance matters",
		"Wren, or Rust":                         "<person Wren>, or Rust",
		"the Gatehouse":                         "the Gatehouse",
	} {
		if got := shown(Line{Text: v.spans(text)}); got != want {
			t.Errorf("%q is %q, not %q", text, got, want)
		}
	}
}

func TestALineChangesOnceANameIsSorted(t *testing.T) {
	s := open(t, "the-starving-reach")
	all := []game.Event{
		{Seq: 1, Kind: game.Arrival, Who: []string{"vieno-kettunen", "ruska-pellervo"}, Place: "the gate", SeenBy: []string{game.GM, "vieno-kettunen", "ruska-pellervo"}},
		{Seq: 2, Kind: game.Speech, Actor: "vieno-kettunen", Text: "I met Wren at Otter Lane.", SeenBy: []string{game.GM, "vieno-kettunen", "ruska-pellervo"}},
		{Seq: 3, Kind: game.Sorted, Names: []game.Name{{Name: "Wren", Is: game.Person}}, SeenBy: []string{game.GM, "vieno-kettunen", "ruska-pellervo"}},
		{Seq: 4, Kind: game.Sorted, Names: []game.Name{{Name: "Otter Lane", Is: game.Place}}, SeenBy: []string{game.GM, "vieno-kettunen"}},
	}
	for who, want := range map[string]string{
		"vieno-kettunen": "I met <person Wren> at <place Otter Lane>.",
		"ruska-pellervo": "I met <person Wren> at Otter Lane.", // nobody told them it was a place
		"":               "I met <person Wren> at <place Otter Lane>.",
	} {
		events := all[:2]
		p := &page{view: newView(Viewer{As: who}, s.Campaign, s.look), all: func() []game.Event { return events }}
		before := p.catchUp()
		n := len(before)
		if again := p.again(n); len(again) > 0 {
			t.Errorf("%q was sent lines again before anything was sorted: %+v", who, again)
		}
		events = all
		p.catchUp()
		again := p.again(n)
		if len(again) == 0 || again[0].N != n || shown(again[len(again)-1]) != want {
			t.Errorf("%q was sent %+v", who, again)
		}
		if strings.Contains(shown(before[n-1]), "<") {
			t.Error("lines somebody was still reading were changed")
		}
		if len(p.again(n)) > 0 {
			t.Error("the same lines were sent twice")
		}
	}
}
