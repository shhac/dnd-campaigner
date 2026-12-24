package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file makes secrets hard to tell, and remembers who has been told. Left
// alone, a model confesses to the first kind word.

const (
	// aboveAll is how much harder it is in front of whoever mustn't know most of
	// all, and easing how much easier each time they couldn't.
	aboveAll = 3
	easing   = 2

	maxSecret = 400
)

type (
	keepArgs struct {
		Name   string `json:"name"`
		What   string `json:"what"`
		Learnt string `json:"learnt"`
		Why    string `json:"why"`
		Above  string `json:"above_all"`
		Over   bool   `json:"over"`

		Told []string `json:"told"`
	}
	foundOutArgs struct {
		Who   []string `json:"who"`
		Whose string   `json:"whose"`
		Name  string   `json:"secret"`
		Aware bool     `json:"owner_knows"`
	}
)

func revealsField() seat.Field {
	return seat.List("reveals", "The names of any of your secrets that this gives away to somebody who doesn't know them, whether you say it outright or they could work it out from this. An empty list if none. You may find that you can't get it out.")
}

func (t *Table) keepTool(id string) seat.Tool {
	return seat.NewTool("keep", "Note a secret that you've come by since the story began: something of your own, or something you've been trusted with. It's also how you add to one you already have, by its name. Nobody else is told.",
		seat.Object(
			seat.Text("name", "A few words you'd think of it by."),
			seat.Maybe(seat.Text("what", "The secret itself, in a sentence or two. Needed for a new one.")),
			seat.Maybe(seat.Text("learnt", "How you came to know it.")),
			seat.Maybe(seat.Text("why", "Why you're keeping it. Needed for a new one.")),
			seat.Maybe(seat.Text("above_all", "Who mustn't know most of all, by name, and why.")),
			seat.Maybe(seat.List("told", "Anyone who already knows it because you've told them, if the list you're given has left them out.")),
			seat.Maybe(seat.Flag("over", "true if it no longer matters who knows."))),
		during(t, id, recording, func(_ *turn, a keepArgs) (string, error) { return t.keep(id, a) }))
}

func (t *Table) keep(id string, a keepArgs) (string, error) {
	s := game.Secret{Name: strings.TrimSpace(a.Name), What: a.What, Learnt: a.Learnt, Why: a.Why, Above: a.Above, Over: a.Over}
	mine := t.secrets(id)
	i := slices.IndexFunc(mine, func(k game.Secret) bool { return game.SameSecret(k.Name, s.Name) })
	required := []string{s.Name}
	if i < 0 {
		required = append(required, s.What, s.Why)
	} else {
		s.Name = mine[i].Name
	}
	for _, text := range required {
		if err := needs(text); err != nil {
			return "", err
		}
	}
	if slices.ContainsFunc([]string{s.Name, s.What, s.Learnt, s.Why, s.Above}, func(text string) bool { return len([]rune(text)) > maxSecret }) {
		return "", seat.Refuse("Keep it to a sentence or two.")
	}
	var told []string
	for _, name := range a.Told {
		other, ok := t.find(name)
		if !ok {
			return "", seat.Refuse("%s isn't somebody you've met here. Name people as you know them.", name)
		}
		told = append(told, other)
	}
	return t.record(game.Event{Kind: game.Kept, Actor: id, Who: told, Secret: &s, Text: strings.TrimSpace(s.Name + ": " + s.What), SeenBy: []string{game.GM, id}}, "Noted.")
}

func (t *Table) foundOutTool() seat.Tool {
	return seat.NewTool("found_out", "Note that somebody has learnt one of a character's secrets without its owner telling them, such as from a letter, a witness or a good guess that was confirmed. It tells nobody anything: narrate how they learn it first.",
		seat.Object(
			seat.List("who", "Who knows it now."),
			seat.Text("whose", "Whose secret it is."),
			seat.Text("secret", "The name it has in the list you're given."),
			seat.Flag("owner_knows", "true if its owner saw that they've found out.")),
		gmTool(t, func(_ *turn, a foundOutArgs) (string, error) {
			who, err := t.people(a.Who)
			if err != nil {
				return "", err
			}
			owner, err := t.people([]string{a.Whose})
			if err != nil {
				return "", err
			}
			named, err := t.secretsNamed(owner[0], []string{a.Name})
			if err != nil {
				return "", err
			}
			e := game.Event{Kind: game.Learnt, Actor: game.GM, Who: who, Owner: owner[0], Reveals: named, SeenBy: []string{game.GM}}
			if a.Aware {
				e.SeenBy = withGM(owner)
			}
			return t.record(e, "Noted.")
		}))
}

// secrets is everything somebody is keeping, from their sheet and from play.
func (t *Table) secrets(id string) []game.Secret {
	s := t.state()
	all := t.Campaign.Secrets(id, s.Past)
	for _, k := range s.Secrets[id] {
		all = game.With(all, k)
	}
	return slices.DeleteFunc(slices.Clone(all), func(k game.Secret) bool { return k.Over })
}

// secretsNamed is what somebody's secrets are called, as they wrote them.
func (t *Table) secretsNamed(id string, names []string) ([]string, error) {
	all := t.secrets(id)
	var found []string
	for _, name := range names {
		i := slices.IndexFunc(all, func(k game.Secret) bool { return game.SameSecret(k.Name, name) })
		if i < 0 {
			return nil, seat.Refuse("There's no secret called %q. They are: %s.", name, strings.Join(called(all), ", "))
		}
		if !slices.Contains(found, all[i].Name) {
			found = append(found, all[i].Name)
		}
	}
	return found, nil
}

func called(all []game.Secret) []string {
	names := []string{}
	for _, k := range all {
		names = append(names, fmt.Sprintf("“%s”", k.Name))
	}
	return names
}

// letSlip is whether somebody can bring themselves to give secrets away to
// whoever would hear. A person decides that for themselves, and so has a
// character whose owner has just told them which way to lean.
func (t *Table) letSlip(now *turn, id string, names, heard []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	named, err := t.secretsNamed(id, names)
	if err != nil || now.person || now.nudged {
		return named, err
	}
	s, told := t.state(), t.confided(id)
	for _, k := range t.secrets(id) {
		if !slices.Contains(named, k.Name) {
			continue
		}
		news := slices.DeleteFunc(t.noticed(id, heard), func(who string) bool { return t.privy(id, who, k, told) })
		if len(news) == 0 {
			continue
		}
		kept := s.Kept(id, k.Name)
		if kept.Shut {
			return nil, seat.Refuse("You already couldn't bring yourself to say “%s” in this scene, so nobody heard that. Say or do something that doesn't give it away.", k.Name)
		}
		if err := t.struggle(id, k, t.holding(id, k, news, kept)); err != nil {
			return nil, err
		}
	}
	return named, nil
}

// holding is what a roll has to reach before a secret comes out.
func (t *Table) holding(owner string, k game.Secret, news []string, kept game.Keeping) int {
	need := k.Hold
	if need == 0 {
		need = campaign.DefaultHold
	}
	if slices.ContainsFunc(news, func(who string) bool { return campaign.Named(k.Above, t.namesTo(owner, []string{who})[0]) }) {
		need += aboveAll
	}
	return min(max(need-easing*kept.Failed, 2), 20)
}

// struggle rolls for whether a secret comes out. Only its owner learns of it.
func (t *Table) struggle(id string, k game.Secret, need int) error {
	rolled := t.Roll.D20(0, dice.Normal)
	out := rolled.Total >= need
	how := "it comes out"
	if !out {
		how = "you can't get it out"
	}
	e := game.Event{Kind: game.Inner, Actor: id, Text: fmt.Sprintf("Telling “%s”, %d: %s.", k.Name, rolled.Total, how), Roll: &rolled, SeenBy: []string{id}}
	if !out {
		e.Reveals = []string{k.Name}
	}
	if _, err := t.Log.Record(e); err != nil {
		return err
	}
	if out {
		return nil
	}
	return seat.Refuse("You can't get it out, so nobody heard any of that. Do what you'd do instead: tell them half of it, admit something smaller, change the subject, or let the silence sit. Don't give “%s” away in this scene. It may come easier in another.", k.Name)
}

// privy is whether somebody knows a secret, as far as its owner is aware.
func (t *Table) privy(owner, who string, k game.Secret, told game.State) bool {
	return slices.Contains(told.Out(owner, k.Name), who) || campaign.Named(k.Knows, t.namesTo(owner, []string{who})[0])
}

// secretive is what somebody is keeping, as their turn starts.
func (t *Table) secretive(id string) string {
	all := t.secrets(id)
	if len(all) == 0 {
		return ""
	}
	s, told := t.state(), t.confided(id)
	lines := []string{"What you're keeping to yourself. If anything you say or do gives one away, name it in reveals:"}
	for _, k := range all {
		line := "- “" + k.Name + "”."
		if slices.ContainsFunc(s.Secrets[id], func(mine game.Secret) bool { return game.SameSecret(mine.Name, k.Name) }) {
			line += " " + ended(k.What) + " " + ended(k.Why)
		}
		if k.Above != "" {
			line += " Above all from " + ended(k.Above)
		}
		if out := told.Out(id, k.Name); len(out) > 0 {
			line += " As far as you know, these have learnt it: " + strings.Join(t.namesTo(id, out), ", ") + "."
		} else {
			line += " Nobody is noted as having learnt it from you."
		}
		if s.Kept(id, k.Name).Shut {
			line += " You couldn't get it out in this scene."
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n") + "\n\n"
}

func ended(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasSuffix(text, ".") || strings.HasSuffix(text, "?") || strings.HasSuffix(text, "!") {
		return text
	}
	return text + "."
}

// secrecy lists for the GM who is keeping what, and who has learnt it.
func (t *Table) secrecy(s game.State) []string {
	var lines []string
	for _, id := range append(s.Present(), s.Outsiders()...) {
		var parts []string
		for _, k := range t.secrets(id) {
			part := "“" + k.Name + "”"
			if out := s.Out(id, k.Name); len(out) > 0 {
				part += " (" + strings.Join(t.names(out), ", ") + " found out in play)"
			}
			parts = append(parts, part)
		}
		if len(parts) > 0 {
			lines = append(lines, "Kept by "+t.name(id)+": "+strings.Join(parts, "; ")+".")
		}
	}
	return lines
}

// noticed leaves out anyone somebody doesn't know to be there, so that how hard
// a secret is to tell can't give them away.
func (t *Table) noticed(id string, there []string) []string {
	events := game.Witnessed(t.Log.Events(), id)
	return slices.DeleteFunc(slices.Clone(there), func(who string) bool {
		if who == game.GM || who == id {
			return true
		}
		return game.Outside(who) && !slices.ContainsFunc(events, func(e game.Event) bool { return e.Actor == who })
	})
}

// meant is who somebody thinks they are telling something, there or not.
func (t *Table) meant(e game.Event, company []string) []string {
	if len(e.To) == 0 {
		return company
	}
	var ids []string
	for _, name := range e.To {
		if other, ok := t.find(name); ok {
			ids = append(ids, other)
		}
	}
	return ids
}

// confided is the game as somebody believes it to be where their secrets are
// concerned. They can think that a companion heard who had already slipped away.
func (t *Table) confided(id string) game.State {
	s, believed := game.Begin(), game.Begin()
	acting := map[string]bool{} // those outside the party whom they've seen do something
	var company []string
	for _, e := range t.Log.Events() {
		s.Apply(e)
		if !e.Witnessed(id) {
			continue
		}
		if e.Kind == game.Narration || e.Kind == game.Session || (slices.Contains(e.Who, id) && (e.Kind == game.Move || e.Kind == game.Arrival)) {
			company = slices.DeleteFunc(slices.Clone(s.Beside(id)), game.Outside)
		}
		if e.Actor != id {
			acting[e.Actor] = true
		}
		if e.Actor == id && len(e.Reveals) > 0 {
			e.SeenBy = append(t.meant(e, company), slices.DeleteFunc(slices.Clone(e.SeenBy), func(who string) bool { return game.Outside(who) && !acting[who] })...)
		}
		believed.Apply(e)
	}
	return believed
}
