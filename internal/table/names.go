package table

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// party turns names into characters who are in the game. The GM knows everyone,
// so unlike a player it can be told who it got wrong.
func (t *Table) party(names []string) ([]string, error) {
	present := t.state().Present()
	var ids []string
	for _, name := range names {
		c, ok := t.Campaign.Resolve(name)
		if _, id, posing := t.posing(name, func(string) bool { return !ok }); posing {
			c, ok = t.Campaign.Character(id)
		}
		if !ok || !slices.Contains(present, c.ID) {
			return nil, seat.Refuse("%s isn't one party member in the game. Use a full name from: %s", name, strings.Join(t.fullNames(present), ", "))
		}
		if !slices.Contains(ids, c.ID) {
			ids = append(ids, c.ID)
		}
	}
	return ids, nil
}

func (t *Table) fullNames(ids []string) []string {
	var all []string
	for _, id := range ids {
		c, _ := t.Campaign.Character(id)
		all = append(all, c.FullName)
	}
	return all
}

func (t *Table) member(name string) (campaign.Character, error) {
	ids, err := t.party([]string{name})
	if err != nil {
		return campaign.Character{}, err
	}
	c, _ := t.Campaign.Character(ids[0])
	return c, nil
}

// find is the one person a name means, in the party or in play outside it.
func (t *Table) find(name string) (string, bool) {
	if t.Campaign.Answers(name) {
		c, ok := t.Campaign.Resolve(name)
		return c.ID, ok
	}
	if id, ok := t.inCast(name); ok {
		return id, true
	}
	_, id, ok := t.posing(name, func(string) bool { return true })
	return id, ok
}

// people turns names into anyone in play.
func (t *Table) people(names []string) ([]string, error) {
	s := t.state()
	var ids []string
	for _, name := range names {
		id, ok := t.find(name)
		if !ok || s.Beside(id) == nil {
			return nil, seat.Refuse("%s isn't one person in play. The party is: %s. Bring in anyone else with enter.", name, strings.Join(t.fullNames(s.Present()), ", "))
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// inCast finds the one person in play outside the party who goes by a name.
func (t *Table) inCast(name string) (string, bool) {
	var found []string
	for id, role := range t.state().Cast {
		_, told := game.Names(t.Log.Events(), id)
		if campaign.Goes(name, append(slices.Collect(maps.Values(told)), role.Name, role.Called)...) {
			found = append(found, id)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// called is what the party calls someone outside it, or last did, before being
// told anything better.
func (t *Table) called(id string) string {
	if called, _ := game.Names(t.Log.Events(), id); called != "" {
		return called
	}
	return "someone"
}

// voiced is something said or done by anyone, with what those who only know them
// by sight would call them.
func (t *Table) voiced(e game.Event) game.Event {
	if game.Outside(e.Actor) {
		e.Voice, e.Told = game.Names(t.Log.Events(), e.Actor)
	}
	return e
}

// given is the name that someone outside the party tells people with these words,
// if any. Saying their own name means deciding: one who says "Tane? Never heard
// of him" isn't telling anyone who they are.
func (t *Table) given(id, text, knownAs string) (string, error) {
	role, ok := t.state().Cast[id]
	if !ok {
		return "", nil
	}
	knownAs = strings.TrimSpace(knownAs)
	switch {
	case strings.EqualFold(knownAs, role.Called):
		return "", nil
	case knownAs == "" && campaign.Named(text, role.Name) && !campaign.Named(role.Called, role.Name):
		return "", seat.Refuse("That has your own name in it. If it tells them who you are, say it again with known_as as the name they'd now use. If they still wouldn't know, put %q there.", role.Called)
	case knownAs == "":
		return "", nil
	case slices.ContainsFunc(strings.Fields(knownAs), func(part string) bool { return !campaign.Named(text, part) }):
		return "", seat.Refuse("known_as is only for a name that is in these words, no fuller than you say it.")
	case t.Campaign.Answers(knownAs):
		return "", seat.Refuse("Someone here already goes by %s.", knownAs)
	}
	return knownAs, nil
}

// unknown refuses words that would tell a witness a name they haven't learnt.
func (t *Table) unknown(id, text string, witnesses []string) error {
	if !t.lost(id, text, witnesses) {
		return nil
	}
	return seat.Refuse("Not everyone here knows your name. Call yourself %q, or tell them your name aloud with say.", t.state().Cast[id].Called)
}

// modestly is what somebody outside the party does, in words that don't tell anybody
// who sees it a name they haven't learnt.
func (t *Table) modestly(id, text string, witnesses []string) string {
	if !t.lost(id, text, witnesses) {
		return text
	}
	role := t.state().Cast[id]
	return game.Renamed(text, append(strings.Fields(role.Name), role.Name), role.Called)
}

// modestlyAmid is the same for what they do in the middle of saying something.
func (t *Table) modestlyAmid(id, text string, witnesses []string) string {
	var line []string
	for _, s := range game.Stretches(text) {
		if s.Done {
			s.Text = game.Amid(t.modestly(id, s.Text, witnesses))
		}
		line = append(line, s.Text)
	}
	return strings.Join(line, " ")
}

// lost is whether these words have the name of somebody outside the party in them,
// and one of these people doesn't know whose it is.
func (t *Table) lost(id, text string, witnesses []string) bool {
	role, ok := t.state().Cast[id]
	if !ok || !campaign.Named(text, role.Name) || campaign.Named(role.Called, role.Name) {
		return false
	}
	_, told := game.Names(t.Log.Events(), id)
	return slices.ContainsFunc(witnesses, func(who string) bool {
		return who != game.GM && who != id && !campaign.Named(told[who], role.Name)
	})
}

// knownAs is what each person knows someone outside the party as. It is for the
// GM: whoever it is can't be told who heard them.
func (t *Table) knownAs(id string) string {
	called, told := game.Names(t.Log.Events(), id)
	all := []string{fmt.Sprintf("%q", called)}
	for _, who := range slices.Sorted(maps.Keys(told)) {
		if who != game.GM && who != id {
			all = append(all, fmt.Sprintf("%q to %s", told[who], t.name(who)))
		}
	}
	return strings.Join(all, ", and as ")
}

// overheard is the real name of someone outside the party, if the party has heard
// it but nobody has been told whose it is.
func (t *Table) overheard(id string, role game.Role) bool {
	events := t.Log.Events()
	if _, told := game.Names(events, id); len(told) > 0 || campaign.Named(role.Called, role.Name) {
		return false
	}
	return slices.ContainsFunc(events, func(e game.Event) bool {
		return (e.Kind == game.Speech || e.Kind == game.Narration) && campaign.Named(e.Text, role.Name) && t.Campaign.PartySaw(e)
	})
}

func (t *Table) name(id string) string {
	if c, ok := t.Campaign.Character(id); ok {
		return c.Name
	}
	if game.Outside(id) {
		return t.called(id)
	}
	if as, ok := game.InGuise(id); ok {
		return as
	}
	return "The Game Master"
}

// namesTo is what one person would call some others.
func (t *Table) namesTo(who string, ids []string) []string {
	all := t.names(ids)
	for i, id := range ids {
		if _, told := game.Names(t.Log.Events(), id); told[who] != "" {
			all[i] = told[who]
		}
	}
	return all
}

// fullName is who someone knows themselves to be.
func (t *Table) fullName(id string) string {
	if role, ok := t.state().Cast[id]; ok {
		return role.Name
	}
	return t.name(id)
}

func (t *Table) names(ids []string) []string {
	all := make([]string, 0, len(ids))
	for _, id := range ids {
		all = append(all, t.name(id))
	}
	return all
}
