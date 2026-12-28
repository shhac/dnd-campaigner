package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has the GM handing over: whom to, what each of them is asked, and their
// hearing it when their turn comes.

const (
	handedOver = seat.Refusal("You've handed over. End your turn here and let them play.")
	allOver    = seat.Refusal("That was the last scene. End your turn here.")
)

type (
	handOverArgs struct {
		Turns []handOverTurn `json:"turns"`
	}
	handOverTurn struct {
		Who      string `json:"who"`
		Prompt   string `json:"prompt"`
		Decision *bool  `json:"decision"`
		Plan     string `json:"plan"`
	}
)

// question is what the GM asked somebody, and how much had happened by then.
type question struct {
	handOverTurn
	after int
}

func (t *Table) handOverTool() seat.Tool {
	return seat.NewTool("hand_over", "Give party members the next turn, and end yours. Choose whoever has most at stake, and don't leave anyone out for long. The table rolls for who goes first, and each hears whoever went before, so ask each about something of their own, that makes sense whatever the others do.",
		seat.Object(seat.Each("turns", "One entry for each character who should go next.",
			seat.Text("who", "The party member."),
			seat.Text("prompt", "What is in front of them, in a sentence. Only they see this."),
			seat.Flag("decision", "true if they are being asked to agree to, commit to or go along with something."),
			seat.Maybe(seat.Text("plan", "With decision: what they'd be going along with, in a few words to them, such as \"going in by the cellar\". Name one thing, since several can be in the air at once.")))),
		t.handsOn)
}

func (t *Table) asked(a handOverArgs) []passage {
	var all []passage
	for _, next := range a.Turns {
		to, _ := t.party([]string{next.Who})
		all = append(all, passage{text: strings.TrimSpace(next.Prompt + " " + next.Plan), to: to})
	}
	return all
}

// nextUp is who the GM would hand over to, unless something has to come first.
func (t *Table) nextUp(now *turn, a handOverArgs) ([]string, error) {
	if now.purpose == toEnd {
		return nil, seat.Refuse("This is how it ends, so nobody answers. End your turn here.")
	}
	if err := t.nothingPending(); err != nil {
		return nil, err
	}
	var ids []string
	for _, next := range a.Turns {
		c, err := t.member(next.Who)
		if err != nil {
			return nil, err
		}
		if slices.Contains(ids, c.ID) {
			return nil, seat.Refuse("%s is there twice.", c.Name)
		}
		if t.state().Helpless(c.ID) {
			return nil, seat.Refuse("%s can't do anything just now, so hand over to someone who can.", c.Name)
		}
		if next.Decision == nil {
			return nil, seat.Refuse("Say whether this is a decision for %s.", c.Name)
		}
		if *next.Decision && strings.TrimSpace(next.Plan) == "" {
			return nil, seat.Refuse("Say in plan what %s would be going along with.", c.Name)
		}
		ids = append(ids, c.ID)
	}
	if len(ids) == 0 {
		return nil, seat.Refuse("Name at least one party member.")
	}
	if err := now.stillUnsaid(); err != nil {
		return nil, err
	}
	if err := t.unpaid(now); err != nil {
		return nil, err
	}
	if err := t.unfound(now); err != nil {
		return nil, err
	}
	if err := t.unreplied(); err != nil {
		return nil, err
	}
	if err := t.tooSoon(now, ids...); err != nil {
		return nil, err
	}
	if err := t.unmasking(now, t.asked(a)); err != nil {
		return nil, err
	}
	if err := t.putOff(now); err != nil {
		return nil, err
	}
	if err := t.forgotten(now, ids); err != nil {
		return nil, err
	}
	return ids, t.oriented(ids...)
}

func (t *Table) handOver(now *turn, a handOverArgs) (string, error) {
	ids, err := t.nextUp(now, a)
	if err != nil {
		return "", err
	}
	t.cutTo(ids...)
	for i, id := range ids {
		t.questions[id] = question{a.Turns[i], len(t.Log.Events())}
	}
	t.drawLots(ids)
	now.handed = ids
	return "Over to " + strings.Join(t.names(ids), ", ") + ". End your turn here.", nil
}

// overtaken warns somebody that people have come or gone since the GM thought of
// what they're being asked, so that it may not fit any more.
func (t *Table) overtaken(id string) string {
	asked, ok := t.questions[id]
	if !ok {
		return ""
	}
	var moved []string
	for _, e := range t.Log.Events()[asked.after:] {
		if e = e.For(id); e.Witnessed(id) && e.Walked() && e.Actor != id {
			moved = append(except(moved, []string{e.Actor}), e.Actor)
		}
	}
	if len(moved) == 0 {
		return ""
	}
	return fmt.Sprintf("The Game Master asked you that before you saw %s come or go. Where it doesn't fit, go by what's in front of you now.\n\n", strings.Join(t.namesTo(id, moved), ", "))
}

// put has somebody hear what the GM asked them, as their turn starts, so that
// nobody else gets in between a question and its answer. A decision comes with a
// private roll for how willing they are, which the GM never learns of. People
// make up their own minds.
func (t *Table) put(id string) error {
	next, asked := t.questions[id]
	if !asked {
		return nil
	}
	delete(t.questions, id)
	if _, err := t.write(game.Event{Kind: game.Prompt, Actor: game.GM, Who: []string{id}, Text: next.Prompt, SeenBy: withGM([]string{id})}); err != nil {
		return err
	}
	if !*next.Decision || t.seated(id) {
		return nil
	}
	c, _ := t.Campaign.Character(id)
	_, err := t.settleConflict(id, c.Sheet.Plan(), next.Plan)
	return err
}
