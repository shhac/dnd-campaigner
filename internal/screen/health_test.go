package screen

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestOnlyWhoeverHasItIsShownWhatAConditionMeans(t *testing.T) {
	c, err := campaign.Load("../../campaigns/the-ember-tithe")
	if err != nil {
		t.Fatal(err)
	}
	known := []string{game.GM, "ossara", "drakkenne"}
	for eyes, may := range map[game.Eyes]bool{
		{}: false, {Private: true}: true, {As: "drakkenne"}: false, {As: "ossara"}: true,
	} {
		var out strings.Builder
		s := New(&out, c, Options{Eyes: eyes, Width: 90})
		s.Event(game.Event{Kind: game.Afflict, Actor: "ossara", Condition: &game.Condition{Name: "pale", Notes: "SECRET"}, SeenBy: known})
		if got := out.String(); !strings.Contains(got, "pale") || strings.Contains(got, "SECRET") != may {
			t.Errorf("%+v was shown:\n%s", eyes, got)
		}
		out.Reset()
		s.Event(game.Event{Kind: game.Dying, Actor: "ossara", Saves: &game.Saves{Failed: 1}, SeenBy: known})
		if counted := strings.Contains(out.String(), "1 of 3"); counted != (eyes.As != "drakkenne") {
			t.Errorf("%+v was shown:\n%s", eyes, out.String())
		}
	}
}
