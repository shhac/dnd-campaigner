package table

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const movesByItself = seat.Refusal("The prologue moves on by itself. Hand over when you've played this part.")

// prologue plays the scene from before the opening, if this game has one. The GM
// is given a part at a time, so what has to happen does, and the character
// decides something before the next.
func (t *Table) prologue(ctx context.Context) error {
	p := t.Campaign.Prologue
	if t.wantsPrologue() {
		if _, err := t.write(game.Event{Kind: game.Prologue, Who: []string{p.Who}, Place: p.Place, Light: p.Light, SeenBy: withGM([]string{p.Who})}); err != nil {
			return err
		}
	}
	if p == nil || t.state().Past != game.Telling {
		return nil
	}
	if err := t.sit(); err != nil {
		return err
	}
	for part := t.state().Parts; part < len(p.Parts()); part++ {
		if err := t.part(ctx, p, part); err != nil {
			return err
		}
	}
	// What anyone was given for it says nothing of what comes next, so they all
	// start again from the log.
	t.leave()
	t.sceneOver()
	if _, err := t.rested(p.Who, true, ""); err != nil { // every prologue is some time before
		return err
	}
	_, err := t.write(game.Event{Kind: game.Prologue, Closed: true, Text: p.Then, SeenBy: withGM([]string{p.Who})})
	return err
}

// wantsPrologue is whether a new game starts with its campaign's prologue.
// Somebody playing another character shouldn't learn what is in it.
func (t *Table) wantsPrologue() bool {
	p, s := t.Campaign.Prologue, t.state()
	if p == nil || s.Begun || s.Past != game.Untold {
		return false
	}
	sat := t.sitting(t.Campaign.Starting)
	return len(sat) == 0 || slices.Contains(sat, p.Who)
}

func (t *Table) part(ctx context.Context, p *campaign.Prologue, part int) error {
	last := part == len(p.Parts())-1
	now, reminder := &turn{who: game.GM}, gmReminder
	if last {
		now.purpose, reminder = toEnd, endingReminder
	}
	if _, err := t.next(ctx, now, t.partBriefing(p, part, last), reminder); err != nil {
		return err
	}
	if !last {
		if _, err := t.round(ctx, []string{p.Who}); err != nil {
			return err
		}
	}
	_, err := t.write(game.Event{Kind: game.Part, Actor: game.GM, SeenBy: []string{game.GM}})
	return err
}

func (t *Table) partBriefing(p *campaign.Prologue, part int, last bool) string {
	who := t.name(p.Who)
	lines := []string{"[The table]", fmt.Sprintf("This is the prologue, before the story opens: part %d of %d. %s is the only one of the party in it, and the others never hear of it.", part+1, len(p.Parts()), who)}
	lines = append(lines, t.standing(t.state())...)
	then := fmt.Sprintf("Settle what %s last did, then play the whole of this part in this turn, and hand over to %s. If some of it has happened already, go on from there.", who, who)
	if last {
		then = fmt.Sprintf("Settle what %s last did, then play this part, which is the end of the prologue. Don't hand over: nobody answers it, and the story opens next.", who)
	}
	return strings.Join(append(lines, then, "<this-part>\n"+p.Parts()[part]+"\n</this-part>"), "\n")
}
