package table

import (
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has attacks by the party. What those they fight have left is counted in
// foes.go.

type attackArgs struct {
	Who     string   `json:"who"`
	With    string   `json:"with"`
	Against string   `json:"against"`
	Damage  string   `json:"damage"`
	More    string   `json:"more"`
	SeenBy  []string `json:"seen_by"`
	odds
}

func (t *Table) attackTool(seenBy seat.Field) seat.Tool {
	return seat.NewTool("attack", "Have a party member attack somebody or something, with an attack from their sheet or anything that comes to hand. The table rolls it against the armour class you gave with foe and, if it lands, takes the hit points. This settles what they last tried, if they are waiting on you. For an attack on another party member, use strike.",
		seat.Object(
			seat.Text("who", "The party member attacking."),
			seat.Text("with", "Which attack, as it's called on their sheet, or what else they hit with, such as \"a chair\" or \"their fist\"."),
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
	to := withGM(t.canTell(c.ID, true, others))
	return []passage{{text: a.Against, to: to}, {text: a.ExtraFrom, to: to}}
}

func (t *Table) attack(now *turn, a attackArgs) (string, error) {
	c, w, f, err := t.targets(now, a)
	if err != nil {
		return "", err
	}
	others, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	why := t.weakened(c.ID)
	rolled, helped, err := t.throw(c, w.Name, w.Bonus, a.odds, why)
	if err != nil {
		return "", err
	}
	known := withGM(t.canTell(c.ID, true, others))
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
func (t *Table) targets(now *turn, a attackArgs) (c campaign.Character, w campaign.Attack, f game.Foe, err error) {
	if err := needs(a.With); err != nil {
		return c, w, f, err
	}
	if c, err = t.member(a.Who); err != nil {
		return c, w, f, err
	}
	w, armed := c.Sheet.Attack(a.With)
	f, known := t.foe(a.Against)
	switch {
	case t.Campaign.Answers(a.Against):
		return c, w, f, seat.Refuse("For an attack on one of the party, use strike.")
	case !known:
		return c, w, f, unset(t, a.Against)
	case f.Points.Left == 0:
		return c, w, f, seat.Refuse("%s is down already. Use no_roll, and narrate what they do.", capital(t.foeName(f)))
	}
	if !armed {
		if now.once("attacking with " + a.With) {
			return c, w, f, seat.Refuse("%s has no attack called %q. On their sheet: %s. For a spell that's saved against, roll the save and use hurt. If it's a fist, or something they've picked up, do this again: it's rolled with only their strength.", c.Name, a.With, strings.Join(weapons(c.Sheet), ", "))
		}
		w = c.Sheet.Improvise(game.Bare(a.With))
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
