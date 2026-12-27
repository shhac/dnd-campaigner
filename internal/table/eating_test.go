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

// Nobody is stopped from eating, or told to leave it alone. They're told how it is.
func TestEatingSaysHowItLeavesThem(t *testing.T) {
	answers, table := atTable(t,
		having("Drakkenne has some bread and cheese.", game.Bite),
		having("Drakkenne has more of it.", game.Bite),
		having("Drakkenne eats the rest of the loaf.", game.Meal))
	for i, want := range []string{"Done.", "You are full.", "You are overfull."} {
		if !strings.HasPrefix(answers[i], "Done.") || !strings.Contains(answers[i], want) {
			t.Errorf("%d: %q doesn't say %q", i, answers[i], want)
		}
	}
	if strings.Contains(answers[0], "full") {
		t.Errorf("after a bite, she was told %q", answers[0])
	}
	if n := count(table.Log, game.Action); n != 3 {
		t.Errorf("%d things were done", n)
	}
	if told, err := table.feed(nil, eatArgs{Who: []string{"Ossara"}, What: game.Drink}); err != nil || !strings.Contains(told, "not thirsty any more") {
		t.Errorf("of a drink, the GM was told %q, %v", told, err)
	}
	if told, err := table.fed("drakkenne", "You", game.Bite); err != nil || !strings.Contains(told, "overfull already") {
		t.Errorf("having still more, she was told %q, %v", told, err)
	}
}

func TestFoodCanBeTalkedOfAsMuchAsTheyLike(t *testing.T) {
	table := opened(t, slices.Repeat([]game.Event{{Kind: game.Speech, Actor: "ossara", Text: "More soup?", SeenBy: withGM(four)}}, 12)...)
	now := &turn{who: "drakkenne"}
	if answer, err := table.say(now, "drakkenne", sayArgs{Text: "I counted the cups."}); err != nil {
		t.Errorf("%q, %v", answer, err)
	}
	for _, told := range []string{table.reminders("drakkenne"), strings.Join(table.standing(table.state()), " ")} {
		if strings.Contains(strings.ToLower(told), "food") {
			t.Errorf("somebody was told %q", told)
		}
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
	if told, err := table.digest("ossara", "Ossara"); err != nil || !strings.Contains(told, "isn't overfull") {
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
	if told, err = table.digest("drakkenne", "Drakkenne"); err != nil || !strings.Contains(told, "isn't drunk") || !strings.Contains(told, "is hungry") {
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
		"Lasinne has a bowl of stew and drinks the lot.": game.Meal,
		"Verdakho drinks his tea before it cools.":       game.Drink,
		"Ossara gulps down her ale.":                     game.Strong,
		"Drakkenne eats an apple.":                       game.Bite,
		"Ossara fills four bowls with stew.":             "",
		"Lasinne swallows hard and looks away.":          "",
		"Ossara chews her lip.":                          "",
		"Drakkenne drains the basin into the gutter.":    "",
		"Drakkenne drains her cup.":                      game.Drink,
		"Lasinne looks at the loaf.":                     "",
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
		if had := table.having("ossara", actArgs{Text: "Ossara eats another pie."}); had != game.Bite {
			t.Errorf("a person was found to have had %q", had)
		}
	}
}
