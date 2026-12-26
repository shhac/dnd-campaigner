package table

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has what somebody can do about an attack that is about to land. Whoever
// watches sees them do it, and only they and the GM know what it was.

const (
	maxHow = 300

	unasked = seat.Refusal("There's nothing to react to just now.")

	bracingReminder = "[Right now] Use react with one of those, or pass and let it land."
)

type reactArgs struct {
	With string `json:"with"`
	How  string `json:"how"`
}

// guard is what somebody has done to protect themselves or a friend since their
// last turn began. Like quiet, it's forgotten when a game is continued.
type guard struct {
	reacted bool
	raised  int // how much harder they are to hit
}

// stepIn is what anybody can do for a friend, whatever their sheet says.
var stepIn = campaign.Reaction{Name: "Step in the way", Does: game.Cover, Others: true, Sight: true}

func reactions(c campaign.Character) []campaign.Reaction {
	return append(slices.Clip(c.Sheet.Reactions), stepIn)
}

// waitingOn is everybody who could still do something about an attack, and hasn't
// been asked. Whatever turns it comes first, and what only softens it last. An AI
// who could only step in the way is asked if whoever it's going for looks hurt, and
// not at every blow in a fight.
func (t *Table) waitingOn(b game.Blow) []bracer {
	if after, _ := b.Comes(); !after.Made() {
		return nil
	}
	var turning, covering, softening []bracer
	s := t.state()
	hurt := looksHurt(s, b.Who[0])
	for _, id := range t.near(s, b) {
		c, _ := t.Campaign.Character(id)
		one, turns, covers := bracer{id: id}, false, false
		for _, r := range reactions(c) {
			if !fits(b, r, id, s) {
				continue
			}
			cost, ok := t.toll(ledger{character: c, state: s}, r)
			if !ok {
				continue
			}
			if r.Does == game.Cover {
				if covers = one.trained || hurt || t.played.seated[id]; !covers {
					continue
				}
			} else {
				one.trained = true
				turns = turns || r.Does != game.Reduce
			}
			one.options = append(one.options, game.Option{Name: r.Name, Says: would(r), Cost: cost})
		}
		switch {
		case len(one.options) == 0:
		case turns:
			turning = append(turning, one)
		case covers:
			covering = append(covering, one)
		default:
			softening = append(softening, one)
		}
	}
	return slices.Concat(turning, covering, softening)
}

// looksHurt is whether anybody can see that somebody has been hurt.
func looksHurt(s game.State, id string) bool {
	b, known := s.Bodies[id]
	return known && b.Points != nil && !b.Points.Whole()
}

// bracer is somebody who could do something about an attack, and what. They're
// trained if it's something from their sheet, and not only to step in the way.
type bracer struct {
	id      string
	options []game.Option
	trained bool
}

// near is whoever is there to do something, the one attacked first.
func (t *Table) near(s game.State, b game.Blow) []string {
	target := b.Who[0]
	there := append([]string{target}, except(s.Beside(target), []string{target})...)
	return slices.DeleteFunc(there, func(id string) bool {
		return !t.Campaign.InParty(id) || !slices.Contains(b.Strike.To, id) || s.Helpless(id) || t.guards[id].reacted || b.Answered(id)
	})
}

// fits is whether a reaction is for this attack, and could change it.
func fits(b game.Blow, r campaign.Reaction, id string, s game.State) bool {
	mine := id == b.Who[0]
	if mine && !r.Own || !mine && !r.Others || r.Sight && (b.Strike.Unseen || s.Has(id, game.Blinded)) {
		return false
	}
	after, _ := b.Comes()
	natural, _ := after.Roll.Natural()
	switch r.Does {
	case game.Raise:
		return natural != 20 && after.Roll.Total < after.Need+r.Plus
	case game.Lower:
		return natural != 20 && after.Roll.Total-dice.Most(r.Rolls()) < after.Need
	case game.Worsen:
		return after.Roll.Mode() != dice.Disadvantage
	case game.Cover:
		return !s.Has(id, game.Restrained) && !slices.ContainsFunc(b.Answers, func(a game.Event) bool { return a.Effect == game.Cover })
	}
	return true
}

// toll is what a reaction takes, in words, and whether they have it.
func (t *Table) toll(counts ledger, r campaign.Reaction) (string, bool) {
	what, free, ok := takes(&counts, r)
	if free || !ok {
		return "", ok
	}
	return left(counts.of(what)), true
}

// takes is what a reaction uses up, or that it's free, and whether they have it.
func takes(counts *ledger, r campaign.Reaction) (what campaign.Counted, free, ok bool) {
	if r.Slot > 0 {
		what, ok = lowest(counts, r.Slot)
		return what, false, ok
	}
	if r.Uses == "" {
		return what, true, true
	}
	what, ok = counts.character.Sheet.Find(r.Uses)
	return what, false, ok && counts.of(what).Now > 0
}

func would(r campaign.Reaction) string {
	switch r.Does {
	case game.Raise:
		return fmt.Sprintf("makes you %d harder to hit, now and until your next turn. It would turn this one", r.Plus)
	case game.Lower:
		return "takes " + r.Rolls() + " off the attack, which could make it miss"
	case game.Worsen:
		return "spoils their aim, which could make it miss"
	case game.Cover:
		return "has it go for you instead, and whatever harm it does is yours"
	}
	return "takes " + r.Rolls() + " off the harm it does"
}

func (t *Table) braces(ctx context.Context, b game.Blow, one bracer) error {
	asked := game.Event{Kind: game.Braced, Actor: one.id, Of: b.Seq, Text: t.looming(b, one.id), Options: one.options, SeenBy: []string{game.GM, one.id}}
	if b.Asked == nil || b.Asked.Actor != one.id {
		if _, err := t.write(asked); err != nil {
			return err
		}
	}
	if _, err := t.next(ctx, &turn{who: one.id, purpose: toBrace}, bracing(asked), bracingReminder); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err // the game was stopped while they made up their mind, so they're asked again
	}
	if now := t.state().Blow; now == nil || now.Answered(one.id) {
		return nil
	}
	_, err := t.write(game.Event{Kind: game.Reacted, Actor: one.id, Of: b.Seq, SeenBy: []string{game.GM, one.id}})
	return err
}

// looming is what somebody sees coming, and at whom.
func (t *Table) looming(b game.Blow, to string) string {
	by, at := b.Text, "you"
	if b.Actor != game.GM {
		by = t.namesTo(to, []string{b.Actor})[0]
	}
	if b.Who[0] != to {
		at = t.name(b.Who[0])
	}
	return "About to hit " + at + ": " + by + "."
}

func bracing(e game.Event) string {
	lines := []string{"[Right now] " + e.Text + " There's time for one thing before it does:"}
	for _, o := range e.Options {
		line := "- " + o.Name + ", which " + o.Says + "."
		if o.Cost != "" {
			line += " " + capital(o.Cost) + "."
		}
		lines = append(lines, line)
	}
	return strings.Join(append(lines, "Use react with its name, if it's worth it to you and it's what you'd do, or pass and let it land. This isn't your turn, so there's no time for anything else."), "\n")
}

func (t *Table) reactTool(id string) seat.Tool {
	return seat.NewTool("react", "Only when you're told that an attack is about to land: do something about it.",
		seat.Object(seat.Text("with", "The name of what you do, as you were given it."),
			seat.Maybe(seat.Text("how", "What that looks like to anybody there, in a sentence that names you. Leave out what it's called."))),
		during(t, id, answering, func(now *turn, a reactArgs) (string, error) { return t.react(now, id, a) }))
}

func (t *Table) react(now *turn, id string, a reactArgs) (string, error) {
	blow := t.state().Blow
	if now.purpose != toBrace || blow == nil || blow.Asked == nil || blow.Asked.Actor != id {
		return "", unasked
	}
	c, _ := t.Campaign.Character(id)
	r, ok := campaign.Sheet{Reactions: reactions(c)}.Reaction(a.With)
	if !ok || !slices.ContainsFunc(blow.Asked.Options, func(o game.Option) bool { return o.Name == r.Name }) {
		return "", seat.Refuse("Choose one of these by its name: %s.", optionNames(blow.Asked.Options))
	}
	how := strings.TrimSpace(a.How)
	if how == "" {
		how = c.Name + " " + looks[r.Does]
	}
	if len([]rune(how)) > maxHow {
		return "", seat.Refuse("There's only time for a sentence.")
	}
	counts := ledger{character: c, state: t.state()}
	what, free, ok := takes(&counts, r)
	if !ok {
		return "", seat.Refuse("You have none of that left.")
	}
	e := game.Event{Kind: game.Reacted, Actor: id, Name: r.Name, Effect: r.Does, Of: blow.Seq, SeenBy: []string{game.GM, id}}
	switch r.Does {
	case game.Raise:
		e.Need = r.Plus
	case game.Cover:
		e.Who, e.Need = []string{id}, c.Sheet.Armour+t.guards[id].raised
	case game.Worsen:
		rolled := t.Roll.Hinder(*blow.Roll)
		e.Roll = &rolled
	default:
		rolled, err := t.Roll.Roll(r.Rolls())
		if err != nil {
			return "", err
		}
		e.Roll = &rolled
	}
	if _, err := t.write(e); err != nil {
		return "", err
	}
	if !free {
		counts.change(what, -1)
		if _, err := t.write(game.Event{Kind: game.Tally, Actor: id, Counts: counts.changed, Of: blow.Seq, SeenBy: []string{game.GM, id}}); err != nil {
			return "", err
		}
	}
	mine := guard{reacted: true}
	if r.Does == game.Raise {
		mine.raised = e.Need
	}
	t.guards[id] = mine
	return t.record(game.Event{Kind: game.Action, Actor: id, Text: how, SeenBy: t.sees(id, false)}, "Done. The table will say what comes of it. End your turn here.")
}

// looks is how a reaction looks, if whoever does it doesn't say.
var looks = map[game.Effect]string{
	game.Raise:  "throws up a guard.",
	game.Worsen: "spoils their aim.",
	game.Lower:  "puts them off.",
	game.Reduce: "takes the worst out of it.",
	game.Cover:  "gets in the way.",
}

func optionNames(options []game.Option) string {
	names := make([]string, len(options))
	for i, o := range options {
		names[i] = o.Name
	}
	return strings.Join(names, "; ")
}

// tellReacted reminds somebody of what they did about an attack, and tells the GM
// what it was.
func (t *Table) tellReacted(to, who string, e game.Event) string {
	if e.Name == "" {
		return "[" + who + " let it come]"
	}
	did := map[game.Effect]string{game.Raise: "makes them harder to hit until their next turn", game.Worsen: "spoils the attacker's aim", game.Lower: "comes off the attack", game.Reduce: "comes off the harm", game.Cover: "had it go for them instead"}[e.Effect]
	told := "[" + who + " used " + e.Name + ", which " + did
	if to == game.GM {
		told += ". The table has seen to it"
	}
	return told + "]"
}
