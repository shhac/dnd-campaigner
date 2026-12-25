package table

import (
	"slices"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// watched is a table where the party is at the opening place, and somebody else has
// come in without a word.
func watched(t *testing.T) *Table {
	t.Helper()
	table := ember(t, openLog(t), 1, newFake(t, nil))
	if err := table.begin(); err != nil {
		t.Fatal(err)
	}
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	if err := table.startClock(); err != nil {
		t.Fatal(err)
	}
	records(t, table, game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{"cast/watcher"}, Name: "Watcher", Voice: "a figure", Place: game.OpeningPlace, SeenBy: []string{game.GM, "cast/watcher"}})
	return table
}

func records(t *testing.T, table *Table, events ...game.Event) {
	t.Helper()
	for _, e := range events {
		if _, err := table.write(e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNobodyIsToldOfSomebodyTheyHaventNoticed(t *testing.T) {
	table := watched(t)
	present := table.state().Present()
	records(t, table, game.Event{Kind: game.Narration, Actor: game.GM, Text: "It's quiet.", SeenBy: withGM(present)})
	if with := table.company("ossara"); slices.Contains(with, "cast/watcher") || !slices.Contains(with, "lasinne") {
		t.Errorf("Ossara thinks she's with %v", with)
	}
	records(t, table, game.Event{Kind: game.Action, Actor: "cast/watcher", Text: "Coughs.", SeenBy: withGM([]string{"cast/watcher", "ossara"})})
	if with := table.company("ossara"); !slices.Contains(with, "cast/watcher") {
		t.Errorf("and after the cough, with %v", with)
	}
	if with := table.company("lasinne"); slices.Contains(with, "cast/watcher") {
		t.Errorf("Lasinne didn't hear it, and thinks she's with %v", with)
	}
}

func TestARestIsSeenByWhoeverIsThere(t *testing.T) {
	table := watched(t)
	records(t, table, game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"verdakho"}, Place: "the mill", SeenBy: withGM([]string{"verdakho"})})
	if _, err := table.rest(&turn{who: game.GM}, restArgs{Who: []string{"Ossara"}}); err != nil {
		t.Fatal(err)
	}
	for _, e := range table.Log.Events() {
		if e.Kind == game.Rest && (e.Witnessed("verdakho") || !e.Witnessed("lasinne") || !e.Witnessed("cast/watcher")) {
			t.Errorf("a rest was seen by %v", e.SeenBy)
		}
	}
	if count(table.Log, game.Rest) != 1 {
		t.Error("nobody rested")
	}
}
