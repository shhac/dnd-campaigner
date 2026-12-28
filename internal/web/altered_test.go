package web

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestThePageKeepsUpWithAPlace(t *testing.T) {
	all := []string{"ossara", "lasinne"}
	events := []game.Event{
		{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		{Kind: game.Described, Actor: game.GM, Place: "the inn", Text: "A lamp is lit.", SeenBy: withGM(all...)},
		{Kind: game.Afflict, Actor: "lasinne", Condition: &game.Condition{Name: game.Blinded}, SeenBy: withGM(all...)},
		{Kind: game.Altered, Actor: "ossara", Place: "the inn", Text: "The lamp is out.", SeenBy: withGM(all...)},
		{Kind: game.Altered, Actor: "ossara", Place: "the inn", Text: "The door is bolted.", Who: []string{"ossara"}, SeenBy: withGM("ossara")},
		{Kind: game.Speech, Actor: "ossara", Text: "There.", SeenBy: withGM(all...)}, // a page takes in where it is with the next line
	}
	for who, want := range map[string][2]bool{"ossara": {true, true}, "lasinne": {false, false}, "": {true, false}} {
		v := through(open(t, "the-ember-tithe", events...), who)
		v.catchUp()
		if got := v.view.stage.Here + v.view.stage.Known; strings.Contains(got, "lamp is out") != want[0] || strings.Contains(got, "bolted") != want[1] {
			t.Errorf("through the eyes of %q it's %q", who, got)
		}
	}
}
