package table

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const day = game.DayLong

func at(d, hour, minute int) int { return d*day + hour*60 + minute }

// Ember opens on day 1 at 16:30, and it gets dark there at 18:30.
func TestTheClockMovesWhenItIsTold(t *testing.T) {
	var answers []string
	log, told := spending{until: 3, does: func(int, call) {}, gm: on(1, func(use call) {
		answers = append(answers,
			use("pass_time", m{"minutes": 90}),
			use("pass_time", m{"until": "19:00"}),
			use("pass_time", m{"until": "7:00", "day": 1}),
			use("pass_time", m{}),
			use("pass_time", m{"until": "25:00"}),
			use("pass_time", m{"until": "7:15"}))
	})}.play(t)
	s := now(log)
	if s.Clock != at(2, 7, 15) || s.Light != game.Day {
		t.Errorf("the clock says %d, and it's %s", s.Clock, s.Light)
	}
	for i, want := range []string{"It's Day 1, 18:00.", "It's Day 1, 19:00.", "still to come", "Say how many minutes", "isn't an hour", "It's Day 2, 7:15."} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, without %q", i, answers[i], want)
		}
	}
	if all := strings.Join(told["Ossara"], "\n"); !strings.Contains(all, "12 hours and 15 minutes later. It's Day 2, 7:15]") || !strings.Contains(all, "It's Day 2, 7:15.\n") {
		t.Errorf("Ossara was told: %s", all)
	}
	for _, e := range log.Events() {
		if e.Kind == game.Time && e.Clock == at(1, 19, 0) && e.Light != game.Night {
			t.Error("it was still light at seven")
		}
	}
}

func TestAScenesLengthMovesTheClock(t *testing.T) {
	answer := ""
	log, _ := spending{until: 2, does: func(int, call) {}, gm: on(2, func(use call) {
		use("no_roll", m{"who": "Ossara", "why": "Fine."})
		answer = use("end_beat", m{"summary": "Done.", "took": 9999}) + use("end_beat", m{"summary": "Done.", "took": 25})
	})}.play(t)
	if clock := now(log).Clock; clock != at(1, 16, 55) {
		t.Errorf("the clock says %d after %q", clock, answer)
	}
}

func TestSomethingFallsDue(t *testing.T) {
	var answers []string
	log, told := spending{until: 4, does: func(int, call) {}, gm: func(turn int, use call) {
		switch turn {
		case 1:
			answers = append(answers,
				use("deadline", m{"what": "the bell rings", "hour": "18:00"}),
				use("deadline", m{"what": "the grain is counted", "hour": "20:00", "to": []string{"Ossara"}}),
				use("deadline", m{"what": "the ford", "over": true}),
				use("deadline", m{"what": "the ford"}),
				use("deadline", m{"what": "the bell rings", "to": []string{"Lasinne"}}))
		case 2:
			answers = append(answers, use("pass_time", m{"minutes": 120}), use("pass_time", m{"minutes": 5}), use("deadline", m{"what": "bell", "over": true}))
		}
	}}.play(t)
	for i, want := range []string{"Day 1, 18:00, in 1 hour and 30 minutes", "in 3 hours and 30 minutes", "nothing coming called that", "Say when", "Day 1, 18:00", "This fell due at Day 1, 18:00: the bell rings.", "It's Day 1, 18:35.", "Struck."} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, without %q", i, answers[i], want)
		}
	}
	if strings.Contains(answers[6], "fell due") {
		t.Errorf("it fell due twice: %q", answers[6])
	}
	if all := strings.Join(told["Ossara"], "\n"); !strings.Contains(all, "By Day 1, 20:00, in 1 hour and 25 minutes: the grain is counted.") || strings.Contains(all, "bell") {
		t.Errorf("Ossara was told: %s", all)
	}
	if all := strings.Join(told[game.GM], "\n"); !strings.Contains(all, "the grain is counted (known to Ossara)") || !strings.Contains(all, "the bell rings (known to Lasinne)") {
		t.Errorf("the GM was told: %s", all)
	}
	if left := now(log).Deadlines; len(left) != 1 || left[0].What != "the grain is counted" {
		t.Errorf("still coming: %+v", left)
	}
}

func TestNobodySleepsTwiceInADay(t *testing.T) {
	var answers []string
	log, _ := spending{until: 2, does: func(int, call) {}, gm: on(1, func(use call) {
		night := m{"who": []string{"Ossara"}, "long": true}
		answers = append(answers, use("rest", night), use("rest", night), use("rest", m{"who": []string{"Ossara"}}), use("pass_time", m{"until": "16:30"}), use("rest", night))
	})}.play(t)
	for i, want := range []string{"It's Day 2, 0:30", "won't sleep a night through again before Day 2, 16:30", "It's Day 2, 1:30", "It's Day 2, 16:30", "It's Day 3, 0:30"} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q, without %q", i, answers[i], want)
		}
	}
	if clock := now(log).Clock; clock != at(3, 0, 30) {
		t.Errorf("the clock says %d", clock)
	}
}

func TestDaysThatPassAreSleptThrough(t *testing.T) {
	log, _ := spending{until: 3, does: func(turn int, use call) {
		if turn == 1 {
			use("act", m{"text": "Ossara casts.", "using": uses("1st-level spell slots")})
		}
	}, gm: on(2, func(use call) { use("pass_time", m{"until": "9:00", "day": 12}) })}.play(t)
	if left, _ := has(log, "1st-level spell slots"); left != 2 || now(log).Clock != at(12, 9, 0) {
		t.Errorf("%d slots at %d", left, now(log).Clock)
	}
}

func TestAnOlderGameIsGivenAClock(t *testing.T) {
	log, told := openLog(t), []string{}
	if _, err := log.Record(game.Event{Kind: game.Arrival, Who: []string{"ossara"}, Place: "the gate", SeenBy: []string{game.GM, "ossara"}}); err != nil {
		t.Fatal(err)
	}
	play(t, ember(t, log, 1, newFake(t, func(who string, turn int, words string, use call) error {
		switch {
		case closing(words):
		case who != game.GM:
			use("say", m{"text": "Well."})
		default:
			told = append(told, words)
			if turn == 1 {
				use("pass_time", m{"minutes": 60})
				use("hand_over", handTo("Ossara"))
				return nil
			}
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})))
	if len(told) < 2 || !strings.Contains(told[0], "only just started keeping the time") || strings.Contains(told[1], "only just started") {
		t.Errorf("the GM was told %q", told)
	}
}
