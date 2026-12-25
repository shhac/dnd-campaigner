package table

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has attacks by the party, and counts what those they fight can take.
// The numbers are the GM's alone. Everybody else sees how a foe looks.

const (
	maxToughness = 500
	narrateIt    = " Narrate it, without the numbers."
)

type (
	foeArgs struct {
		Who    string `json:"who"`
		Points int    `json:"hit_points"`
		Armour int    `json:"armour"`
	}
	attackArgs struct {
		Who       string    `json:"who"`
		With      string    `json:"with"`
		Against   string    `json:"against"`
		Mode      dice.Mode `json:"mode"`
		Extra     string    `json:"extra"`
		ExtraFrom string    `json:"extra_from"`
		Damage    string    `json:"damage"`
		More      string    `json:"more"`
		SeenBy    []string  `json:"seen_by"`
	}
)

// rolls is an attack as the check it's rolled like.
func (a attackArgs) rolls(w campaign.Attack) checkArgs {
	return checkArgs{Who: a.Who, Skill: w.Name, Mode: a.Mode, Extra: a.Extra, ExtraFrom: a.ExtraFrom, SeenBy: a.SeenBy}
}

func (t *Table) foeTool() seat.Tool {
	return seat.NewTool("foe", "Say how much somebody or something can take, once, before the party first attacks it. The table counts its hit points from then on. The party is never told them, only how it looks: hurt, barely standing or down.",
		seat.Object(
			seat.Text("who", "Somebody you've brought in, by name, or a few words the party would use for it, such as \"the black dog\". If there are several alike, tell them apart, such as \"the taller guard\"."),
			seat.Number("hit_points", "How many it has. Somebody untrained has 4, a guard 11, a hardened fighter 30, and something fearsome 50 or more."),
			seat.Number("armour", "Its armour class: 10 for somebody in ordinary clothes, 13 in leather, 16 in mail.")),
		gmTool(t, t.toughen))
}

func (t *Table) attackTool(seenBy seat.Field) seat.Tool {
	return seat.NewTool("attack", "Have a party member attack somebody or something, with an attack from their sheet. The table rolls it against the armour class you gave with foe and, if it lands, takes the hit points. This settles what they last tried, if they are waiting on you. For an attack on another party member, use strike.",
		seat.Object(
			seat.Text("who", "The party member attacking."),
			seat.Text("with", "Which attack, as it's called on their sheet."),
			seat.Text("against", "Who or what they attack, as you named it with foe."),
			seat.Maybe(seat.OneOf("mode", "Leave out for a normal roll.", string(dice.Normal), string(dice.Advantage), string(dice.Disadvantage))),
			seat.Maybe(seat.Text("extra", "Dice that count towards hitting as well, such as 1d8 for a friend's inspiration, or -1d6 for something that hinders them.")),
			seat.Maybe(seat.Text("extra_from", "With extra: what it comes from, in a few words that anybody who sees the roll may know.")),
			seat.Maybe(seat.Text("damage", "What it does if it lands, only if that isn't what their sheet says first, such as 1d10+3 for an axe in two hands.")),
			seat.Maybe(seat.Text("more", "Harm on top if it lands, such as 2d6 for a sneak attack.")), seenBy),
		vetted(t, t.aimedWith, gmTool(t, t.attack)))
}

// aimedWith is what an attack by the party could tell them, before it's made.
func (t *Table) aimedWith(a attackArgs) []passage {
	c, err := t.member(a.Who)
	if err != nil {
		return nil
	}
	others, _ := t.party(a.SeenBy)
	to := withGM(t.canTell(c.ID, a.rolls(campaign.Attack{}), others))
	return []passage{{text: a.Against, to: to}, {text: a.ExtraFrom, to: to}}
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
	case len([]rune(a.Who)) > maxStrike:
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

func (t *Table) attack(now *turn, a attackArgs) (string, error) {
	c, w, f, err := t.targets(a)
	if err != nil {
		return "", err
	}
	check := a.rolls(w)
	others, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	rolled, helped, why, err := t.throw(c, check, w.Bonus)
	if err != nil {
		return "", err
	}
	known := withGM(t.canTell(c.ID, check, others))
	thrown := game.Event{Kind: game.Roll, Actor: c.ID, Text: game.RollText(w.Name, rolled), Roll: &rolled, Need: f.Armour, Attack: true, Outcome: "It misses.", Helped: helped, SeenBy: known}
	natural, _ := rolled.Natural()
	hits, best := thrown.Made(), natural == 20
	switch {
	case best:
		thrown.Outcome = "It hits as hard as it could."
	case hits:
		thrown.Outcome = "It hits."
	}
	if _, err := t.write(thrown); err != nil {
		return "", err
	}
	ruling := fmt.Sprintf("%s's %s, at %s: %d, needing %d. %s", c.Name, w.Name, t.foeName(f), rolled.Total, f.Armour, thrown.Outcome) + because(helped, why)
	if _, err := t.rule(c.ID, ruling); err != nil {
		return "", err
	}
	if !hits {
		return ruling + narrateIt, nil
	}
	lost, err := t.dealt(best, w.Damage, a.More)
	if err != nil {
		return "", err
	}
	now.struck = with(f.Key(), now.struck)
	told, err := t.wound(f, f.Points.Lose(lost), known)
	return ruling + " " + told, err
}

// targets is who attacks whom and with what, or why they can't.
func (t *Table) targets(a attackArgs) (c campaign.Character, w campaign.Attack, f game.Foe, err error) {
	if c, err = t.member(a.Who); err != nil {
		return c, w, f, err
	}
	w, armed := c.Sheet.Attack(a.With)
	f, known := t.foe(a.Against)
	switch {
	case !armed:
		return c, w, f, seat.Refuse("%s has no attack called %q. On their sheet: %s. For a spell that's saved against, roll the save and use hurt.", c.Name, a.With, strings.Join(weapons(c.Sheet), ", "))
	case t.Campaign.Answers(a.Against):
		return c, w, f, seat.Refuse("For an attack on one of the party, use strike.")
	case !known:
		return c, w, f, unset(t, a.Against)
	case f.Points.Left == 0:
		return c, w, f, seat.Refuse("%s is down already. Use no_roll, and narrate what they do.", capital(t.foeName(f)))
	}
	w.Damage = cmp.Or(strings.TrimSpace(a.Damage), w.Damage)
	return c, w, f, errors.Join(harmful(w.Damage), harmful(cmp.Or(a.More, "1")))
}

// dealt is what an attack that lands does, with twice the dice if it couldn't have
// been better.
func (t *Table) dealt(twice bool, harms ...string) (int, error) {
	all := 0
	for _, harm := range harms {
		if strings.TrimSpace(harm) == "" {
			continue
		}
		if twice {
			harm = dice.Twice(harm)
		}
		n, _, err := t.amount(harm)
		if err != nil {
			return 0, err
		}
		all += n
	}
	return all, nil
}

func weapons(s campaign.Sheet) []string {
	var all []string
	for _, a := range s.Attacks {
		all = append(all, a.Name)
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
