package game

import (
	"fmt"
	"slices"
	"strings"
)

// Hours and days in the minutes that a clock counts. Day 1 starts at DayLong.
const (
	Hour      = 60
	DayLong   = 24 * Hour
	NapLong   = Hour
	SleepLong = 8 * Hour
)

// Deadline is something that has to be done, or that will happen, by some time.
type Deadline struct {
	What string `json:"what"`
	Due  int    `json:"due,omitempty"`
	Over bool   `json:"over,omitempty"` // it's been met, or no longer matters
	// Known is who has been told of it. The log says so by who saw the event.
	Known []string `json:"-"`
}

// Coming finds a deadline by what somebody would call it.
func (s State) Coming(what string) (Deadline, bool) {
	words := Words(what)
	for _, same := range []func(Deadline) bool{
		func(d Deadline) bool { return strings.EqualFold(d.What, strings.TrimSpace(what)) },
		func(d Deadline) bool { return Within(words, Words(d.What)) },
	} {
		if i := slices.IndexFunc(s.Deadlines, same); i >= 0 {
			return s.Deadlines[i], true
		}
	}
	return Deadline{}, false
}

func (s *State) deadline(e Event) {
	d := *e.Deadline
	i := slices.IndexFunc(s.Deadlines, func(old Deadline) bool { return old.What == d.What })
	all := slices.Clone(s.Deadlines)
	d.Known = slices.Clone(e.SeenBy)
	if i >= 0 {
		for _, id := range all[i].Known {
			if !slices.Contains(d.Known, id) {
				d.Known = append(d.Known, id)
			}
		}
		all = slices.Delete(all, i, i+1)
	}
	if !d.Over {
		all = append(all, d)
		slices.SortStableFunc(all, func(a, b Deadline) int { return a.Due - b.Due })
	}
	s.Deadlines = all
}

// tell moves the clock on. The hour is the same for everybody.
func (s *State) tell(e Event) {
	if e.Clock == 0 {
		return
	}
	if e.Clock-s.Clock >= DayLong { // nobody goes a day without sleep
		clear(s.Tended)
	}
	s.Clock, s.Light = e.Clock, e.Light
	if e.Kind != Rest || !e.Long {
		return
	}
	for _, id := range e.Who {
		s.Slept[id] = e.Clock
	}
}

// Span is a length of time in words.
func Span(minutes int) string {
	count := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	days, hours, left := minutes/DayLong, minutes%DayLong/Hour, minutes%Hour
	switch {
	case days > 0 && hours > 0:
		return count(days, "day") + " and " + count(hours, "hour")
	case days > 0:
		return count(days, "day")
	case hours > 0 && left > 0:
		return count(hours, "hour") + " and " + count(left, "minute")
	case hours > 0:
		return count(hours, "hour")
	}
	return count(left, "minute")
}
