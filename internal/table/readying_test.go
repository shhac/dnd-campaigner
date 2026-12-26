package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/remember"
)

// spotting finds every line with a word in it, and keeps all that it was shown.
func spotting(word string, shown *[]string) func(context.Context, string, []remember.Line) ([]int, error) {
	return func(_ context.Context, _ string, lines []remember.Line) ([]int, error) {
		var found []int
		for _, l := range lines {
			*shown = append(*shown, l.Text)
			if strings.Contains(l.Text, word) {
				found = append(found, l.N)
			}
		}
		return found, nil
	}
}

var onTheDoor = m{"if": "If anybody touches the door.", "then": "Shout for Lasinne."}

// Ossara gets ready, and then goes first the next time round, so that she'd have to
// wait for everybody else before she could go again.
func waitsFor(t *testing.T, does func(who string, use call), hers func(use call), person bool) (trial, []string) {
	t.Helper()
	var shown []string
	got := trial{log: openLog(t), told: map[string][]string{}}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		got.order, got.told[who] = append(got.order, who), append(got.told[who], told)
		switch {
		case who == game.GM && turn >= 3:
			use("end_beat", m{"summary": "Done."})
		case who == game.GM && turn == 1:
			use("hand_over", handTo("Ossara"))
		case who == game.GM:
			use("hand_over", handTo("Ossara", "Drakkenne", "Lasinne", "Verdakho"))
		case who == "Ossara" && strings.Contains(told, "has just happened"):
			hers(use)
		case who == "Ossara" && turn == 1:
			use("ready", onTheDoor)
			use("act", m{"text": "Ossara leans by the door."})
		default:
			does(who, use)
		}
		return nil
	})
	table := ember(t, got.log, 1, fake)
	table.Search = spotting("door", &shown)
	if person {
		seating("drakkenne")(table)
		takenBy(table, "drakkenne", func(journal bool, use call) {
			if journal {
				use("journal", m{"text": "A day."})
				return
			}
			got.order = append(got.order, "Drakkenne")
			does("Drakkenne", use)
			use("pass", m{})
		})
	}
	play(t, table)
	return got, shown
}

func plans(log *game.Log) (all []game.Event) {
	for _, e := range log.Events() {
		if e.Kind == game.Ready {
			all = append(all, e)
		}
	}
	return all
}

func TestSomebodyWhoIsReadyGoesAsSoonAsItHappens(t *testing.T) {
	tries := func(use call) { use("try", m{"skill": "stealth", "doing": "Drakkenne eases the door open."}) }
	for why, tool := range map[string]func(use call){
		"something done":           func(use call) { use("act", m{"text": "Drakkenne tries the door."}) },
		"something tried":          tries,
		"something a person tried": tries,
	} {
		got, shown := waitsFor(t, func(who string, use call) {
			if who == "Drakkenne" {
				tool(use)
				return
			}
			use("act", m{"text": who + " whistles.", "hidden": true})
		}, func(use call) { use("say", m{"text": "Lasinne!"}) }, strings.Contains(why, "a person"))
		i := slices.Index(got.order, "Drakkenne")
		if got.order[i+1] != "Ossara" {
			t.Errorf("%s: they went in this order: %q", why, got.order)
		}
		if told := got.told["Ossara"][2]; !strings.Contains(told, "anybody touches the door") || !strings.Contains(told, "Shout for Lasinne") {
			t.Errorf("%s: Ossara was told %q", why, told)
		}
		var kinds []bool
		for _, e := range plans(got.log) {
			kinds = append(kinds, e.Of > 0)
			if !slices.Equal(e.SeenBy, []string{game.GM, "ossara"}) {
				t.Errorf("%s: %v know she's ready", why, e.SeenBy)
			}
		}
		if !slices.Equal(kinds, []bool{false, true, false}) || len(got.state().Ready) != 0 {
			t.Errorf("%s: her plan went %+v", why, plans(got.log))
		}
		for _, l := range shown {
			if strings.Contains(l, "whistles") || strings.Contains(l, "Ossara leans") {
				t.Errorf("%s: it was looked for in %q", why, l)
			}
		}
	}
}

// It hasn't happened, or nobody can tell.
func TestNobodyGoesBeforeItHappens(t *testing.T) {
	for why, search := range map[string]func(context.Context, string, []remember.Line) ([]int, error){
		"nothing like it": func(context.Context, string, []remember.Line) ([]int, error) { return nil, nil },
		"nobody can tell": func(context.Context, string, []remember.Line) ([]int, error) { return nil, errors.New("down") },
	} {
		table := opened(t)
		table.Search = search
		if _, err := table.readies(&turn{who: "ossara"}, "ossara", readyArgs{If: "it rains", Then: "Run."}); err != nil {
			t.Fatal(err)
		}
		happen(t, table, game.Event{Kind: game.Action, Actor: "drakkenne", Text: "Drakkenne yawns.", SeenBy: withGM([]string{"drakkenne", "ossara"})})
		if err := table.springs(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(table.sprung(nil)) != 0 || !strings.Contains(table.reminders("ossara"), "You're ready, if this happens: it rains") {
			t.Errorf("%s: she's no longer waiting: %+v", why, table.state().Ready)
		}
		if searched := table.looked["ossara"] > 0; searched != (why == "nothing like it") {
			t.Errorf("%s: whether it's looked at again: %v", why, !searched)
		}
		happen(t, table, game.Event{Kind: game.Beat, Actor: game.GM, SeenBy: []string{game.GM}})
		if len(table.state().Ready) != 0 {
			t.Errorf("%s: she's still ready in the next scene", why)
		}
	}
}

// Two people who are each ready for the other would go for ever.
func TestTheRestGetTheirTurnsWhoeverIsReady(t *testing.T) {
	table := opened(t)
	ready := game.Event{Kind: game.Ready, Actor: "ossara", Text: "it rains", Wants: "Run.", Of: 1, SeenBy: []string{game.GM, "ossara"}}
	happen(t, table, ready)
	if got := table.sprung(map[string]int{"ossara": maxTurnsEach}); !slices.Equal(got, []string{"ossara"}) {
		t.Errorf("she has no turn for it: %q", got)
	}
	if got := table.sprung(map[string]int{"ossara": maxTurnsEach + 1}); len(got) != 0 {
		t.Errorf("she goes again: %q", got)
	}
	happen(t, table, game.Event{Kind: game.Afflict, Actor: "ossara", Condition: &game.Condition{Name: game.Unconscious}, SeenBy: []string{game.GM, "ossara"}})
	if got := table.sprung(nil); len(got) != 0 {
		t.Errorf("she goes while she's out cold: %q", got)
	}
}
