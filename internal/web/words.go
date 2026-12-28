package web

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const narrator = "Game Master"

// word puts an event into words for this viewer. A kind that isn't here says only
// who it's from, so that a new one can't give away what was written in it.
func (v *view) word(e game.Event, line *Line) {
	line.From, line.FromName = v.from(e)
	switch e.Kind {
	case game.Move:
		if e.Walked() {
			line.Kind = game.Action
			v.deed(e, line)
			return
		}
		who, how := v.crowd(e.Who), game.NowAt(cmp.Or(v.placeName(e.Place), e.Place))
		if e.Here != "" && v.Secrets() {
			line.Why = e.Here
			if v.allIn(e.Who, e.Here) {
				who = ""
			}
		}
		line.caption(who, how)
	case game.Dress:
		how := e.Text
		if _, posing := game.InGuise(e.Who[0]); posing && e.Name != "" {
			how += ". It's " + e.Name
		}
		if e.Guise != nil {
			how += ", to pass for " + e.Guise.As
		}
		line.caption(v.crowd(e.Who), how)
	case game.Recognised:
		line.Kind = game.Dress
		line.caption(v.nameOf(e.Owner), "is "+e.Name+", and "+v.names(e.Who)+" can tell")
		if as, posing := game.InGuise(e.Owner); posing {
			line.caption(as, "is "+e.Name)
		}
	case game.Prologue:
		line.caption("", e.Text)
	case game.Recap:
		line.caption("Previously", "")
		line.Text = v.spans(e.Text)
	case game.Aside:
		line.caption("The Game Master", "outside the story")
		line.Text = v.spans(e.Text)
	case game.Changed:
		line.caption("What you changed", "")
		if v.Everyone() {
			line.FromName = "What they changed"
		}
		for _, c := range e.Changes {
			line.Changes = append(line.Changes, Change{N: v.lineOf(c.Choice), Did: v.spans(c.Did), Later: v.lineOf(c.Later), After: v.spans(c.After)})
		}
	case game.Reached:
		line.caption("Everyone goes up a level", "")
		line.Text = v.spans(e.Text)
	case game.Grew:
		line.caption(v.name(e.Actor), fmt.Sprintf("reaches level %d", e.Growth.Level))
	case game.Time:
		line.caption(v.later(e), v.campaign.Time.Say(e.Clock))
	case game.Hand:
		line.caption(e.Exchange.How(v.name, e.Exchange.From == "" || e.Witnessed(e.Exchange.From)))
	case game.HeldOut:
		to := "anybody who wants it"
		if e.Exchange.To != "" {
			to = v.name(e.Exchange.To)
		}
		line.caption(v.name(e.Actor), "holds out "+e.Exchange.What()+" to "+to)
	case game.Wish:
		asked := slices.DeleteFunc(slices.Clone(e.Who), func(id string) bool { return id == v.As })
		if len(asked) < len(e.Who) {
			line.caption(v.name(e.Actor), "asks you along, to "+e.Place)
			return
		}
		line.caption(v.name(e.Actor), "asks "+v.names(asked)+" along, to "+e.Place)
	case game.Ready:
		if e.Of > 0 {
			line.caption(v.name(e.Actor), "goes next, because it has happened: "+e.Text)
			return
		}
		line.caption(v.name(e.Actor), "is ready. If this happens: "+e.Text)
		line.Text = v.spans(e.Wants)
	case game.Rest:
		line.caption(v.crowd(e.Who), game.Resting(len(e.Who), e.Long))
	case game.Session:
		line.caption("", map[bool]string{false: "The session begins", true: "The session ends"}[e.Closed])
	case game.Aimed:
		line.caption("", "")
		if v.Everyone() && len(e.Who) < len(v.state.Present()) {
			line.How = v.names(e.Who)
		}
		line.FromName, line.Text = "What now", v.spans(e.Text)
	case game.Hurt, game.Dying, game.Afflict:
		v.bodily(e, line)
	case game.Wounded:
		v.wounded(e, line)
	case game.Beat:
		if v.Private {
			line.Text = v.spans(e.Text)
		}
	case game.Narration, game.Speech, game.Action, game.Attempt, game.Roll:
		v.deed(e, line)
	case game.Prompt, game.Enter, game.Exit, game.Inner, game.Journal, game.Note, game.Ruling, game.Nudge, game.Kept:
		line.Text, line.Mood = v.spans(e.Text), e.Mood
		line.How = v.behind(e)
	}
}

// later is how long it is since the hour this viewer last had in front of them.
// Scenes take time that nobody is told of, so the GM's own count can fall short.
func (v *view) later(e game.Event) string {
	if v.hour == 0 || e.Clock <= v.hour {
		return e.Text
	}
	return game.Span(e.Clock-v.hour) + " later"
}

// asked is what somebody meant to use for an attempt that was settled with
// something else, if this viewer saw them make it. A saving throw is for what
// happens to them, so it settles nothing they chose.
func (v *view) asked(e game.Event) string {
	i := slices.IndexFunc(v.state.Pending, func(a game.Event) bool { return a.Actor == e.Actor })
	if i < 0 {
		return ""
	}
	tried := v.state.Pending[i]
	if strings.HasSuffix(e.RolledFor(), " save") || strings.EqualFold(tried.Skill, e.RolledFor()) || (!v.Everyone() && !tried.Witnessed(v.As)) {
		return ""
	}
	return tried.Skill
}

// caption is a line about somebody that isn't theirs, so nobody acts in it.
func (l *Line) caption(who, how string) { l.From, l.FromName, l.How = "", who, how }

// behind is what the GM did where the party can't see.
func (v *view) behind(e game.Event) string {
	switch e.Kind {
	case game.Prompt:
		if !strings.Contains(e.Text, "?") {
			return "to " + v.names(e.Who)
		}
		return "asks " + v.names(e.Who)
	case game.Enter:
		return "brings in " + e.Name + ", known as “" + e.Voice + "”"
	case game.Exit:
		return "lets " + e.Voice + " go"
	case game.Inner:
		return game.Privately(e)
	}
	return ""
}

// deed is anything said or done, which says who it was for.
func (v *view) deed(e game.Event, line *Line) {
	line.Mood = e.Mood
	switch e.Kind {
	case game.Speech:
		line.Text = v.saying(game.Unquoted(e.Text))
		line.Quiet, line.Sung, line.Loud = len(e.To) > 0, e.Sung, e.Loud
	case game.Roll:
		line.Roll = &Roll{What: e.RolledFor(), Dice: e.Roll.Dice, Kept: e.Roll.Kept, Modifier: e.Roll.Modifier, Total: e.Roll.Total, Sides: e.Roll.Sides(), Need: e.Need, Untold: e.Untold, Came: e.Outcome, Made: e.Made(), Attack: e.Attack, Helped: e.Helped, Asked: v.asked(e)}
		if len(e.Who) > 0 && !v.Counts(e.Who[0]) { // how hard somebody is to hit is theirs to know
			line.Roll.Need = 0
		}
		if mode := e.Roll.Mode(); mode != dice.Normal {
			line.Roll.Mode = string(mode)
		}
	default:
		line.Text = v.spans(e.Text)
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

// allIn is whether some words name everybody, so that they needn't be named again.
func (v *view) allIn(ids []string, words string) bool {
	return !slices.ContainsFunc(ids, func(id string) bool {
		first, _, _ := strings.Cut(v.name(id), " ")
		return !strings.Contains(words, first)
	})
}

// crowd names the first few of a crowd and counts the rest, for a caption.
func (v *view) crowd(ids []string) string {
	const most = 4
	if len(ids) <= most+1 {
		return v.names(ids)
	}
	return fmt.Sprintf("%s and %d others", v.names(ids[:most]), len(ids)-most)
}
