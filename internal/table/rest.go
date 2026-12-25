package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

type restArgs struct {
	Who  []string `json:"who"`
	Long bool     `json:"long"`
}

func (t *Table) rest(now *turn, a restArgs) (string, error) {
	ids, err := t.party(a.Who)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", seat.Refuse("Say who rests.")
	}
	if err := t.nothingPending(); err != nil {
		return "", err
	}
	if err := t.nobodyDying(ids); err != nil {
		return "", err
	}
	s, takes := t.state(), game.NapLong
	if a.Long {
		takes = game.SleepLong
	}
	for _, id := range ids {
		if err := t.sleeps(s, id); a.Long && err != nil {
			return "", err
		}
	}
	if err := t.unheard(now, anyone, true); err != nil {
		return "", err
	}
	if err := t.unasked(now, takes); err != nil {
		return "", err
	}
	known := slices.Clone(ids)
	for _, id := range ids {
		for _, other := range perceiving(s, s.Beside(id), id, game.Blinded) {
			if !slices.Contains(known, other) {
				known = append(known, other)
			}
		}
	}
	if _, err := t.write(t.taking(game.Event{Kind: game.Rest, Actor: game.GM, Who: ids, Long: a.Long, SeenBy: withGM(known)}, takes)); err != nil {
		return "", err
	}
	if err := t.lapse(); err != nil {
		return "", err
	}
	lines := []string{"Rested." + t.passed(s.Clock)}
	soothed := t.soothed(ids, a.Long)
	for _, id := range ids {
		how, err := t.rested(id, a.Long, soothed)
		if err != nil {
			return "", err
		}
		lines = append(lines, how)
	}
	return strings.Join(lines, "\n"), nil
}

// rested is what a rest does for one character, in words for the GM.
func (t *Table) rested(id string, long bool, soothed string) (string, error) {
	for _, h := range t.state().Bodies[id].Conditions {
		if h.Turns > 0 || h.Is(game.Asleep) || (long && h.Is(game.Exhausted)) {
			if _, err := t.cure(id, h.Name); err != nil {
				return "", err
			}
		}
	}
	mended, err := t.mends(id, long, soothed)
	if err != nil {
		return "", err
	}
	c, _ := t.Campaign.Character(id)
	back, err := t.counted(id, c.Rested(t.state(), long))
	if err != nil {
		return "", err
	}
	s := t.state()
	points := c.Points(s)
	how := fmt.Sprintf("%s has %d of %d hit points", c.Name, points.Left, points.Of)
	if mended > 0 {
		how += fmt.Sprintf(", %d more than before", mended)
	}
	if back != "" {
		how += ". " + back
	}
	for _, h := range s.Bodies[id].Conditions {
		how += fmt.Sprintf(" They are still %s.", described(h.Condition))
	}
	return strings.TrimSuffix(how, ".") + ".", nil
}

// mends gives back hit points: all of them after a night, and otherwise as much
// as their hit dice give, spent one at a time while they need them.
func (t *Table) mends(id string, long bool, soothed string) (int, error) {
	c, _ := t.Campaign.Character(id)
	s := t.state()
	before := c.Points(s)
	left := max(1, before.Left) // whoever was out cold comes round
	if long {
		left = before.Of
	}
	for _, what := range c.Sheet.Counts {
		if what.Sides == 0 || long {
			continue
		}
		counts := ledger{character: c, state: s}
		for counts.of(what).Now > 0 && before.Of-left >= what.Sides/2 {
			left = min(before.Of, left+max(1, t.Roll(what.Sides)+c.Sheet.Abilities["CON"]))
			counts.change(what, -1)
		}
		if len(counts.changed) > 0 && soothed != "" {
			more, err := t.Roll.Roll(soothed)
			if err != nil {
				return 0, err
			}
			left = min(before.Of, left+more.Total)
		}
		if _, err := t.counted(id, counts.changed); err != nil {
			return 0, err
		}
	}
	mended := left - before.Left
	if mended == 0 {
		return 0, nil
	}
	after := game.Points{Change: mended, Left: left, Of: before.Of}
	_, err := t.write(game.Event{Kind: game.Hurt, Actor: id, Text: "a rest", Points: &after, SeenBy: []string{game.GM, id}})
	return mended, err
}

// soothed is the dice that somebody resting with these people gives everybody who
// needs their hit dice, such as with a song, if anybody does.
func (t *Table) soothed(ids []string, long bool) string {
	for _, id := range ids {
		c, _ := t.Campaign.Character(id)
		if dice := c.Soothes(); dice != "" && !long {
			return dice
		}
	}
	return ""
}

// sleeps says why somebody can't sleep a night through yet, if they can't.
func (t *Table) sleeps(s game.State, id string) error {
	woke, slept := s.Slept[id]
	tired := woke + game.DayLong - game.SleepLong
	if !slept || s.Clock >= tired {
		return nil
	}
	return seat.Refuse("%s slept until %s, and won't sleep a night through again before %s. They can have a short rest.", t.name(id), t.Campaign.Time.Dated(woke), t.Campaign.Time.Dated(tired))
}

func (t *Table) nobodyDying(ids []string) error {
	s := t.state()
	if i := slices.IndexFunc(ids, func(id string) bool { return s.Down(id) && !s.Bodies[id].Saves.Stable() }); i >= 0 {
		return seat.Refuse("%s is dying, and there's no time to spare. Settle that first.", t.name(ids[i]))
	}
	return nil
}

func (t *Table) resting(to string, e game.Event) string {
	who := t.names(slices.DeleteFunc(slices.Clone(e.Who), func(id string) bool { return id == to }))
	if len(who) < len(e.Who) {
		who = append([]string{"you"}, who...)
	}
	how := "a rest, of an hour or so"
	if e.Long {
		how = "a night's sleep"
	}
	return how + ": " + strings.Join(who, ", ")
}
