package table

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// atTable has Drakkenne do some things in a turn of hers, with Lasinne looking
// on, and returns what she was answered.
func atTable(t *testing.T, does ...m) (answers []string, table *Table) {
	t.Helper()
	done := false
	log := openLog(t)
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Drakkenne" && !done:
			done = true
			for _, d := range does {
				answers = append(answers, use("act", d))
			}
		case who != game.GM:
			use("say", m{"text": "Hm."})
		case turn == 1:
			use("hand_over", handTo("Drakkenne", "Lasinne"))
		default:
			use("end_beat", m{"summary": "Done.", "took": 1})
		}
		return nil
	})
	table = ember(t, log, 1, fake)
	play(t, table)
	return answers, table
}

func having(text, what string) m { return m{"text": text, "having": what} }

func TestNobodyGoesOnEating(t *testing.T) {
	answers, table := atTable(t,
		m{"text": "Drakkenne eats a heel of bread."},
		having("Drakkenne eats a heel of bread.", game.Meal),
		having("Drakkenne eats another.", game.Bite),
		having("Drakkenne has water.", game.Drink),
		having("Drakkenne has more water.", game.Drink),
		having("Drakkenne takes the crust after all.", game.Bite),
		having("Drakkenne wipes the plate with it.", game.Bite))
	for i, want := range []string{"say what in having", "Done.", "you're full", "Done.", "don't want another", "Done.", "plenty for one turn"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("%d: %q doesn't say %q", i, answers[i], want)
		}
	}
	if n := count(table.Log, game.Action); n != 3 {
		t.Errorf("%d things were done", n)
	}
}

func TestTooMuchIsFelt(t *testing.T) {
	table := ember(t, openLog(t), 1, nil)
	if err := errors.Join(table.arrival(), table.startClock()); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, true} {
		if _, err := table.feed(nil, eatArgs{Who: []string{"Ossara"}, What: game.Meal}); err != nil {
			t.Fatal(err)
		}
		if got := table.state().Has("ossara", game.Overfull); got != want {
			t.Errorf("after %d meals she is overfull: %v", i+1, got)
		}
	}
	if _, err := table.write(table.taking(game.Event{Kind: game.Time, SeenBy: withGM(nil)}, 3*game.Hour)); err != nil {
		t.Fatal(err)
	}
	if told, err := table.digest("ossara"); err != nil || !strings.Contains(told, "isn't overfull") {
		t.Errorf("%q, %v", told, err)
	}
}

func TestDrinkShowsToEverybodyAndHungerDoesnt(t *testing.T) {
	c, _ := ember(t, openLog(t), 1, nil).Campaign.Character("drakkenne")
	table := ember(t, openLog(t), 1, nil)
	if err := table.arrival(); err != nil {
		t.Fatal(err)
	}
	if err := table.startClock(); err != nil {
		t.Fatal(err)
	}
	told, err := table.feed(nil, eatArgs{Who: []string{"Drakkenne"}, What: game.Strong, Times: 2 * table.head(c.ID)})
	if err != nil || !strings.Contains(told, "Drakkenne is drunk") {
		t.Fatalf("%q, %v", told, err)
	}
	if !table.state().Has("drakkenne", game.Drunk) || table.state().Has("drakkenne", game.Tipsy) || table.hampered("drakkenne", "stealth") != game.Drunk {
		t.Error("she should be drunk, and only that")
	}
	if !strings.Contains(table.health("drakkenne"), "say more than you mean to") {
		t.Errorf("she was told %q", table.health("drakkenne"))
	}
	later := table.taking(game.Event{Kind: game.Time, SeenBy: withGM(nil)}, 9*game.Hour)
	if _, err := table.write(later); err != nil {
		t.Fatal(err)
	}
	if told, err = table.digest("drakkenne"); err != nil || !strings.Contains(told, "isn't drunk") || !strings.Contains(told, "is hungry") {
		t.Fatalf("%q, %v", told, err)
	}
	for _, e := range table.Log.Events() {
		if e.Kind == game.Afflict && e.Witnessed("lasinne") != merry(e.Condition.Name) {
			t.Errorf("%s was seen by %v", e.Condition.Name, e.SeenBy)
		}
	}
	if _, err := table.condition(nil, conditionArgs{Who: "Drakkenne", Name: "Drunk", Over: true}); err == nil {
		t.Error("the GM sobered her up")
	}
}

func TestWhatAPersonHasIsMadeOutFromTheirWords(t *testing.T) {
	for text, want := range map[string]string{
		"Kunle drinks the soup standing up, all of it.":             game.Meal,
		"Jory gets both hands round the mug of tea and drinks half": game.Drink,
		"Ossara gulps down her ale.":                                game.Strong,
		"Kunle eats his heel of bread as ordered.":                  game.Bite,
		"Wenna ladles soup for everybody who hasn't any.":           "",
		"Lasinne looks at the loaf.":                                "",
	} {
		if got := madeOut(text); got != want {
			t.Errorf("%q is %q, not %q", text, got, want)
		}
	}
	table := ember(t, openLog(t), 1, nil)
	if err := table.startClock(); err != nil {
		t.Fatal(err)
	}
	table.played.seated["ossara"] = true
	for range 3 {
		if had, err := table.having(&turn{who: "ossara"}, "ossara", actArgs{Text: "Ossara eats another pie."}); had != game.Bite || err != nil {
			t.Errorf("a person was stopped: %q, %v", had, err)
		}
	}
}

func TestFoodIsntTheOnlySubject(t *testing.T) {
	talk := func(texts ...string) *Table {
		table := ember(t, openLog(t), 1, nil)
		if err := table.arrival(); err != nil {
			t.Fatal(err)
		}
		for _, text := range texts {
			if _, err := table.write(game.Event{Kind: game.Speech, Actor: "ossara", Text: text, SeenBy: withGM([]string{"ossara", "drakkenne"})}); err != nil {
				t.Fatal(err)
			}
		}
		return table
	}
	feast := slices.Repeat([]string{"More soup?"}, feastMost+1)
	table, now := talk(feast...), &turn{who: "drakkenne"}
	if table.changeOfSubject(now, "drakkenne", "Mind that gate.") != nil {
		t.Error("she was stopped for something else")
	}
	if table.changeOfSubject(now, "drakkenne", "Pass the bread.") == nil {
		t.Error("she went on about food")
	}
	if table.changeOfSubject(now, "drakkenne", "Pass the bread.") != nil {
		t.Error("she was stopped twice")
	}
	if table.plainFare("drakkenne") == "" || table.plainFare("lasinne") != "" || len(table.feastLines()) == 0 {
		t.Error("whoever has heard it all should be told so, and only they")
	}
	if few := talk(feast[1:]...); few.changeOfSubject(&turn{}, "drakkenne", "Pass the bread.") != nil {
		t.Error("she was stopped too soon")
	}
}

func TestSomebodyHungryIsLeftToTalkOfFood(t *testing.T) {
	feast := []string{"Bread?", "More bread.", "Soup.", "Pass the bread.", "And cheese.", "Bread again.", "Stew.", "Bread.", "Soup and bread.", "Ale and bread."}
	table := opened(t)
	for _, text := range feast {
		happen(t, table, game.Event{Kind: game.Speech, Actor: "lasinne", Text: text, SeenBy: withGM(four)})
	}
	if table.plainFare("drakkenne") == "" {
		t.Fatal("nobody minds")
	}
	happen(t, table, game.Event{Kind: game.Afflict, Actor: "drakkenne", Condition: &game.Condition{Name: game.Hungry}, SeenBy: withGM([]string{"drakkenne"})})
	if table.plainFare("drakkenne") != "" || table.changeOfSubject(&turn{}, "drakkenne", "Pass the bread.") != nil {
		t.Error("somebody hungry was told to leave it alone")
	}
}
