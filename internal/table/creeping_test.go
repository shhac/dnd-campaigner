package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// creep is how far the clock moves by itself.
func creep(t *testing.T, table *Table) int {
	t.Helper()
	before := table.state().Clock
	if err := table.creeps(); err != nil {
		t.Fatal(err)
	}
	return table.state().Clock - before
}

func longer(minutes int, table *Table) game.Event {
	return table.taking(game.Event{Kind: game.Time, Actor: game.GM, Text: "Later", SeenBy: withGM(nil)}, minutes)
}

func TestTheClockCreepsAsPeopleTalk(t *testing.T) {
	table := watched(t)
	if by := creep(t, table); by != 0 {
		t.Errorf("nothing happened, and it moved %d minutes", by)
	}
	swing := game.Event{Kind: game.Roll, Actor: "ossara", Attack: true, SeenBy: withGM([]string{"ossara"})}
	for _, c := range []struct {
		after  string
		events []game.Event
		by     int
	}{
		{"one remark", talk("ossara", 1, "drakkenne"), 1},
		{"a round of talk", talk("ossara", 12, "drakkenne"), 3},
		{"two talks at once", append(talk("ossara", 12, "drakkenne"), talk("lasinne", 12)...), 3},
		{"a fight", append(talk("ossara", 12, "drakkenne"), swing), 0},
		{"the talk that follows it", talk("ossara", 8, "drakkenne"), 2},
	} {
		records(t, table, c.events...)
		if by := creep(t, table); by != c.by {
			t.Errorf("after %s it moved %d minutes, not %d", c.after, by, c.by)
		}
	}
	events := table.Log.Events()
	if e := events[len(events)-1]; table.tell("ossara", e) != "" || table.took("ossara", e) {
		t.Errorf("somebody is told of it: %+v", e)
	}
	records(t, table, append(talk("ossara", 40, "drakkenne"), longer(60, table))...)
	records(t, table, talk("ossara", 4, "drakkenne")...)
	if by := creep(t, table); by != 1 {
		t.Errorf("what the GM had moved the clock on for was counted again: %d minutes", by)
	}
}

func TestTheClockCreepsBetweenTheGMsTurns(t *testing.T) {
	log, told := spending{until: 3, does: func(_ int, use call) {
		for range maxSaid {
			use("say", m{"text": "Well now."})
		}
	}}.play(t)
	if clock := now(log).Clock; clock != at(1, 16, 32) {
		t.Errorf("after two turns of talk the clock says %d", clock)
	}
	if all := strings.Join(told["Ossara"], "\n"); !strings.Contains(all, "It's Day 1, 16:31.") {
		t.Errorf("Ossara was told: %s", all)
	}
}

func TestTheClockCreepsPastWhatIsDue(t *testing.T) {
	table := watched(t)
	now := table.state().Clock
	records(t, table,
		game.Event{Kind: game.Due, Actor: game.GM, Deadline: &game.Deadline{What: "the bell rings", Due: now + 2}, SeenBy: []string{game.GM}},
		game.Event{Kind: game.Afflict, Actor: "ossara", Condition: &game.Condition{Name: "dazzled", Ends: now + 2}, SeenBy: withGM([]string{"ossara"})},
		game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara sits down to wait.", SeenBy: withGM([]string{"ossara"})},
		game.Event{Kind: game.Wish, Actor: "ossara", Wants: game.ToWait, SeenBy: withGM([]string{"ossara"})})
	records(t, table, talk("ossara", 12, "drakkenne")...)
	if by := creep(t, table); by != 3 {
		t.Fatalf("it moved %d minutes", by)
	}
	if told := table.gmBriefing(false); !strings.Contains(told, "Fell due at Day 1, 16:32, and still to be dealt with: the bell rings") {
		t.Errorf("the GM is told: %s", told)
	}
	if table.state().Has("ossara", "dazzled") {
		t.Error("what was to last two minutes goes on")
	}
	if len(table.state().Wishes) != 1 {
		t.Error("somebody who was waiting has had their wait without a word")
	}
}

func TestTheClockReleasesNothingAsItCreeps(t *testing.T) {
	kept := game.Event{Kind: game.Narration, Actor: game.GM, Text: "A cart comes in.", SeenBy: withGM([]string{"ossara"})}
	if by := (game.Event{Kind: game.Time, SeenBy: withGM([]string{"ossara"})}); overdue(by, kept) {
		t.Error("the clock creeping on gave away what was kept for later")
	}
	if by := (game.Event{Kind: game.Time, Text: "1 hour later", SeenBy: withGM([]string{"ossara"})}); !overdue(by, kept) {
		t.Error("an hour went by before something that came first was told")
	}
}

func TestWhatCreptIsPartOfHowLongASceneTook(t *testing.T) {
	for _, c := range []struct{ took, by int }{{25, 25}, {1, 3}} {
		table := watched(t)
		table.rounds = 1
		opened := table.state().Clock
		records(t, table, talk("ossara", 12, "drakkenne")...)
		creep(t, table)
		records(t, table, longer(60, table))
		a := struct {
			Summary string `json:"summary"`
			Took    int    `json:"took"`
		}{"Done.", c.took}
		now, err := &turn{who: game.GM}, error(nil)
		for range 4 { // the GM is stopped once for each thing it may have forgotten
			if _, err = table.endBeat(now, a); err == nil {
				break
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if by := table.state().Clock - opened - 60; by != c.by {
			t.Errorf("a scene of %d minutes took %d", c.took, by)
		}
	}
}

func TestTheGMCanPutTheClockBackOverWhatCrept(t *testing.T) {
	table := watched(t)
	records(t, table, talk("ossara", 20, "drakkenne")...)
	if by := creep(t, table); by != 5 {
		t.Fatalf("it moved %d minutes", by)
	}
	now := &turn{who: game.GM}
	if answer, err := table.passTime(now, timeArgs{Until: "16:29"}); err == nil || !strings.Contains(err.Error(), "It's Day 1, 16:35 already") {
		t.Errorf("before what the GM last said: %q, %v", answer, err)
	}
	if answer, err := table.passTime(now, timeArgs{Until: "16:30"}); err != nil || table.state().Clock != at(1, 16, 30) {
		t.Errorf("it can't be put back: %q, %v", answer, err)
	}
	events := table.Log.Events()
	if e := events[len(events)-1]; table.tell("ossara", e) != "" {
		t.Error("somebody was told that time went backwards")
	}
	if _, err := table.passTime(now, timeArgs{Until: "16:28"}); err == nil {
		t.Error("it was put back past what the GM had said")
	}
	records(t, table, talk("ossara", 12, "drakkenne")...)
	creep(t, table)
	if _, err := table.passTime(now, timeArgs{Until: "16:31"}); err != nil || table.state().Clock != at(1, 16, 31) {
		t.Errorf("it can't be put back a second time: %v", err)
	}
	if _, err := table.deadline(now, deadlineArgs{What: "the bell rings", Hour: "16:20"}); err == nil {
		t.Error("an hour that has just gone was taken for tomorrow's")
	}
	if answer, err := table.deadline(now, deadlineArgs{What: "the bell rings", Hour: "16:20", Day: 2}); err != nil || !strings.Contains(answer, "Day 2, 16:20") {
		t.Errorf("tomorrow's: %q, %v", answer, err)
	}
}

func TestTheClockCanBePutRightInTheMiddleOfATalk(t *testing.T) {
	table := watched(t)
	records(t, table, game.Event{Kind: game.Speech, Actor: "ossara", Text: "Drakkenne, what do you say?", To: []string{"drakkenne"}, SeenBy: withGM([]string{"ossara", "drakkenne"})})
	table.spokenTo["drakkenne"] = "ossara"
	for _, skip := range []timeArgs{{Minutes: 5}, {Until: "17:30"}} {
		if _, err := table.passTime(&turn{who: game.GM}, skip); err == nil {
			t.Errorf("time went by before somebody could answer: %+v", skip)
		}
	}
	if _, err := table.passTime(&turn{who: game.GM}, timeArgs{Until: "16:38"}); err != nil {
		t.Errorf("the clock can't be put right while somebody has yet to answer: %v", err)
	}
}

func TestWordsSentWithAnAttemptAreHeard(t *testing.T) {
	table := watched(t)
	now := &turn{who: "ossara"}
	table.turn = now
	refuse := false
	tool := func(name string, run func() (string, error)) seat.Tool {
		return seat.NewTool(name, "", seat.Object(), func(context.Context, noArgs) (string, error) { return run() })
	}
	tools := table.inStep([]seat.Tool{
		tool("try", func() (string, error) {
			return table.try(now, "ossara", tryArgs{Skill: "athletics", Doing: "Ossara lifts the gate."})
		}),
		tool("say", func() (string, error) {
			if refuse {
				return "", seat.Refuse("Say it another way.")
			}
			return table.say(now, "ossara", sayArgs{Text: "Mind your heads."})
		}),
		tool("act", func() (string, error) {
			return table.act(now, "ossara", actArgs{Text: "Ossara steps back."})
		}),
	})
	use := func(name string, read bool) error {
		table.Reflex = time.Hour
		if read {
			table.Reflex = 0
		}
		i := slices.IndexFunc(tools, func(t seat.Tool) bool { return t.Name == name })
		_, err := tools[i].Run(t.Context(), []byte("{}"))
		return err
	}
	again := func() { now = &turn{who: "ossara"}; table.turn = now }

	if err := errors.Join(use("try", true), use("say", false)); err != nil {
		t.Errorf("words sent with an attempt weren't heard: %v", err)
	}
	if err := use("act", false); !errors.Is(err, waiting) {
		t.Errorf("something else was done as well: %v", err)
	}
	if err := use("say", false); err != nil {
		t.Errorf("their other words weren't heard: %v", err)
	}
	if err := use("say", true); !errors.Is(err, waiting) {
		t.Errorf("they went on once they'd heard that they had to stop: %v", err)
	}
	if err := use("say", false); !errors.Is(err, waiting) {
		t.Errorf("and then again: %v", err)
	}

	again()
	refuse = true
	if err := errors.Join(use("try", true), use("say", false)); err == nil {
		t.Fatal("nothing was refused")
	}
	refuse = false
	if err := use("say", true); err != nil {
		t.Errorf("they couldn't put right what they said with it: %v", err)
	}
	if err := use("say", true); !errors.Is(err, waiting) {
		t.Errorf("they went on after putting it right: %v", err)
	}

	again()
	now.lost = true
	if err := use("say", true); !errors.Is(err, undescribed) {
		t.Errorf("they spoke somewhere that nobody has described: %v", err)
	}

	again()
	if _, err := table.try(now, "ossara", tryArgs{Skill: "athletics", Doing: "Ossara lifts the gate."}); err != nil {
		t.Fatal(err)
	}
	if _, err := table.say(now, "ossara", sayArgs{Text: "Mind your heads."}); !errors.Is(err, waiting) {
		t.Errorf("a person's turn went on after an attempt: %v", err)
	}
}
