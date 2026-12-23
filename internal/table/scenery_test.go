package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestTheGMChoosesWhatAPlaceLooksLike(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	var briefing string
	var refused []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who != game.GM {
			use("say", m{"text": "Quiet out here.", "mood": "worried"})
			return nil
		}
		if turn > 1 {
			briefing += told
			use("end_beat", m{"summary": "Done."})
			return nil
		}
		refused = append(refused,
			use("show_place", m{"place": "where the story opens", "picture": "planted-belfry", "light": "noon"}),
			use("show_place", m{"place": " ", "picture": "planted-belfry"}))
		use("move", m{"who": []string{"Verdakho"}, "place": "the stair"})
		use("show_place", m{"place": "The Stair", "picture": "planted-belfry", "light": "night"})
		use("hand_over", handTo("Verdakho"))
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Gallery = gallery
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(refused) != 2 || !strings.Contains(refused[0], "has been drawn in: day, night") || !strings.Contains(refused[1], "Say which place") {
		t.Errorf("mistakes were answered with %q", refused)
	}
	events := log.Events()
	i := slices.IndexFunc(events, func(e game.Event) bool { return e.Kind == game.Setting })
	if i < 0 {
		t.Fatal("nothing was chosen")
	}
	if e := events[i]; e.Place != "the stair" || e.Look != "planted-belfry" || e.Light != "night" || !slices.Equal(e.SeenBy, []string{game.GM, "verdakho"}) {
		t.Errorf("chose %+v", e)
	}
	for _, want := range []string{"The picture is planted-belfry, night.", "No picture is shown", "Verdakho (worried): "} {
		if !strings.Contains(briefing, want) {
			t.Errorf("the GM wasn't told %q", want)
		}
	}
}
