package table

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has everybody keep a note on each person they've had to do with, and
// look at it when they meet again. Code picks the moment, because a model in the
// middle of a scene doesn't stop to think what it makes of somebody.

const (
	// manyDealings is how many things somebody has to have said or done in front of
	// another before there's anything new to note about them.
	manyDealings = 3
	// moreDealings is the same for somebody they have a note on already.
	moreDealings = 8
	// maxAbout is how many people somebody is asked about at once. The rest can wait
	// until there's more to say of them.
	maxAbout  = 4
	maxRegard = 320
	// maxTallies is how many things they're reminded of between them and one other.
	maxTallies = 8
)

type regardArgs struct {
	Who  string `json:"who"`
	Note string `json:"note"`
}

func regardField() seat.Field {
	return seat.Maybe(seat.Each("people", "Your notes on people: what each is to you now, how you feel about them, and what's unsettled between you.",
		seat.Text("who", "One person, by the name you know them by."),
		seat.Text("note", fmt.Sprintf("A sentence or two in your own words, of at most %d letters. It takes the place of your last note on them, so keep whatever still holds.", maxRegard))))
}

func (t *Table) journalTool(id string) seat.Tool {
	about, fields := "Write in your private journal, and keep your notes on people. Nobody else ever reads it, the Game Master included.",
		[]seat.Field{seat.Maybe(seat.Text("text", "What you want to remember, apart from your notes on people.")), regardField()}
	if game.Outside(id) {
		about = "Write down what you want to remember, and keep your notes on people. Nobody you meet ever reads it."
	} else {
		fields = append(fields, lessonField(), wonderingField())
	}
	return seat.NewTool("journal", about, seat.Object(fields...),
		during(t, id, recording, func(now *turn, a journalArgs) (string, error) { return t.journal(now, id, a) }))
}

func (t *Table) journal(now *turn, id string, a journalArgs) (string, error) {
	if now.purpose == toGrow {
		return "", seat.Refuse("You've written that already. Choose with grow.")
	}
	if len(a.People) == 0 || (now.closing() && !game.Outside(id)) {
		if strings.TrimSpace(a.Text) == "" {
			return "", seat.Refuse("Put what you want to remember in text. The rest goes with it.")
		}
		if err := needs(a.Text); err != nil {
			return "", err
		}
	}
	lesson := strings.TrimSpace(a.Learnt)
	if tooLong(lesson, maxLesson) {
		return "", seat.Refuse("Say what you've learnt in one sentence.")
	}
	notes, strangers, err := t.regards(id, a.People)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(a.Text) != "" {
		notes = append(notes, game.Event{Kind: game.Journal, Actor: id, Text: a.Text, Lesson: lesson, Wondering: t.wonders(id, a.Wondering)})
	}
	for _, e := range notes {
		if e.SeenBy = []string{id}; game.Outside(id) {
			e.SeenBy = withGM(e.SeenBy) // who has them in hand between one entrance and the next
		}
		if _, err := t.write(e); err != nil {
			return "", err
		}
	}
	if len(strangers) > 0 {
		return fmt.Sprintf("Written, but not your note on %s, whom you haven't met. Name people as you know them.", strings.Join(strangers, " or ")), nil
	}
	return "Written.", nil
}

// regards are somebody's notes on people, and whoever they named that they don't know.
func (t *Table) regards(id string, all []regardArgs) (notes []game.Event, strangers []string, err error) {
	met := t.known(id)
	for _, a := range all {
		about, ok := t.whoever(id, a.Who)
		if !ok || about == id || !t.hasMet(id, about, met) {
			strangers = append(strangers, fmt.Sprintf("%q", a.Who))
			continue
		}
		if err := needs(a.Note); err != nil {
			return nil, nil, err
		}
		if tooLong(a.Note, maxRegard) {
			return nil, nil, seat.Refuse("Keep your note on %s to a sentence or two, of at most %d letters.", a.Who, maxRegard)
		}
		notes = append(notes, game.Event{Kind: game.Noted, Actor: id, Who: []string{about}, Text: strings.TrimSpace(a.Note)})
	}
	return notes, strangers, nil
}

// prompted is when each person was last asked for their notes, and about whom.
type prompted struct {
	at     int
	who    map[string]int
	before *prompted // how it was before they were last asked, until they've written
	again  bool      // they've been asked that twice
}

// dealings is whoever somebody has seen enough of since they last wrote about
// them, those they've seen most of first.
func (t *Table) dealings(id string) []string {
	since, seen := maps.Clone(t.prompted[id].who), map[string]int{}
	if since == nil {
		since = map[string]int{}
	}
	events := game.Witnessed(t.Log.Events(), id)
	for _, e := range events {
		if e.Kind == game.Noted && e.Actor == id {
			since[e.Who[0]] = max(since[e.Who[0]], e.Seq)
		}
	}
	for _, e := range events {
		if slices.Contains([]game.Kind{game.Speech, game.Action, game.Attempt}, e.Kind) && e.Actor != id && e.Seq > since[e.Actor] {
			seen[e.Actor]++
		}
	}
	who := slices.DeleteFunc(slices.Sorted(maps.Keys(seen)), func(other string) bool {
		if since[other] > 0 {
			return seen[other] < moreDealings
		}
		return seen[other] < manyDealings
	})
	slices.SortStableFunc(who, func(a, b string) int { return seen[b] - seen[a] })
	return who
}

// occasion is whom somebody should write about as their turn starts. That's when
// a scene has ended or they've gone elsewhere since they last did, or when
// one of them has gone.
func (t *Table) occasion(id string) []string {
	since := t.prompted[id].at
	var gone []string
	all := false
	for _, e := range t.Log.Events() {
		e = e.For(id)
		switch {
		case e.Kind == game.Noted && e.Actor == id:
			since = max(since, e.Seq)
			all, gone = false, nil
		case e.Seq <= since:
		case e.Kind == game.Beat, e.Kind == game.Move && slices.Contains(e.Who, id):
			all = true
		case e.Witnessed(id) && ((e.Kind == game.Passing && e.Closed) || (e.Walked() && e.Actor != id)):
			gone = append(gone, e.Who...)
		}
	}
	if !all && len(gone) == 0 {
		return nil
	}
	who := t.dealings(id)
	if all {
		return who
	}
	here := t.company(id)
	return slices.DeleteFunc(who, func(other string) bool { return !slices.Contains(gone, other) || slices.Contains(here, other) })
}

// ponder asks somebody for their notes on some people, and doesn't ask again
// until there's more to say.
func (t *Table) ponder(id string, who []string) string {
	last := len(t.Log.Events())
	about := maps.Clone(t.prompted[id].who)
	if about == nil {
		about = map[string]int{}
	}
	for _, other := range who {
		about[other] = last
	}
	before := t.prompted[id]
	before.before = nil
	t.prompted[id] = prompted{at: last, who: about, before: &before}
	return fmt.Sprintf("use journal to note, under people, what you make of them now: %s. A sentence or two each, in your own words: what they are to you, how you feel about them, and what's unsettled. Leave out anybody nothing has changed with.", strings.Join(t.namesTo(id, who[:min(maxAbout, len(who))]), ", "))
}

// pondering is that, for once they've had their turn. Asked before it, they'd break off
// from whatever was going on, and write down what they hadn't done yet.
func (t *Table) pondering(id string) string {
	if t.seated(id) {
		return ""
	}
	who := t.occasion(id)
	if len(who) == 0 {
		return ""
	}
	return "\n\nThat first. Once you've done everything you're going to this turn, and not before, " + t.ponder(id, who)
}

// unwritten has somebody be asked once more, next time, if they've had their turn and
// forgotten.
func (t *Table) unwritten(id string) {
	asked := t.prompted[id]
	if asked.before == nil {
		return
	}
	wrote := slices.ContainsFunc(t.Log.Events()[asked.at:], func(e game.Event) bool {
		return e.Actor == id && (e.Kind == game.Noted || e.Kind == game.Journal)
	})
	if before := *asked.before; !wrote && !before.again {
		before.again = true
		t.prompted[id] = before
		return
	}
	asked.before, asked.again = nil, false
	t.prompted[id] = asked
}

// recollect is what somebody has noted of whoever has joined them, or whom
// they've come to, since they were last told who's there.
func (t *Table) recollect(id string) string {
	here := t.company(id)
	fresh := except(here, t.beside[id])
	t.beside[id] = here
	told := t.unshared(id, fresh)
	if lines := t.regarding(id, t.known(id), fresh); len(lines) > 0 {
		told += "What you have on those who are newly with you:\n" + strings.Join(lines, "\n") + "\n\n"
	}
	return told
}

// regarding is somebody's last note on each of these people, and what they know
// to have happened between them.
func (t *Table) regarding(id string, known game.State, who []string) []string {
	call := t.calls(id)
	var lines []string
	for _, other := range who {
		var parts []string
		if all := known.Regards[id][other]; len(all) > 0 {
			parts = append(parts, "you wrote “"+all[len(all)-1].Words+"”")
		}
		tallies := known.Between(id, other)
		for _, tally := range tallies[:min(maxTallies, len(tallies))] {
			parts = append(parts, tally.Says(call)+ago(t.state().Clock, tally))
		}
		if len(parts) > 0 {
			about := capital(call(other))
			lines = append(lines, "- "+about+": "+strings.Join(parts, ". ")+".")
		}
	}
	return lines
}

// calls is what somebody calls people, themselves included.
func (t *Table) calls(id string) func(string) string {
	return func(of string) string {
		if of == id {
			return "you"
		}
		return t.namesTo(id, []string{of})[0]
	}
}

func ago(clock int, tally game.Repeated) string {
	if tally.When == 0 || clock <= tally.When {
		return ""
	}
	last := ""
	if tally.Times > 1 {
		last = "the last time "
	}
	return ", " + last + game.Span(clock-tally.When) + " ago"
}

// acquainted is everything somebody has on anybody, for a conversation that
// starts afresh.
func (t *Table) acquainted(id string, events []game.Event) string {
	known := game.Replay(game.Witnessed(events, id))
	who := slices.Collect(maps.Keys(known.Regards[id]))
	for _, d := range known.Deeds {
		who = append(append(who, d.By), d.To...)
	}
	slices.Sort(who)
	return strings.Join(t.regarding(id, known, slices.Compact(who)), "\n")
}

const partingPrompt = "You're leaving the story for now, and may be back. This moment is only for you: "

// parts has those outside the party who are going write their notes first.
func (t *Table) parts(ctx context.Context, who []string) error {
	for _, id := range who {
		if about := t.dealings(id); len(about) > 0 && t.chairs[id] != nil {
			now := &turn{who: id, purpose: toRecord}
			if _, err := t.take(ctx, now, partingPrompt+t.ponder(id, about), ""); err != nil && (ctx.Err() != nil || now.failure != nil) {
				return err
			}
		}
		if _, back := t.state().Cast[id]; !back {
			t.stand(id)
			delete(t.beside, id)
		}
	}
	return nil
}

func (t *Table) partings(ctx context.Context) error {
	who := t.going
	t.going = nil
	return t.parts(ctx, who)
}
