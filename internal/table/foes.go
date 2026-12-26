package table

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file counts what those the party fights can take. The numbers are the GM's
// alone. Everybody else sees how a foe looks.

const (
	maxToughness = 500
	narrateIt    = " Narrate it, without the numbers."
)

type foeArgs struct {
	Who    string `json:"who"`
	Points int    `json:"hit_points"`
	Armour int    `json:"armour"`
}

func (t *Table) foeTool() seat.Tool {
	return seat.NewTool("foe", "Say how much somebody or something can take, once, before the party first attacks it. The table counts its hit points from then on. The party is never told them, only how it looks: hurt, barely standing or down.",
		seat.Object(
			seat.Brief("who", maxStrike, "Somebody you've brought in, by name, or a few words the party would use for it, such as \"the black dog\". If there are several alike, tell them apart, such as \"the taller guard\"."),
			seat.Number("hit_points", "How many it has. Somebody untrained has 4, a guard 11, a hardened fighter 30, and something fearsome 50 or more."),
			seat.Number("armour", "Its armour class: 10 for somebody in ordinary clothes, 13 in leather, 16 in mail.")),
		gmTool(t, t.toughen))
}

// foe finds one by the name the GM uses for it.
func (t *Table) foe(name string) (game.Foe, bool) {
	if t.Campaign.Answers(name) {
		return game.Foe{}, false
	}
	foes := t.state().Foes
	id, _ := t.inCast(name)
	f, ok := foes[game.Foe{ID: id, Name: name}.Key()]
	return f, ok
}

// foeName is what whoever sees a foe would call it.
func (t *Table) foeName(f game.Foe) string {
	if game.Outside(f.ID) {
		return t.name(f.ID)
	}
	return f.Name
}

func (t *Table) toughen(_ *turn, a foeArgs) (string, error) {
	a.Who = strings.TrimSuffix(strings.TrimSpace(a.Who), ".")
	if err := needs(a.Who); err != nil {
		return "", err
	}
	if t.Campaign.Answers(a.Who) {
		return "", seat.Refuse("What the party can take is on their sheets, and the table counts it already.")
	}
	f, known := t.foe(a.Who)
	switch {
	case known:
		return "", seat.Refuse("The table is already counting for %s, who has %s hit points. Use hurt or heal to change that.", t.foeName(f), f.Points)
	case tooLong(a.Who, maxStrike):
		return "", seat.Refuse("Name it in a few words.")
	case a.Points < 1 || a.Points > maxToughness:
		return "", seat.Refuse("Hit points run from 1 to %d.", maxToughness)
	case a.Armour < 5 || a.Armour > 30:
		return "", seat.Refuse("An armour class runs from 5 to 30.")
	}
	f = game.Foe{ID: game.GM, Name: a.Who, Points: game.Points{Left: a.Points, Of: a.Points}, Armour: a.Armour}
	if id, ok := t.inCast(a.Who); ok {
		f.ID, f.Name = id, ""
	}
	return t.record(tough(f), fmt.Sprintf("The table is counting for %s: %d hit points, armour class %d.", t.foeName(f), a.Points, a.Armour))
}

func tough(f game.Foe) game.Event {
	return game.Event{Kind: game.Tough, Actor: f.ID, Text: f.Name, Points: &f.Points, Need: f.Armour, SeenBy: []string{game.GM}}
}

// unset refuses to count for somebody the GM hasn't said how much can take.
func unset(t *Table, name string) error {
	known := "."
	if names := t.upright(); len(names) > 0 {
		known = ", or name one the table is counting for: " + strings.Join(names, ", ") + "."
	}
	return seat.Refuse("The table doesn't know how much %s can take. Say so once with foe%s", name, known)
}

// upright is every foe that isn't down.
func (t *Table) upright() []string {
	var all []string
	foes := t.state().Foes
	for _, key := range slices.Sorted(maps.Keys(foes)) {
		if foes[key].Points.Left > 0 {
			all = append(all, t.foeName(foes[key]))
		}
	}
	return all
}

func (t *Table) hurtFoe(now *turn, f game.Foe, a hurtArgs) (string, error) {
	if slices.Contains(now.struck, f.Key()) {
		now.struck = except(now.struck, []string{f.Key()})
		return "", seat.Refuse("The table has already taken what that attack did from %s. If this is something else, or more on top, send it again.", t.foeName(f))
	}
	if f.Points.Left == 0 {
		return "", seat.Refuse("%s is down already.", capital(t.foeName(f)))
	}
	known, err := t.audience(a.To)
	if err != nil {
		return "", err
	}
	lost, _, err := t.amount(a.Dice)
	if err != nil {
		return "", err
	}
	return t.wound(f, f.Points.Lose(lost), known)
}

func (t *Table) healFoe(f game.Foe, a hurtArgs) (string, error) {
	switch {
	case a.Extra:
		return "", seat.Refuse("Only the party can be lent hit points.")
	case f.Points.Left == f.Points.Of:
		return "", seat.Refuse("%s isn't hurt.", capital(t.foeName(f)))
	}
	known, err := t.audience(a.To)
	if err != nil {
		return "", err
	}
	gained := f.Points.Of
	if !strings.EqualFold(strings.TrimSpace(a.Dice), "all") {
		if gained, _, err = t.amount(a.Dice); err != nil {
			return "", err
		}
	}
	return t.wound(f, f.Points.Gain(gained), known)
}

// wound changes what a foe has left, and shows whoever can see it how it looks, if
// that's any different.
func (t *Table) wound(f game.Foe, after game.Points, known []string) (string, error) {
	was, looks, name := f.Points.Shows(), after.Shows(), t.foeName(f)
	f.Points = after
	if _, err := t.write(tough(f)); err != nil {
		return "", err
	}
	if was != looks {
		if game.Outside(f.ID) {
			known = adding(f.ID, known)
		}
		if _, err := t.write(t.voiced(game.Event{Kind: game.Wounded, Actor: f.ID, Text: f.Name, Outcome: looks, SeenBy: known})); err != nil {
			return "", err
		}
	}
	if after.Left == 0 {
		return capital(name) + " has no hit points left. You decide whether that's dead, out cold, broken or giving up." + narrateIt, nil
	}
	told := fmt.Sprintf("%s has %s hit points left", capital(name), after)
	if looks != "" {
		told += ", and is " + looks
	}
	return told + "." + narrateIt, nil
}

// tellWounded is how a foe looks now, to somebody who sees it.
func (t *Table) tellWounded(who string, e game.Event) string {
	if !game.Outside(e.Actor) {
		who = capital(e.Text)
	}
	if who == "You" {
		return "[You're " + cmp.Or(e.Outcome, "well again") + "]"
	}
	return "[" + who + " " + game.Looks(e.Outcome) + "]"
}

// foes is what the GM should bear in mind about whoever the party might fight. The
// rest are kept, but they aren't here to fight.
func (t *Table) foes(s game.State) []string {
	var all []string
	for _, key := range slices.Sorted(maps.Keys(s.Foes)) {
		f := s.Foes[key]
		if _, here := s.Cast[key]; game.Outside(f.ID) && !here {
			continue
		}
		how := fmt.Sprintf("%s: %s hit points, armour class %d", t.foeName(f), f.Points, f.Armour)
		if looks := f.Points.Shows(); looks != "" {
			how += ", " + looks
		}
		all = append(all, how)
	}
	if len(all) == 0 {
		return nil
	}
	return []string{"The table is counting for: " + strings.Join(all, "; ") + "."}
}
