package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps the time of day, and what is due by when. The clock moves when
// a scene ends, somebody rests or the GM says that time passes, and creeps on by itself
// in between (creeping.go).

const (
	longestScene = 12 * game.Hour
	longestSkip  = 100 * game.DayLong
	aMoment      = 10               // how many minutes out the clock can be found to be in the middle of a conversation, as when a bell strikes
	soon         = 3 * game.DayLong // how far ahead the GM is reminded of what's coming
)

type (
	timeArgs struct {
		Minutes int    `json:"minutes"`
		Until   string `json:"until"`
		Day     int    `json:"day"`
	}
	deadlineArgs struct {
		What string   `json:"what"`
		Hour string   `json:"hour"`
		Day  int      `json:"day"`
		Over bool     `json:"over"`
		To   []string `json:"to"`
	}
)

func (t *Table) clockTools() []seat.Tool {
	return []seat.Tool{
		seat.NewTool("pass_time", "Move the clock on, when a journey, a job or a wait takes longer than talking about it. The table keeps the time, has it creep on by itself as people talk, and says what falls due. Then narrate it. For sleep, use rest.",
			seat.Object(
				seat.Maybe(seat.Number("minutes", "How long it takes.")),
				seat.Maybe(seat.Text("until", "Or the hour it goes on to, such as \"18:30\". If the clock has just crept past an hour you meant it to be, this puts it back.")),
				seat.Maybe(seat.Number("day", "With until: the number of the day, if it isn't the next time it's that hour."))),
			gmTool(t, t.passTime)),
		seat.NewTool("deadline", "Have the table remember something that must be done, or that will happen, by a time. Whoever knows of it is reminded, and you're told when it falls due. Strike it when it's been met or no longer matters.",
			seat.Object(
				seat.Brief("what", maxNotes, "What it is, in a few words, as those who know of it would say it. Use the same words to change or strike it."),
				seat.Maybe(seat.Text("hour", "When, such as \"18:30\". Leave out to strike it, or to tell more people.")),
				seat.Maybe(seat.Number("day", "The number of the day, if it isn't the next time it's that hour.")),
				seat.Maybe(seat.Flag("over", "true to strike it.")),
				seat.Maybe(seat.List("to", "Who has just learnt of it: names, or \"everyone\". Leave out if only you know."))),
			gmTool(t, t.deadline)),
	}
}

// startClock sets the time a story opens at, and what is already coming.
func (t *Table) startClock() error {
	s := t.state()
	if s.Clock > 0 {
		return nil
	}
	t.unsure = s.Begun // saved before there was a clock
	when := t.Campaign.Time
	present := withGM(t.Campaign.Playing(s))
	if _, err := t.write(game.Event{Kind: game.Time, Clock: when.Opens(), Light: when.Light(when.Opens()), SeenBy: present}); err != nil {
		return err
	}
	for _, c := range when.Coming {
		known := present
		if !c.Known {
			known = withGM(nil)
		}
		if _, err := t.write(game.Event{Kind: game.Due, Deadline: &game.Deadline{What: c.What, Due: c.Due()}, SeenBy: known}); err != nil {
			return err
		}
	}
	return nil
}

// taking is an event that takes some time. There is no clock in a prologue.
func (t *Table) taking(e game.Event, minutes int) game.Event {
	if now := t.state().Clock; now > 0 {
		e.Clock = now + minutes
		e.Light = t.Campaign.Time.Light(e.Clock)
	}
	return e
}

// passed is what the GM is told once the clock has moved: the hour, and whatever
// that brought.
func (t *Table) passed(before int) string {
	s := t.state()
	if s.Clock == 0 {
		return ""
	}
	t.unsure = false
	told := " It's " + t.Campaign.Time.Dated(s.Clock) + "."
	for _, d := range s.Deadlines {
		if d.Due > before && d.Due <= s.Clock {
			told += fmt.Sprintf(" This fell due at %s: %s. Say what comes of it, then strike it with deadline.", t.Campaign.Time.Dated(d.Due), d.What)
		}
	}
	return told
}

func (t *Table) passTime(now *turn, a timeArgs) (string, error) {
	s := t.state()
	if s.Past == game.Telling {
		return "", movesByItself
	}
	if answer, done, err := t.putBack(a); done {
		return answer, err
	}
	if err := t.nothingPending(); err != nil {
		return "", err
	}
	if err := t.nobodyDying(s.Present()); err != nil {
		return "", err
	}
	minutes := a.Minutes
	if a.Until != "" {
		clock, err := t.when(a.Until, a.Day)
		if err != nil {
			return "", err
		}
		minutes = clock - s.Clock
	}
	if minutes <= 0 || minutes > longestSkip {
		return "", seat.Refuse("It's %s. Say how many minutes pass, or an hour that's still to come.", t.Campaign.Time.Dated(s.Clock))
	}
	if a.Until == "" || minutes > aMoment { // otherwise they're only putting the clock right
		if err := t.unheard(now, allBehind); err != nil {
			return "", err
		}
	}
	if err := t.unasked(now, minutes); err != nil {
		return "", err
	}
	if err := t.stillHere(now, minutes); err != nil {
		return "", err
	}
	later := t.taking(game.Event{Kind: game.Time, Actor: game.GM, Text: capital(game.Span(minutes) + " later"), SeenBy: t.aware(s)}, minutes)
	if _, err := t.write(later); err != nil {
		return "", err
	}
	if err := t.lapse(); err != nil {
		return "", err
	}
	answer := later.Text + "."
	if minutes >= game.DayLong { // nobody goes a day without sleep off stage
		for _, id := range s.Present() {
			how, err := t.rested(id, true, "")
			if err != nil {
				return "", err
			}
			answer += " " + how
		}
	}
	return answer + t.passed(s.Clock), nil
}

// when is a time on the clock: the next time it's that hour, or on that day.
func (t *Table) when(hour string, day int) (int, error) {
	into, err := campaign.ReadHour(strings.TrimSpace(hour))
	if err != nil {
		return 0, seat.Refuse("%s.", capital(err.Error()))
	}
	now := t.state().Clock
	if day > 0 {
		return day*game.DayLong + into, nil
	}
	last := lastTime(now, into)
	return last + game.DayLong, t.alreadyPast(now, last)
}

func (t *Table) deadline(_ *turn, a deadlineArgs) (string, error) {
	s := t.state()
	if s.Past == game.Telling {
		return "", movesByItself
	}
	d := game.Deadline{What: strings.TrimSuffix(strings.Join(strings.Fields(a.What), " "), ".")}
	if d.What == "" || tooLong(d.What, maxNotes) {
		return "", seat.Refuse("Say what it is in a few words.")
	}
	old, have := s.Coming(d.What)
	if have {
		d.What, d.Due = old.What, old.Due
	}
	if a.Over {
		if !have {
			return "", seat.Refuse("There's nothing coming called that.%s", listed(t.coming(s)))
		}
		d.Over = true
		return t.record(game.Event{Kind: game.Due, Actor: game.GM, Deadline: &d, SeenBy: old.Known}, "Struck.")
	}
	if a.Hour == "" && !have {
		return "", seat.Refuse("Say when, such as 18:30, in hour.")
	}
	if a.Hour != "" {
		due, err := t.when(a.Hour, a.Day)
		if err != nil {
			return "", err
		}
		if due <= s.Clock {
			return "", seat.Refuse("It's %s already.", t.Campaign.Time.Dated(s.Clock))
		}
		d.Due = due
	}
	known := withGM(nil)
	if len(a.To) > 0 {
		var err error
		if known, err = t.audience(a.To); err != nil {
			return "", err
		}
	}
	for _, id := range old.Known { // they'd hear that it has moved
		if !slices.Contains(known, id) {
			known = append(known, id)
		}
	}
	return t.record(game.Event{Kind: game.Due, Actor: game.GM, Deadline: &d, SeenBy: known}, fmt.Sprintf("%s: %s, in %s.", d.What, t.Campaign.Time.Dated(d.Due), game.Span(d.Due-s.Clock)))
}

func capital(s string) string {
	letters := []rune(s)
	return strings.ToUpper(string(letters[:1])) + string(letters[1:])
}

func listed(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return " " + strings.Join(lines, " ")
}

// coming is what the GM is reminded of: what's due soon, or has passed and is
// still to be dealt with.
func (t *Table) coming(s game.State) []string {
	var lines []string
	for _, d := range s.Deadlines {
		about := "only you know"
		if known := slices.DeleteFunc(slices.Clone(d.Known), func(id string) bool { return id == game.GM }); len(known) > 0 {
			about = "known to " + strings.Join(t.names(known), ", ")
		}
		switch {
		case d.Due <= s.Clock:
			lines = append(lines, fmt.Sprintf("Fell due at %s, and still to be dealt with: %s (%s).", t.Campaign.Time.Dated(d.Due), d.What, about))
		case d.Due-s.Clock <= soon:
			lines = append(lines, fmt.Sprintf("Coming at %s, in %s: %s (%s).", t.Campaign.Time.Dated(d.Due), game.Span(d.Due-s.Clock), d.What, about))
		}
	}
	return lines
}

// hour tells the GM the time.
func (t *Table) hour(s game.State) []string {
	if s.Clock == 0 {
		return nil
	}
	now := fmt.Sprintf("It's %s, and %s outside.", t.Campaign.Time.Dated(s.Clock), map[string]string{game.Day: "light", game.Night: "dark"}[s.Light])
	if t.unsure {
		now += " The table has only just started keeping the time in this game. If it's later than that, put it right with pass_time before anything else."
	}
	return append([]string{now}, t.coming(s)...)
}

// time tells somebody the hour, and what they know to be coming.
func (t *Table) time(id string) string {
	clock := t.state().Clock
	if clock == 0 {
		return ""
	}
	told := "It's " + t.Campaign.Time.Say(clock) + "."
	if t.sinceClock(id) {
		told = "It was " + t.Campaign.Time.Say(clock) + " when you last knew the hour, and a little time has gone by since."
	}
	for _, d := range t.known(id).Deadlines {
		if d.Due > clock {
			told += fmt.Sprintf(" By %s, in %s: %s.", t.Campaign.Time.Say(d.Due), game.Span(d.Due-clock), d.What)
		} else {
			told += fmt.Sprintf(" It's past %s, which was the time for this: %s.", t.Campaign.Time.Say(d.Due), d.What)
		}
	}
	return told + "\n\n"
}

// aWhile is how many things have to be said and done before the hour that people
// were last told is a little out. The clock itself waits for the GM.
const aWhile = 8

// sinceClock is whether that much has happened in front of somebody since the clock
// last moved.
func (t *Table) sinceClock(id string) bool {
	seen := 0
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Clock > 0 {
			return false
		}
		if e.Played() && e.Witnessed(id) {
			seen++
		}
		if seen == aWhile {
			return true
		}
	}
	return false
}
