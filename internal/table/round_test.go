package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// chatter is a game in which Drakkenne and Lasinne never stop talking to each
// other, and Ossara and Verdakho never have anything to say. It returns the
// order of turns, and what each was told.
func chatter(t *testing.T, whisper bool, next []string, gm func(turn int, use call)) (order, told []string) {
	fake := newFake(t, func(who string, turn int, heard string, use call) error {
		if closing(heard) {
			return nil
		}
		order, told = append(order, who), append(told, heard)
		if who == game.GM {
			gm(turn, use)
			if turn > 3 {
				use("end_beat", m{"summary": "Done."})
			}
			use("hand_over", handTo(next...))
			return nil
		}
		other, talks := map[string]string{"Drakkenne": "Lasinne", "Lasinne": "Drakkenne"}[who]
		if !talks {
			use("pass", m{})
			return nil
		}
		say := m{"text": "And you, " + other + "?"}
		if whisper {
			say["to"] = []string{other}
		}
		use("say", say)
		return nil
	})
	if err := ember(t, openLog(t), 1, fake).Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	return order, told
}

func TestAConversationLetsTheOthersIn(t *testing.T) {
	for _, whisper := range []bool{false, true} {
		order, told := chatter(t, whisper, []string{"Drakkenne", "Verdakho"}, nothing)
		want := []string{
			game.GM, "Drakkenne", "Lasinne", "Drakkenne", "Lasinne", "Ossara", // four turns of talk, and then whoever has been silent
			game.GM, "Drakkenne", "Verdakho", "Lasinne", "Drakkenne", "Lasinne", game.GM, // only one cuts in, so the replies aren't broken up again
		}
		if len(order) < len(want) || !slices.Equal(order[:len(want)], want) {
			t.Fatalf("whispering %v: %v", whisper, order)
		}
		if !strings.Contains(told[5], "cut in") || strings.Contains(told[5], "Lasinne") != !whisper {
			t.Errorf("whispering %v: Ossara was told %q", whisper, told[5])
		}
		if strings.Contains(told[8], "cut in") {
			t.Errorf("Verdakho was handed the turn, so shouldn't have been offered one: %q", told[8])
		}
		if !strings.Contains(told[6], "is waiting on: Drakkenne.") || !strings.Contains(told[6], "after whoever you hand over to: Verdakho.") {
			t.Errorf("the GM was told %q", told[6])
		}
	}
}

func TestOnlySomebodyWhoIsThereCutsIn(t *testing.T) {
	order, _ := chatter(t, false, []string{"Drakkenne"}, func(turn int, use call) {
		if turn == 1 {
			use("move", m{"who": []string{"Ossara", "Verdakho"}, "place": "the yard"})
		}
	})
	if want := []string{game.GM, "Drakkenne", "Lasinne", "Drakkenne", "Lasinne", game.GM}; !slices.Equal(order[:6], want) {
		t.Errorf("%v", order)
	}
}

func TestTheGMIsNeverKeptOutOfAConversation(t *testing.T) {
	order, _ := chatter(t, false, []string{"Drakkenne"}, nothing)
	since := 0
	for _, who := range order {
		if since++; who == game.GM {
			since = 0
		}
		if since > maxSilent+1 {
			t.Fatalf("the GM waited %d turns: %v", since, order)
		}
	}
}

func TestWhoGoesNext(t *testing.T) {
	o := lineup{queue: []string{"a", "b", "c"}, turns: map[string]int{}}
	take := func(want, told string) {
		t.Helper()
		if id, extra := o.next(); id != want || extra != told {
			t.Fatalf("%s went, told %q. Want %s, told %q", id, extra, want, told)
		}
	}
	take("a", "")
	if !o.follow([]string{"c"}) {
		t.Error("c couldn't answer")
	}
	take("c", "")
	o.letIn("d")
	take("d", cutIn)
	o.follow([]string{"c"})
	take("c", "")
	if o.follow([]string{"c"}) {
		t.Error("c answered with no turns left")
	}
	o.letIn("b")
	take("b", "") // it was their turn anyway
	if len(o.queue) != 0 || o.cuts != 2 {
		t.Errorf("%+v", o)
	}
}

func TestSomebodyAskedForWhoCannotActDoesNotHoldUpTheGM(t *testing.T) {
	var order []string
	var table *Table
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		order = append(order, who)
		if who != game.GM {
			return table.Ask("ossara")
		}
		if turn == 1 {
			use("condition", m{"who": "Ossara", "condition": "asleep", "until": "dawn"})
		}
		if turn == 2 {
			use("end_beat", m{"summary": "Done."})
		}
		use("hand_over", handTo("Drakkenne"))
		return nil
	})
	table = ember(t, openLog(t), 1, fake)
	if err := table.Ask("ossara"); err != nil {
		t.Fatal(err)
	}
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(order, "Ossara") {
		t.Errorf("Ossara played while asleep: %v", order)
	}
}
