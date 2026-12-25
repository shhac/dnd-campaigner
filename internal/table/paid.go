package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// The table takes what a power costs as soon as somebody uses it. What it does it
// can carry out only for healing, so for anything else it shows the GM what the
// sheet says, and doesn't let the moment go by without asking after it.

// payment is something somebody used as they did something.
type payment struct {
	who, did string
	what     []string
}

// pays remembers what was used, for the GM to carry out.
func (t *Table) pays(e game.Event, paid price) {
	if len(paid.bought) > 0 {
		t.bought = append(t.bought, payment{who: e.Actor, did: e.Text, what: paid.bought})
	}
}

// sheetSays is what a power that was just used does, for the GM, who can't be
// expected to have every sheet by heart.
func (t *Table) sheetSays(to string, e game.Event) string {
	c, ok := t.Campaign.Character(e.Actor)
	if to != game.GM || !ok || e.Settle > 0 { // a reaction, which the table sees to
		return ""
	}
	said := ""
	for _, count := range e.Counts {
		if _, heals := c.Sheet.Cured(count.Name); heals || count.Change >= 0 || count.Rises() {
			continue
		}
		if says := c.Says(count.Name); says != "" {
			said += " [Their sheet: " + says + "]"
		}
	}
	return said
}

// unpaid asks the GM, once, to carry out what people have used, unless something
// has been done since that could be it.
func (t *Table) unpaid(now *turn) error {
	paid := t.bought
	t.bought = nil
	since := t.Log.Events()[now.began:]
	paid = slices.DeleteFunc(paid, func(p payment) bool {
		return slices.ContainsFunc(since, func(e game.Event) bool { return t.settles(e, p.who) })
	})
	if len(paid) == 0 {
		return nil
	}
	var lines []string
	for _, p := range paid {
		c, _ := t.Campaign.Character(p.who)
		line := fmt.Sprintf("%s used %s for this: “%s”", c.Name, strings.Join(p.what, " and "), p.did)
		for _, what := range p.what {
			if says := c.Says(what); says != "" {
				line += " Their sheet says: “" + says + "”."
			}
		}
		lines = append(lines, line)
	}
	return seat.Refuse("%s\nIt has been paid for, but nothing the table keeps has changed. If it gives or takes hit points, lasts a while, or helps or hinders a roll, do that now with heal, hurt, condition or check, because nothing else will. If you've told them all it does, send this again.", strings.Join(lines, "\n"))
}

// settles is whether something the GM did could be what somebody paid for.
func (t *Table) settles(e game.Event, who string) bool {
	switch e.Kind {
	case game.Hurt, game.Afflict, game.Tally:
		return true
	case game.Tough:
		return e.Points.Change != 0
	case game.Roll:
		return e.Actor == who
	case game.Ruling:
		return e.Settle > 0 && t.Log.Events()[e.Settle-1].Actor == who
	}
	return false
}
