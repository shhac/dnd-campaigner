package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/recap"
)

// echo says that the first choice led to the last moment, and repeats everything
// it was given, so that whatever it shouldn't have been given is there to be found.
func echo(_ context.Context, s recap.Session) ([]recap.Change, error) {
	i := slices.IndexFunc(s.Moments, func(m recap.Moment) bool { return m.Choice })
	last := s.Moments[len(s.Moments)-1]
	if s.Moments[i].N == last.N {
		return nil, nil
	}
	return []recap.Change{{Choice: s.Moments[i].N, Did: s.String(), Later: last.N, After: last.Text}}, nil
}

func TestASessionEndsWithWhatEachPersonsChoicesChanged(t *testing.T) {
	log := openLog(t)
	table := func(weigh func(context.Context, recap.Session) ([]recap.Change, error)) *Table {
		at := ember(t, log, 1, newFake(t, func(who string, turn int, told string, use call) error {
			if who == game.GM && turn == 2 && !strings.Contains(told, "The session is over") {
				use("narrate", m{"text": "A door opens.", "to": []string{"everyone"}})
			}
			return quietDay(who, turn, told, use)
		}))
		at.Weigh = weigh
		return at
	}
	play(t, table(func(context.Context, recap.Session) ([]recap.Change, error) { return nil, errors.New("no") }))
	if n := count(log, game.Changed); n != 0 || !log.Events()[len(log.Events())-1].Closed {
		t.Fatalf("a session that couldn't be looked back on has %d pages", n)
	}
	var asked []string
	var mu sync.Mutex // everybody's is looked back on at once
	play(t, table(func(ctx context.Context, s recap.Session) ([]recap.Change, error) {
		mu.Lock()
		asked = append(asked, s.For)
		mu.Unlock()
		return echo(ctx, s)
	}))
	// Ossara is the only one who did anything, and whoever is watching saw it.
	if len(asked) != 2 || !slices.Contains(asked, "") {
		t.Errorf("looked back for %q", asked)
	}
	events := log.Events()
	for _, e := range events {
		if e.Kind == game.Changed && (len(e.SeenBy) != 1 || len(e.Changes) != 1 || e.Changes[0].Did == "") {
			t.Errorf("%+v", e)
		}
	}
	// An earlier choice can turn out to have changed something later on.
	play(t, table(func(_ context.Context, s recap.Session) ([]recap.Change, error) {
		if first := s.Moments[0]; !first.Choice || !strings.HasPrefix(first.Text, "In an earlier session: ") {
			t.Errorf("%q isn't told of what was chosen before: %+v", s.For, first)
		}
		return nil, nil
	}))
}

func TestAPersonWritesTheirJournalWithWhatTheyChangedInFrontOfThem(t *testing.T) {
	log := openLog(t)
	table := ember(t, log, 1, newFake(t, quietDay))
	table.Weigh = func(_ context.Context, s recap.Session) ([]recap.Change, error) {
		return []recap.Change{{Did: "You spoke.", After: "They heard."}}, nil
	}
	takenBy(table, "ossara", func(journal bool, use call) {
		if journal {
			use("journal", m{"text": "A long day."})
			return
		}
		use("say", m{"text": "Good morning."})
		use("pass", m{})
	})
	if err := table.Sit("ossara"); err != nil {
		t.Fatal(err)
	}
	play(t, table)
	var order []string
	for _, e := range log.Events() {
		switch e.Kind {
		case game.Journal, game.Note, game.Changed:
			order = append(order, strings.TrimSpace(string(e.Kind)+" "+e.Actor))
		}
	}
	if got := strings.Join(order, ", "); got != "note gm, journal drakkenne, journal lasinne, journal verdakho, changed, changed, journal ossara" {
		t.Error(got)
	}
}
