package table

import (
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has what the Game Master waits for before going on. The callers of
// everything in it hold mu, except for ranLong, unfinished
// and windingUp.

const (
	// maxExtra is how many rounds past its length a scene can go on for because
	// somebody no person plays still has something unfinished in it.
	maxExtra = 3
	// maxStuck is when a scene closes whatever is unfinished in it, so that a GM who
	// never settles something can't keep a game there for good.
	maxStuck = 4 * maxRounds
	// longWait is how many minutes can go by without asking a person what they do.
	longWait = 30
)

// leaving is what the GM is about to do, as it seems to somebody who has been
// spoken to and hasn't answered.
type leaving struct {
	matters func(id, by string) bool // whether it does to them, by whoever spoke
	skips   bool                     // whether their moment is gone, and not only put off
}

// allBehind is leaving everybody's moment behind, as when a scene ends or time passes.
var allBehind = leaving{func(string, string) bool { return true }, true}

// fromThem is one person being about to speak again, or to go.
func fromThem(who string) leaving {
	return leaving{func(_, by string) bool { return by == who }, false}
}

// splitting is these people going somewhere.
func splitting(going []string) leaving {
	return leaving{func(id, by string) bool { return slices.Contains(going, id) != slices.Contains(going, by) }, true}
}

// unheard stops the GM once in a turn from going on while one of the party has
// just been asked something and hasn't had the chance to answer. A remark holds nothing
// up unless a person plays whoever it was made to. Nothing skips over a person like
// that, however often the GM asks, even if whoever spoke has gone: they can always
// pass.
func (t *Table) unheard(now *turn, on leaving) error {
	waiting := t.unanswering(on)
	if i := slices.IndexFunc(waiting, func(id string) bool { return t.played.seated[id] }); on.skips && i >= 0 {
		return seat.Refuse("%s has just been spoken to by %s, and a person plays them, so what they do about it is theirs to say. Hand over to them first.", t.name(waiting[i]), t.name(t.spokenTo[waiting[i]]))
	}
	if len(waiting) == 0 {
		return nil
	}
	if !now.once("somebody waiting to answer") { // they say there's nothing to answer
		for _, id := range waiting {
			delete(t.spokenTo, id)
		}
		return nil
	}
	return seat.Refuse("%s has just been asked something by %s, and hasn't had the chance to answer. Hand over to them first. If there's nothing to answer, do it again just as you did.", t.name(waiting[0]), t.name(t.spokenTo[waiting[0]]))
}

// unanswering is whoever of the party has been spoken to, and still has to have the turn
// in which they could answer.
func (t *Table) unanswering(on leaving) []string {
	s := t.state()
	return slices.DeleteFunc(t.able(s.Present()), func(id string) bool {
		by, spoken := t.spokenTo[id]
		if !spoken || !on.matters(id, by) {
			return true
		}
		if t.played.seated[id] {
			return false
		}
		return !t.questioned(id, by) || !slices.Contains(s.Beside(id), by)
	})
}

// unasked stops the GM from going on while a person has asked for a turn. If a
// long time is about to go by, it also stops the GM once in a turn when others
// have had turns since a person last did, because what happens in that time is
// theirs to say.
func (t *Table) unasked(now *turn, minutes int) error {
	people := slices.DeleteFunc(t.able(t.state().Present()), func(id string) bool { return !t.played.seated[id] })
	if i := slices.IndexFunc(people, func(id string) bool { return slices.Contains(t.played.eager, id) }); i >= 0 {
		return seat.Refuse("%s has something to do before that. Hand over to them first.", t.name(people[i]))
	}
	if err := t.dwelt(now, minutes); err != nil {
		return err
	}
	i := slices.IndexFunc(people, func(id string) bool { return t.silent[id] > 0 })
	if i < 0 || minutes < longWait || !now.once("a long time going by") {
		return nil
	}
	return seat.Refuse("Others have had turns since %s last did, and %s goes by here. Hand over to them first, and ask what they do before it does. If they've already said, do it again just as you did.", t.name(people[i]), game.Span(minutes))
}

// dwelt stops the GM once in a turn from letting a long time go by when somebody has
// been told something that nobody else was, and has had no turn to do anything about it.
func (t *Table) dwelt(now *turn, minutes int) error {
	if minutes < longWait {
		return nil
	}
	for _, id := range t.able(t.state().Present()) {
		if t.hasNews(id) && now.once("news that only one of them has") {
			return seat.Refuse("%s has just been told something that nobody else was, and has had no turn since. Hand over to them before %s goes by. If there's nothing they'd do about it, do this again just as you did.", t.name(id), game.Span(minutes))
		}
	}
	return nil
}

// hasNews is whether the last that somebody was told was for them alone, and their
// turn hasn't come since.
func (t *Table) hasNews(id string) bool {
	for _, e := range slices.Backward(t.Log.Events()) {
		switch {
		case e.Kind == game.Beat || (e.Actor == id && e.Kind != game.Hurt) || (e.Kind == game.Prompt && slices.Contains(e.Who, id)):
			return false
		case e.Kind == game.Narration && e.Witnessed(id):
			return len(party(e.SeenBy)) == 1
		}
	}
	return false
}

// ranLong is whether a scene has run its length. It goes on for as long as a person
// has something unfinished in it, and for a little longer if anybody else has. The
// caller doesn't hold mu.
func (t *Table) ranLong() bool {
	if t.rounds < maxRounds || t.rounds >= maxStuck {
		return t.rounds >= maxStuck
	}
	people, others := t.unfinished()
	return len(people) == 0 && (len(others) == 0 || t.rounds >= maxRounds+maxExtra)
}

// unfinished is what still has to be done or answered in this scene, in words for
// the GM: what matters to a person, and what only matters to the rest.
func (t *Table) unfinished() (people, others []string) {
	s := t.state()
	t.mu.Lock()
	defer t.mu.Unlock()
	add := func(id, what string) {
		if t.played.seated[id] {
			people = append(people, what)
		} else {
			others = append(others, what)
		}
	}
	for _, a := range s.Pending { // the GM settles the rest's before a scene can end, and they needn't answer it
		if !t.played.seated[a.Actor] {
			continue
		}
		add(a.Actor, t.name(a.Actor)+" hasn't heard how this went: "+strings.TrimSuffix(a.Text, "."))
	}
	for _, w := range s.Wished() {
		add(w.Actor, t.name(w.Actor)+" "+t.wanting(w))
	}
	for _, id := range t.able(s.Present()) {
		by, spoken := t.spokenTo[id]
		switch {
		case slices.Contains(t.played.eager, id):
			add(id, t.name(id)+" has asked for a turn")
		case spoken && (t.played.seated[id] || t.questioned(id, by)):
			add(id, t.name(id)+" hasn't answered "+t.name(by))
		case slices.Contains(t.promised(), id):
			add(id, t.name(id)+" hasn't had the turn you gave them")
		}
	}
	return people, others
}

// wantsAnswer is words that ask for some, besides a question.
var wantsAnswer = regexp.MustCompile(`(?i)\?|\b(?:tell|answer|show) (?:me|us)\b`)

// questioned is whether one person asked another for an answer the last time they
// spoke to them, in anything they said before somebody else did something.
func (t *Table) questioned(id, by string) bool {
	found := false
	for _, e := range slices.Backward(t.Log.Events()) {
		if !e.Witnessed(id) || !e.Played() {
			continue
		}
		if found && e.Actor != by {
			return false
		}
		if e.Kind != game.Speech || e.Actor != by {
			continue
		}
		if found = true; wantsAnswer.MatchString(e.Text) {
			return true
		}
	}
	return false
}

// promised is whoever the GM handed over to and who hasn't had that turn yet, because
// the round stopped before it got to them.
func (t *Table) promised() []string {
	return slices.DeleteFunc(t.able(t.owed), func(id string) bool {
		_, asked := t.questions[id]
		return !asked
	})
}

// passedOver stops the GM once in a turn from ending a scene that somebody has still
// to have a turn in. Nobody ends it on a person.
func (t *Table) passedOver(now *turn) error {
	waiting := t.promised()
	if len(waiting) == 0 {
		return nil
	}
	if i := slices.IndexFunc(waiting, func(id string) bool { return t.played.seated[id] }); i >= 0 {
		return seat.Refuse("You gave %s a turn in this scene, and it hasn't come yet. A person plays them, so hand over to them first.", t.name(waiting[i]))
	}
	if (t.rounds >= maxRounds+maxExtra && !t.lastScene()) || !now.once("somebody still to have their turn") {
		return nil
	}
	return seat.Refuse("You gave %s a turn in this scene, and it hasn't come yet. Hand over to them first. If there's nothing left here for them to do, do it again just as you did.", strings.Join(t.names(waiting), " and "))
}

// windingUp is how the GM brings a scene that has run its length to an end without
// cutting anybody off.
func (t *Table) windingUp() string {
	people, others := t.unfinished()
	return "This scene has run its length, but it can't end yet: " + strings.Join(append(people, others...), "; ") + ". See to that and start nothing new here. Then wrap it up: give them a reason to go on, such as the hour, the weather or somebody waiting, and ask whether there's anything else they want to do here before they do."
}

// willing stops the GM from putting one of the party somewhere they haven't said
// they'd go. If a person plays them, they have to have had the chance to say so
// since they got where they are.
func (t *Table) willing(now *turn, ids []string, a moveArgs) error {
	s, setting := t.state(), t.rounds == 0
	if s.Past == game.Telling || now.purpose != toPlay {
		return nil
	}
	ids = t.unwilling(s, ids, a)
	if setting && t.unbegun() { // whoever hasn't been put anywhere yet has come from nowhere
		ids = slices.DeleteFunc(ids, func(id string) bool { return s.Places[id] == game.OpeningPlace })
	}
	switch explained := strings.TrimSpace(a.Why) != ""; {
	case len(ids) == 0 || ((a.Taken || setting) && explained):
		return nil
	case a.Taken:
		return seat.Refuse("Say in why how they're taken.")
	case setting && now.once("setting a scene somewhere else"):
		return seat.Refuse("Say in why how %s came to be there, or it'll make no sense to them. If they've just said so themselves, do it again just as you did.", strings.Join(t.names(ids), " and "))
	case setting:
		return nil
	}
	if i := slices.IndexFunc(ids, func(id string) bool { return t.played.seated[id] && !t.hadTurnHere(id) }); i >= 0 {
		return seat.Refuse("A person plays %s, and hasn't had the chance to say whether they'd go. Hand over to them first. If they're taken or carried, use taken, and say how in why.", t.name(ids[i]))
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return t.agreed(id, a.Agreed) })
	if len(ids) == 0 || !now.once("moving people who haven't said they'd go") {
		return nil
	}
	return seat.Refuse("Where they go is up to %s. If they haven't agreed to go, give them a reason to, and hand over: they can go by themselves. If they're taken or carried, use taken, and say how in why. If they have agreed, put what they said in agreed, or do it again just as you did.", strings.Join(t.names(ids), " and "))
}

// unbegun is whether none of the party has done anything since the story opened.
func (t *Table) unbegun() bool {
	for _, e := range slices.Backward(t.Log.Events()) {
		switch {
		case e.Kind == game.Arrival:
			return true
		case e.Kind == game.Beat || (e.Actor != game.GM && (e.Played() || e.Walked())):
			return false
		}
	}
	return false
}

// unwilling is who, of these, nothing on record says would go.
func (t *Table) unwilling(s game.State, ids []string, a moveArgs) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool {
		return game.Outside(id) || s.Helpless(id) || s.Places[id] == a.Place || s.Wishes[id].Wants == game.ToGo || s.Bound[id] != ""
	})
}

// agreed is whether one of these is something that a person has said or done since
// they got where they are. What it amounts to is for the GM to judge.
func (t *Table) agreed(id string, words []string) bool {
	for _, e := range t.Log.Events()[t.cameHere(id):] {
		if e.Actor == id && e.Played() && slices.ContainsFunc(words, func(w string) bool { return seat.Quotes(e.Text, w) }) {
			return true
		}
	}
	return false
}

// cameHere is how much had happened when somebody got where they are.
func (t *Table) cameHere(id string) int {
	for i, e := range slices.Backward(t.Log.Events()) {
		if e.Puts(id) || (e.Walked() && e.Actor == id) {
			return i + 1
		}
	}
	return 0
}

// hadTurnHere is whether somebody has had a turn since they got where they are.
func (t *Table) hadTurnHere(id string) bool {
	events := t.Log.Events()
	for i, e := range slices.Backward(events) {
		if e.Actor == id && (e.Played() || e.Walked()) {
			return true
		}
		if e.Puts(id) {
			return t.turned[id] > i
		}
	}
	return t.turned[id] > 0
}
