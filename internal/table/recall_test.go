package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/recap"
)

// parrot reminds people of everything it was given, so that whatever it
// shouldn't have been given is there to be found.
func parrot(_ context.Context, s recap.Story) ([]recap.Page, error) {
	var pages []recap.Page
	for _, place := range s.Places {
		pages = append(pages, recap.Page{Text: s.String(), Place: place, Who: s.People})
	}
	return append(pages, recap.Page{Text: "Now.", Place: s.Places[0]}), nil
}

func quietDay(who string, turn int, told string, use call) error {
	switch {
	case strings.Contains(told, "The session is over") && who == game.GM:
		use("note", m{"text": "All is well."})
	case strings.Contains(told, "The session is over"):
		use("journal", m{"text": "A day."})
	case who == game.GM && turn%2 == 1:
		use("narrate", m{"text": "It rains.", "to": []string{"everyone"}})
		use("hand_over", handTo("Ossara"))
	case who == game.GM:
		use("end_beat", m{"summary": "s", "took": 5})
	default:
		use("say", m{"text": "Good morning."})
	}
	return nil
}

func TestEveryoneIsRemindedOnceOfTheLastSession(t *testing.T) {
	log := openLog(t)
	table := func(recall func(context.Context, recap.Story) ([]recap.Page, error)) *Table {
		at := ember(t, log, 1, newFake(t, quietDay))
		at.Recap = recall
		return at
	}
	play(t, table(parrot))
	if n := count(log, game.Recap); n != 0 {
		t.Fatalf("reminded of nothing, %d times", n)
	}
	play(t, table(func(context.Context, recap.Story) ([]recap.Page, error) { return nil, errors.New("no") }))
	if n := count(log, game.Recap); n != 0 {
		t.Fatalf("%d pages came of a writer that failed", n)
	}
	play(t, table(parrot))
	who := map[string]int{}
	for _, e := range log.Events() {
		if e.Kind == game.Recap {
			who[strings.Join(e.SeenBy, " ")]++
			if len(e.SeenBy) != 1 {
				t.Errorf("a reminder went to %v", e.SeenBy)
			}
		}
	}
	if present := game.Replay(log.Events()).Present(); len(who) != len(present)+1 {
		t.Errorf("reminded: %v, of %v and whoever is watching", who, present)
	}
}

func TestGoingOnWithASessionRemindsNobody(t *testing.T) {
	log := openLog(t)
	for range 2 {
		at := ember(t, log, 1, newFake(t, quietDay))
		play(t, at)
	}
	events := log.Events()
	second := slices.IndexFunc(events, func(e game.Event) bool { return e.Closed }) + 1
	for upTo, want := range map[int]bool{second + 1: true, second + 2: false} {
		partly := openLog(t)
		for _, e := range events[:upTo] {
			if _, err := partly.Record(e); err != nil {
				t.Fatal(err)
			}
		}
		at := ember(t, partly, 1, newFake(t, quietDay))
		if got := at.lastSession() != nil; got != want {
			t.Errorf("after %d events of the second session, reminding is %v", upTo-second, got)
		}
	}
}
