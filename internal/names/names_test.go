package names

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestOnlyNamesInsideASentenceAreAskedAbout(t *testing.T) {
	for text, want := range map[string]string{
		"Tell Marrow I’m going to Otter Lane on Tuesday.": "Otter Lane",
		"“Marrow? Never.” She laughs. Nobody does.":       "",
		"He owes the Friends of the Canal, and Tam's dog": "Friends of the Canal; Tam",
		"Run to Dr. Pell! RUN. It's the Old-Mill":         "Pell; Old-Mill",
		"“Go,” says Wren, “to *Marrow*.”":                 "Wren; Marrow",
		"you know I'm Gideon, by God, The Mermaid's man":  "Gideon; Mermaid",
		"I think… Maybe it was Ansel—Tam knows":           "Ansel; Tam",
	} {
		if got := strings.Join(Unsure(text), "; "); got != want {
			t.Errorf("%q has %q, not %q", text, got, want)
		}
	}
}

func hearing(t *testing.T, asks Asks) (*Sorter, *game.Log, func(text string, seenBy ...string)) {
	t.Helper()
	c, err := campaign.Load("../../campaigns/the-starving-reach")
	if err != nil {
		t.Fatal(err)
	}
	log, err := game.OpenLog(filepath.Join(t.TempDir(), "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	s := &Sorter{campaign: c, log: log, asks: asks, told: map[string][]string{}}
	return s, log, func(text string, seenBy ...string) {
		s.sort(t.Context(), game.Event{Kind: game.Speech, Text: text, SeenBy: seenBy})
	}
}

func TestANameIsSortedOnceForWhoeverHearsIt(t *testing.T) {
	var asked []string
	_, log, said := hearing(t, func(_ context.Context, passage string, names []string) ([]game.Name, error) {
		asked = append(asked, passage+" -> "+strings.Join(names, ","))
		var all []game.Name
		for _, n := range names {
			all = append(all, game.Name{Name: n, Is: game.Person})
		}
		return all, nil
	})
	said("I met Wren.", game.GM, "vieno-kettunen")
	said("Is Wren in Kylmaharju with Vieno?", game.GM, "vieno-kettunen") // sorted, known to all, and one of the party
	said("I saw Wren.", game.GM, "vieno-kettunen", "ruska-pellervo")
	said("I saw Wren.", game.GM, "ruska-pellervo")
	if want := []string{"I met Wren. -> Wren", "I saw Wren. -> Wren"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q", asked)
	}
	events := log.Events()
	if len(events) != 2 || !slices.Equal(events[0].SeenBy, []string{game.GM, "vieno-kettunen"}) {
		t.Errorf("recorded %+v", events)
	}
}

func TestSortingNeverHoldsUpAGame(t *testing.T) {
	started := make(chan struct{}, maxWaiting+1)
	c, log := &campaign.Campaign{}, &game.Log{}
	s := Listen(t.Context(), c, log, func(ctx context.Context, _ string, _ []string) ([]game.Name, error) {
		started <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	for range 3 * maxWaiting {
		s.Hear(game.Event{Kind: game.Speech, Text: "I met Wren.", SeenBy: []string{game.GM}})
	}
	<-started
	s.Close()
	if len(log.Events()) != 0 {
		t.Error("something was recorded after it stopped")
	}
}

func TestOnlyTheStoryIsSearchedForNames(t *testing.T) {
	s := &Sorter{heard: make(chan game.Event, 2)}
	s.Hear(game.Event{Kind: game.Journal, Text: "I met Wren."})
	s.Hear(game.Event{Kind: game.Action, Text: "She waves to Wren."})
	if len(s.heard) != 1 || (<-s.heard).Kind != game.Action {
		t.Error("a journal was searched")
	}
}
