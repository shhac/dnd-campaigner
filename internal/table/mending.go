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

// This file has the table do what people's own healing does. They say what they
// use and on whom, and it takes what that costs, rolls, and gives the hit points
// back, so that nobody pays for something that never happens.

type healArgs struct {
	With    string `json:"with"`
	Who     string `json:"who"`
	HowMany int    `json:"how_many"`
	Slot    int    `json:"slot"`
}

// mending is what somebody's healing will do, once the deed it's part of is done.
type mending struct {
	cure  campaign.Cure
	who   string
	many  int // from a pool
	above int // how many levels the slot is above the least it takes
	// nothing is why there's nothing in it for them, if there isn't.
	nothing string
}

// healingField lets somebody say what they heal with, if they have anything.
func healingField(c campaign.Character) []seat.Field {
	if len(c.Sheet.Cures) == 0 {
		return nil
	}
	var names, gives []string
	pool, spell := false, false
	for _, cure := range c.Sheet.Cures {
		names = append(names, cure.Name)
		gives = append(gives, cure.Name+" gives "+cure.Gives())
		pool, spell = pool || cure.Pool, spell || cure.Spell()
	}
	fields := []seat.Field{seat.OneOf("with", "Which.", names...), seat.Text("who", "Who it's for, yourself included.")}
	if pool {
		fields = append(fields, seat.Maybe(seat.Number("how_many", "How much of a pool to use. Leave out for as much as they need.")))
	}
	if spell {
		fields = append(fields, seat.Maybe(seat.Number("slot", "The level of slot, for a spell. Leave out for the lowest you have.")))
	}
	return []seat.Field{seat.Maybe(seat.Each("healing", "Whom you heal or treat as you do this, and with what. The table takes what it costs, rolls, and gives them their hit points back there and then, so don't put it in using as well. "+strings.Join(gives, "; ")+".", fields...))}
}

// spendable is what somebody can use up besides their healing, which has a field
// of its own.
func spendable(c campaign.Character) []string {
	return slices.DeleteFunc(c.Sheet.Uses(), func(name string) bool { _, heals := c.Sheet.Cured(name); return heals })
}

// heals works out what somebody's healing will take from them and do for others,
// or says why it can't.
func (t *Table) heals(id string, healing []healArgs, counts *ledger) ([]mending, error) {
	var all []mending
	c := counts.character
	spells := map[string]int{} // how many each spell has been turned to, by its name
	for _, h := range healing {
		cure, ok := c.Sheet.Cure(h.With)
		if !ok {
			return nil, seat.Refuse("You have nothing called %s to heal with.", h.With)
		}
		who, err := t.healed(id, h.Who, cure)
		if err != nil {
			return nil, err
		}
		m := mending{cure: cure, who: who, nothing: t.unhelped(who, cure)}
		if slices.ContainsFunc(all, func(other mending) bool { return other.who == who && other.cure == cure }) {
			return nil, seat.Refuse("%s is there twice.", t.name(who))
		}
		if _, inParty := t.Campaign.Character(who); m.nothing != "" && inParty {
			all = append(all, m) // it isn't wasted on them
			continue
		}
		spells[cure.Name]++
		if spells[cure.Name] > 1 && cure.Most > 1 {
			if spells[cure.Name] > cure.Most {
				return nil, seat.Refuse("%s helps no more than %d people.", cure.Name, cure.Most)
			}
			m.above = all[slices.IndexFunc(all, func(first mending) bool { return first.cure == cure && first.nothing == "" })].above
			all = append(all, m)
			continue
		}
		if err := t.costs(&m, h, counts); err != nil {
			return nil, err
		}
		all = append(all, m)
	}
	return all, nil
}

// healed is who somebody can reach to heal.
func (t *Table) healed(id, name string, cure campaign.Cure) (string, error) {
	who, there := t.reach(id, name, with(id, t.state().Beside(id)))
	switch {
	case !there:
		return "", seat.Refuse("There's nobody called %s here with you.", name)
	case cure.Self && who != id:
		return "", seat.Refuse("%s helps only you.", cure.Name)
	}
	return who, nil
}

// unhelped is why a cure would do nothing for somebody. Those outside the party
// have no hit points for the table to count.
func (t *Table) unhelped(who string, cure campaign.Cure) string {
	c, ok := t.Campaign.Character(who)
	if !ok {
		return "the Game Master says how they do"
	}
	s := t.state()
	if p := c.Points(s); p.Left >= p.Of {
		return "they've no hit points to get back, so none of it was used"
	}
	if cure.Once && slices.Contains(s.Tended[who], cure.Name) {
		return "it has done all it can for them until they've had a rest, so none of it was used"
	}
	return ""
}

// costs takes what one use of a cure does from whoever has it.
func (t *Table) costs(m *mending, h healArgs, counts *ledger) error {
	sheet := counts.character.Sheet
	if m.cure.Spell() {
		slot, ok := lowest(counts, max(m.cure.Slot, h.Slot))
		if !ok {
			return seat.Refuse("You have no spell slot left that would do for %s. Do something else.", m.cure.Name)
		}
		m.above = slot.Slot - m.cure.Slot
		counts.change(slot, -1)
		return nil
	}
	if m.cure.Uses == "" {
		return nil
	}
	what, _ := sheet.Find(m.cure.Uses)
	now := counts.of(what).Now
	m.many = 1
	if m.cure.Pool {
		m.many = min(max(1, h.HowMany), now)
		if h.HowMany <= 0 {
			m.many = min(t.lacks(m.who), now)
		}
	}
	if now < 1 {
		return seat.Refuse("%s", tooFew(what, now))
	}
	counts.change(what, -m.many)
	return nil
}

// lacks is how many hit points somebody is short of.
func (t *Table) lacks(who string) int {
	c, ok := t.Campaign.Character(who)
	if !ok {
		return 1
	}
	p := c.Points(t.state())
	return max(1, p.Of-p.Left)
}

// lowest is the least spell slot they have left, of this level or higher.
func lowest(counts *ledger, level int) (campaign.Counted, bool) {
	var found campaign.Counted
	for _, what := range counts.character.Sheet.Counts {
		if what.Slot >= level && counts.of(what).Now > 0 && (found.Slot == 0 || what.Slot < found.Slot) {
			found = what
		}
	}
	return found, found.Slot > 0
}

// mend gives the hit points back, now that the deed is done, and tells whoever did
// it how that went. If it went unnoticed, only whoever is better knows that they
// are, and nobody knows why.
func (t *Table) mend(id string, all []mending, hidden bool) (string, error) {
	answer := ""
	for _, m := range all {
		whom := t.calling(id)(m.who)
		if m.who == id {
			whom = "You"
		}
		if m.nothing != "" {
			answer += " " + whom + ": " + m.nothing + "."
			continue
		}
		c, _ := t.Campaign.Character(m.who)
		before := c.Points(t.state())
		got, rolled, err := t.restores(m, c, before)
		if err != nil {
			return "", err
		}
		after := before.Gain(got)
		known, from := t.sees(id, hidden), t.name(id)+"'s care"
		switch {
		case hidden:
			from = "a sudden ease"
		case m.who == id: // what their powers are called is theirs to know
			from = "looking after themselves"
		}
		if _, err := t.write(game.Event{Kind: game.Hurt, Actor: m.who, Text: from, Cure: m.cure.Name, Roll: rolled, Points: &after, SeenBy: withGM(with(m.who, party(known)))}); err != nil {
			return "", err
		}
		answer += " " + whom + ": " + better(after)
	}
	return answer, nil
}

// spared is why healing cost nothing, for the GM, who would otherwise take it off them.
func (t *Table) spared(all []mending) string {
	var lines []string
	for _, m := range all {
		if m.nothing != "" {
			lines = append(lines, fmt.Sprintf("%s did nothing for %s and cost nothing: %s.", m.cure.Name, t.name(m.who), m.nothing))
		}
	}
	return strings.Join(lines, " ")
}

// party leaves out the GM, whom withGM puts back.
func party(ids []string) []string {
	return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == game.GM })
}

// better is how somebody who has been healed looks to whoever healed them, who
// isn't told anybody's numbers.
func better(p game.Points) string {
	if p.Left == p.Of {
		return "as good as new."
	}
	if 2*p.Left >= p.Of {
		return "better, though not all the way."
	}
	return "better, but still badly hurt."
}

// restores is how many hit points a cure gives somebody.
func (t *Table) restores(m mending, c campaign.Character, before game.Points) (int, *dice.Result, error) {
	if m.cure.Pool {
		return m.many, nil, nil
	}
	roll := t.Roll
	if m.cure.Fullest && before.Left == 0 {
		roll = func(sides int) int { return sides }
	}
	var many, sides int
	if _, err := fmt.Sscanf(m.cure.Dice, "%dd%d", &many, &sides); err != nil {
		many = 1
		if _, err := fmt.Sscanf(m.cure.Dice, "d%d", &sides); err != nil {
			return 0, nil, fmt.Errorf("%s gives back %q: %w", m.cure.Name, m.cure.Dice, err)
		}
	}
	rolled, err := roll.Roll(fmt.Sprintf("%dd%d%+d", many+m.above, sides, m.cure.Plus))
	if err != nil {
		return 0, nil, err
	}
	got := rolled.Total
	if m.cure.Theirs {
		theirs, _ := c.Sheet.Find("Hit Dice")
		got += theirs.Of
	}
	return max(1, got), &rolled, nil
}
