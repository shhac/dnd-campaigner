package table

import (
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has the clock creep on by itself while people talk, since a Game Master
// moves it on for a journey and forgets the conversation.

// aMinute is how many things are said and done in one, going by how long Game
// Masters say that their scenes took.
const aMinute = 4

// creeps moves the clock on by about as long as everything since the GM's last turn
// took. A fight is over in moments, however much is said about it.
func (t *Table) creeps() error {
	events, s := t.Log.Events(), t.state()
	lately := events[t.timed:]
	t.timed = len(events)
	if s.Clock == 0 { // there is none in a prologue
		return nil
	}
	for i, e := range slices.Backward(lately) {
		if e.Clock > 0 {
			lately = lately[i+1:]
			break
		}
	}
	if slices.ContainsFunc(lately, func(e game.Event) bool { return e.Attack }) || t.nobodyDying(s.Present()) != nil {
		return nil
	}
	minutes := longest(lately, s.Present())
	if minutes == 0 {
		return nil
	}
	if _, err := t.write(t.taking(game.Event{Kind: game.Time, SeenBy: t.aware(s)}, minutes)); err != nil {
		return err
	}
	return t.lapse()
}

// longest is the minutes that went by for whoever lived through the most, because
// what people do in different places goes on at once.
func longest(events []game.Event, ids []string) int {
	most := 0
	for _, id := range ids {
		lived := 0
		for _, e := range events {
			if e.Played() && e.Witnessed(id) {
				lived++
			}
		}
		most = max(most, lived)
	}
	if most == 0 {
		return 0
	}
	return max(1, (most+aMinute/2)/aMinute)
}

// aware is everyone who would notice time going by.
func (t *Table) aware(s game.State) []string {
	return withGM(perceiving(s, append(s.Present(), s.Outsiders()...), "", ""))
}

// crept is how far the clock has come by itself since the last of some events.
func (t *Table) crept(since func(game.Event) bool) int {
	total, clock := 0, 0
	for _, e := range t.Log.Events() {
		if since(e) {
			total = 0
		}
		if e.Clock == 0 {
			continue
		}
		if e.Crept() && clock > 0 {
			total += e.Clock - clock
		}
		clock = e.Clock
	}
	return total
}

func opensScene(e game.Event) bool { return e.Kind == game.Beat || e.Kind == game.Session }

// saysHour is the clock being moved on in front of everybody.
func saysHour(e game.Event) bool { return e.Clock > 0 && !e.Crept() }

// putBack has the clock say an hour that it has just crept past, if that's what the
// GM means, since nobody was told that it had.
func (t *Table) putBack(a timeArgs) (answer string, done bool, err error) {
	into, wrong := campaign.ReadHour(strings.TrimSpace(a.Until))
	if a.Until == "" || wrong != nil {
		return "", false, nil
	}
	s := t.state()
	clock := lastTime(s.Clock, into)
	if a.Day > 0 {
		clock = a.Day*game.DayLong + into
	}
	if back := s.Clock - clock; back <= 0 || back > t.crept(saysHour) {
		return "", false, nil
	}
	answer, err = t.record(game.Event{Kind: game.Time, Actor: game.GM, Clock: clock, Light: t.Campaign.Time.Light(clock), SeenBy: t.aware(s)},
		"The clock had crept on a little, and it's back at "+t.Campaign.Time.Dated(clock)+".")
	return answer, true, err
}

// lastTime is when it was last some hour of the day, which may be now.
func lastTime(now, into int) int {
	clock := now/game.DayLong*game.DayLong + into
	if clock > now {
		clock -= game.DayLong
	}
	return clock
}

// alreadyPast stops the GM from naming an hour that has just gone, which would be
// taken for tomorrow's.
func (t *Table) alreadyPast(now, clock int) error {
	if now-clock >= game.Hour {
		return nil
	}
	return seat.Refuse("It's %s already. If you mean tomorrow, give the day as well.", t.Campaign.Time.Dated(now))
}
