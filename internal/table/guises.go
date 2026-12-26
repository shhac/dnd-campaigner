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

// This file has one of the party go about as somebody else. game.Guise keeps who knows
// better, and an event is told to everybody else by Event.For. What's here is how
// somebody means another by the name they know them by.

const maxGuise = 40

func guiseField() seat.Field {
	return seat.Maybe(seat.Brief("seen_as", maxGuise, "Only for a disguise: what people who don't know who it is would call them now, by what they can see, such as \"the flower seller\". Whoever sees the change knows, and nobody else does until they're told or work it out. Say it again with each change that keeps the disguise up."))
}

// guise is who somebody passes for in what they're putting on, if it's a disguise.
func (t *Table) guise(now *turn, ids []string, as string) (*game.Guise, error) {
	as = strings.TrimSpace(game.Unquoted(as))
	guises := t.state().Guises
	if as == "" {
		if i := slices.IndexFunc(ids, func(id string) bool { return guises[id].As != "" }); i >= 0 && now.once("dropping a disguise") {
			return nil, seat.Refuse("%s is being taken for %q. If this keeps that up, say seen_as again. If it's off now, and anybody who sees them can tell who they are, do this again just as it was.", t.name(ids[i]), guises[ids[i]].As)
		}
		return nil, nil
	}
	if len(ids) != 1 || !t.Campaign.InParty(ids[0]) {
		return nil, seat.Refuse("seen_as is for one of the party at a time.")
	}
	if tooLong(as, maxGuise) {
		return nil, seat.Refuse("Say who they'd be taken for in a few words, up to %d letters.", maxGuise)
	}
	if other, taken := t.find(as); taken && other != ids[0] {
		return nil, seat.Refuse("There's somebody else called %q. Tell them apart.", as)
	}
	return &game.Guise{As: as, Names: t.goesBy(ids[0])}, nil
}

// goesBy is every name one of the party could be told by.
func (t *Table) goesBy(id string) []string {
	c, _ := t.Campaign.Character(id)
	names := []string{c.Name, c.FullName}
	for _, part := range strings.Fields(c.FullName) {
		if len([]rune(part)) > 2 && campaign.Named(c.FullName, part) && strings.ToUpper(part[:1]) == part[:1] && part != "The" {
			names = append(names, part)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// posing is the member of the party who's taken for somebody of this name.
func (t *Table) posing(name string, fooled func(id string) bool) (game.Guise, string, bool) {
	guises := t.state().Guises
	for _, id := range slices.Sorted(maps.Keys(guises)) {
		if g := guises[id]; fooled(id) && (strings.EqualFold(name, g.As) || campaign.Goes(name, g.As)) {
			return g, id, true
		}
	}
	return game.Guise{}, "", false
}

// meaning is who somebody has in mind when they name another. Whoever goes about as
// somebody else is another person to them, and one that they know by name and don't
// recognise is somewhere else, for all they can tell.
func (t *Table) meaning(by, name string) (string, bool) {
	if g, _, ok := t.posing(name, func(id string) bool { return t.state().Beheld(by, id) != id }); ok {
		return g.ID(), true
	}
	return t.find(name)
}

// reach is which of these people somebody means by a name.
func (t *Table) reach(by, name string, there []string) (string, bool) {
	other, ok := t.meaning(by, name)
	if !ok {
		return "", false
	}
	i := slices.Index(t.state().BeheldAll(by, there), other)
	if i < 0 {
		return "", false
	}
	return there[i], true
}

// calling is what somebody would call each person who's really there.
func (t *Table) calling(by string) func(string) string {
	return func(id string) string { return t.namesTo(by, []string{t.state().Beheld(by, id)})[0] }
}

// reveals settles whether somebody in disguise is saying who they are.
func (t *Table) reveals(now *turn, id string, a sayArgs, heard []string) (string, error) {
	g, disguised := t.state().Guises[id]
	if !disguised {
		return "", nil
	}
	c, _ := t.Campaign.Character(id)
	if a.ItsMe {
		return c.Name, nil
	}
	s := t.state()
	fooled := slices.ContainsFunc(heard, func(who string) bool { return s.Beheld(who, id) != id })
	if fooled && campaign.Named(a.Text, g.Names...) && now.once("saying their own name") {
		return "", seat.Refuse("That has your own name in it, and not everybody who'd hear knows who you are: they take you for %q. If it tells them, say it again with its_me. If they still wouldn't know, say it again just as it was.", g.As)
	}
	return "", nil
}

// unmasking stops the GM once from calling somebody by a name that whoever is told
// doesn't know to be theirs.
func (t *Table) unmasking(now *turn, all []passage) error {
	s := t.state()
	for _, id := range slices.Sorted(maps.Keys(s.Guises)) {
		g := s.Guises[id]
		for _, p := range all {
			i := slices.IndexFunc(p.to, func(who string) bool { return s.Beheld(who, id) != id })
			if i >= 0 && campaign.Named(p.text, g.Names...) && now.once("giving away "+g.As+" to "+p.to[i]) {
				return seat.Refuse("%s doesn't know that %q is %s. If this is about who they see, call them that. If they've just worked it out, use recognise first. If it really is about %s, whom they'd think was somewhere else, do this again just as it was.", t.name(p.to[i]), g.As, t.name(id), t.name(id))
			}
		}
	}
	return nil
}

type recogniseArgs struct {
	Who  []string `json:"who"`
	Whom string   `json:"whom"`
}

func (t *Table) recogniseTool() seat.Tool {
	return seat.NewTool("recognise", "Say that somebody has seen through one of the party's disguises, by knowing them well, a check that went well, or a slip. Narrate how first.",
		seat.Object(
			seat.List("who", "Everyone who knows now."),
			seat.Text("whom", "Who it really is.")),
		gmTool(t, func(_ *turn, a recogniseArgs) (string, error) {
			who, err := t.people(a.Who)
			if err != nil {
				return "", err
			}
			whom, err := t.people([]string{a.Whom})
			if err != nil {
				return "", err
			}
			s := t.state()
			who = slices.DeleteFunc(who, func(by string) bool { return s.Beheld(by, whom[0]) == whom[0] })
			if len(who) == 0 {
				return "", seat.Refuse("They know who that is already.")
			}
			return t.record(game.Event{Kind: game.Recognised, Actor: game.GM, Who: who, Owner: whom[0], Name: t.name(whom[0]), SeenBy: withGM(who)}, "They know. They'd call them by name from now on.")
		}))
}

func (t *Table) tellRecognised(to string, e game.Event) string {
	if to == game.GM {
		return fmt.Sprintf("[%s knows that it's %s]", strings.Join(t.names(e.Who), ", "), e.Name)
	}
	return fmt.Sprintf("[You've seen who %s really is: %s.]", t.name(e.Owner), e.Name)
}

// passingFor is who was passing for somebody else when something happened. What
// people write for themselves already says who they take everybody for.
func (t *Table) passingFor(e game.Event) map[string]game.Guise {
	about := e.Kind == game.Counted || (e.Kind == game.Promised && e.Outcome != "")
	switch {
	case about && e.Of > 0:
		return t.Log.Events()[e.Of-1].Guises
	case slices.Contains([]game.Kind{game.Noted, game.Journal, game.Kept, game.Recap, game.Changed}, e.Kind):
		return nil
	}
	if guises := t.state().Guises; len(guises) > 0 {
		return maps.Clone(guises)
	}
	return nil
}

// guised reminds the GM who is going about as somebody else, and who knows it.
func (t *Table) guised(s game.State) []string {
	var lines []string
	for _, id := range slices.Sorted(maps.Keys(s.Guises)) {
		line := fmt.Sprintf("%s is taken for %q.", t.name(id), s.Guises[id].As)
		if knows := except(s.Guises[id].Knows, []string{game.GM, id}); len(knows) > 0 {
			line += " Only " + strings.Join(t.names(knows), ", ") + " would know better."
		}
		lines = append(lines, line+" To anybody else, call them that. Use recognise if somebody sees through it, and dress once it's off.")
	}
	return lines
}

// unmasked is who somebody turns out to be, once they no longer pass for another.
func (t *Table) unmasked(ids []string, passes *game.Guise) string {
	if passes != nil || len(ids) != 1 || t.state().Guises[ids[0]].As == "" {
		return ""
	}
	return t.name(ids[0])
}

// whoKnowsMe reminds somebody in disguise whom they're with, and which of them they
// know to know.
func (t *Table) whoKnowsMe(id string, g game.Guise) string {
	told := fmt.Sprintf("You're in disguise: anybody who doesn't know takes you for %q, and nothing you do says your name to them.", g.As)
	noticed := t.known(id).Guises[id].Knows // not whoever has worked it out and said nothing
	knows := slices.DeleteFunc(t.company(id), func(who string) bool { return !slices.Contains(noticed, who) })
	if len(knows) > 0 {
		told += " As far as you know, " + strings.Join(t.namesTo(id, knows), ", ") + " can tell it's you."
	}
	return told + " To tell somebody, use say with its_me."
}
