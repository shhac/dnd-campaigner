package web

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const narrator = "Game Master"

// word puts an event into words for this viewer.
func (v *view) word(e game.Event, line *Line) {
	line.From, line.FromName = v.from(e)
	line.Text, line.Mood = v.spans(e.Text), e.Mood
	switch e.Kind {
	case game.Speech:
		line.Text = v.spans(game.Unquoted(e.Text))
		line.Quiet, line.Sung = len(e.To) > 0, e.Sung
	case game.Roll:
		line.Roll = &Roll{What: e.RolledFor(), Dice: e.Roll.Dice, Kept: e.Roll.Kept, Modifier: e.Roll.Modifier, Total: e.Roll.Total, Sides: e.Roll.Sides()}
		line.Text = nil
	case game.Move:
		line.From, line.FromName, line.Text = "", v.crowd(e.Who), nil
		line.How = game.NowAt(e.Place)
		if name := v.placeName(e.Place); name != "" {
			line.How = game.NowAt(name)
		}
		return
	case game.Dress:
		line.From, line.FromName, line.How, line.Text = "", v.crowd(e.Who), e.Text, nil
		return
	case game.Hurt, game.Dying, game.Afflict:
		v.bodily(e, line)
		return
	case game.Session:
		line.From, line.FromName, line.How, line.Text = "", "", "The session begins", nil
		if e.Closed {
			line.How = "The session ends"
		}
		return
	case game.Prologue:
		line.From, line.FromName, line.How, line.Text = "", "", e.Text, nil
		return
	case game.Beat:
		if !v.Private {
			line.Text = nil
		}
		return
	case game.Prompt:
		line.How = "asks " + v.names(e.Who)
		return
	case game.Enter:
		line.How = "brings in " + e.Name + ", known as “" + e.Voice + "”"
		return
	case game.Exit:
		line.How = "lets " + e.Voice + " go"
		return
	case game.Inner, game.Journal, game.Note, game.Ruling, game.Nudge:
		return
	}
	if v.Everyone() {
		v.toTable(e, line)
	} else {
		v.toCharacter(e, line)
	}
	if e.Toward != "" {
		line.How = "to " + e.Toward
	}
}

func (v *view) from(e game.Event) (id, name string) {
	if e.Voice != "" && e.Actor == game.GM && e.Kind == game.Speech { // games from before everyone had their own player
		return game.GM, e.Voice
	}
	if e.Actor == "" || e.Actor == game.GM {
		return game.GM, narrator
	}
	return v.look.handle(e.Actor), v.name(e.Actor)
}

// toTable says who perceived something, for someone watching the whole table.
func (v *view) toTable(e game.Event, line *Line) {
	others := slices.DeleteFunc(e.Others(), v.unmet)
	line.Deaf = v.handles(v.stageWithout(append(others, e.Actor)))
	if line.Quiet {
		line.Aimed = v.handles(others)
	}
	missed := func(id string) bool { return id != e.Actor && !slices.Contains(others, id) }
	switch {
	case len(others) > 1 && !slices.ContainsFunc(v.state.Present(), missed):
		line.How = "to everyone"
	case len(others) > 2 && len(line.Deaf) == 0 && !slices.ContainsFunc(others, v.offStage):
		line.How = "to everyone here"
	case len(others) > 0:
		line.How = "to " + v.names(others)
	case line.Quiet:
		line.How = "to " + strings.Join(e.To, ", ")
	case e.Kind == game.Speech:
		line.How = "alone"
	case e.Actor != game.GM:
		line.How = "nobody else"
	}
}

// toCharacter says only what the character can tell: who a whisper was between,
// and what they did unseen. Whoever else took in something said aloud isn't
// theirs to know, and nor is whether someone they whispered to was there.
func (v *view) toCharacter(e game.Event, line *Line) {
	mine := e.Actor == v.As
	switch {
	case line.Quiet && mine:
		line.How = "to " + strings.Join(e.To, ", ")
		var aimed []string
		for _, id := range v.stage.People {
			if id != v.As && slices.ContainsFunc(e.To, func(to string) bool { return campaign.Goes(to, v.name(id)) }) {
				aimed = append(aimed, id)
			}
		}
		line.Aimed, line.Deaf = v.handles(aimed), v.handles(v.stageWithout(append(aimed, v.As)))
	case line.Quiet:
		heard := append([]string{v.As}, slices.DeleteFunc(e.Others(), func(id string) bool { return id == v.As })...)
		line.How = "to " + v.names(heard)
		line.Aimed, line.Deaf = v.handles(heard), v.handles(v.stageWithout(append(heard, e.Actor)))
	case mine && len(e.Others()) == 0 && (e.Kind == game.Action || e.Kind == game.Attempt):
		line.How = "nobody else"
		line.Deaf = v.handles(v.stageWithout([]string{v.As}))
	}
}

// name is what this viewer knows someone as.
func (v *view) name(id string) string {
	if i := v.find(id); i >= 0 {
		return v.people[i].name
	}
	if c, ok := v.campaign.Character(id); ok {
		return c.Name
	}
	if role, ok := v.state.Cast[id]; ok && v.Private {
		return role.Called
	}
	return "someone"
}

func (v *view) names(ids []string) string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, v.name(id))
	}
	return strings.Join(all, ", ")
}

// crowd names the first few of a crowd and counts the rest, for a caption.
func (v *view) crowd(ids []string) string {
	const most = 4
	if len(ids) <= most+1 {
		return v.names(ids)
	}
	return fmt.Sprintf("%s and %d others", v.names(ids[:most]), len(ids)-most)
}
