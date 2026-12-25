package table

import (
	"slices"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// Whoever insists knows best, so nothing that's only a question is asked twice in
// a turn. In another turn it's a question again.
func TestWhatIsOnlyAskedOnceGoesThroughTheSecondTime(t *testing.T) {
	table := watched(t)
	table.Campaign.Early = []campaign.Early{{What: "What the bell is for", Scene: 1}}
	heard := withGM([]string{"cast/watcher", "ossara"})
	records(t, table, slices.Repeat([]game.Event{{Kind: game.Speech, Actor: "cast/watcher", Text: "Mind the step.", SeenBy: heard}}, manyWords)...)
	for what, ask := range map[string]func(now *turn) error{
		"something left unsaid": table.leftUnsaid,
		"how somebody seems":    table.unread,
		"eating": func(now *turn) error {
			_, err := table.having(now, "ossara", actArgs{Text: "Ossara eats an apple."})
			return err
		},
	} {
		for range 2 {
			now := &turn{who: game.GM}
			if ask(now) == nil {
				t.Errorf("%s: it went through without a word", what)
			}
			if err := ask(now); err != nil {
				t.Errorf("%s: and was stopped again: %v", what, err)
			}
		}
	}
}
