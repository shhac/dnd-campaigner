package table

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has people helping themselves. What's lying about is theirs to pick up,
// and what's held out to them is theirs to take. Anything else that somebody has
// takes a roll, whoever they are, and nobody learns from trying what anyone has.

const snatching = "sleight of hand"

// forEach is words for there being as much for everybody.
var forEach = regexp.MustCompile(`(?i)\b(each|apiece|every one)\b`)

type takeArgs struct {
	What string `json:"what"`
	From string `json:"from"`
	How  string `json:"how"`
	// Offered is the words in which it was offered, unless it's held out already.
	Offered string `json:"offered"`
	Hidden  bool   `json:"hidden"`
	Mood    string `json:"mood"`
	Leaves  string `json:"leaves"`
}

func (t *Table) takeTool(id string) seat.Tool {
	return seat.NewTool("take", "Take something: whatever is lying about, what somebody is holding out to you, or a thing they aren't offering. That last might fail, so the Game Master settles how it goes, and you end your turn there."+sayAlong,
		seat.Object(
			seat.Brief("what", maxThing, "One thing, such as \"the brass key\"."),
			seat.Maybe(seat.Text("from", "Who has it. Leave out if nobody does.")),
			seat.Maybe(seat.Text("offered", "If they've plainly offered it to you, a few of the exact words they said, or that you were told, in which they did. Then it's yours. Leave out if they haven't.")),
			seat.Text("how", "What you do to get it, as a full sentence that names you, third person, present tense. Never how it turns out."), hiddenFlag(), moodField(), leavingField()),
		during(t, id, playing, func(now *turn, a takeArgs) (string, error) { return t.takes(now, id, a) }))
}

func (t *Table) takes(now *turn, id string, a takeArgs) (string, error) {
	if err := now.allows(a.What); err != nil {
		return "", err
	}
	if err := needs(a.How); err != nil {
		return "", err
	}
	if spoken.MatchString(a.How) {
		return "", seat.Refuse("Use say for the words, and take for what goes with them.")
	}
	name := game.Bare(a.What)
	if sum, money := t.Campaign.Money.Read(a.What); money {
		name = t.Campaign.Money.Say(sum)
	}
	if name == "" || tooLong(name, maxThing) {
		return "", seat.Refuse("Say what it is in a few words.")
	}
	if now.did == maxDid {
		return "", plenty
	}
	if err := t.leaving(a.Leaves); err != nil {
		return "", err
	}
	var err error
	if a.Hidden, err = t.sneaks(now, id, a.Hidden); err != nil {
		return "", err
	}
	a.How = t.modestly(id, a.How, t.sees(id, a.Hidden))
	if strings.TrimSpace(a.From) == "" {
		return t.picksUp(now, id, name, a)
	}
	from, there := t.reach(id, a.From, t.state().Beside(id))
	if _, played := t.meaning(id, a.From); played && (from == id || !there) {
		return "", seat.Refuse("There's nobody called %s with you. If it's something they've left there, leave out from.", a.From)
	}
	if held, ok := t.state().HeldOutTo(id, from, name); ok {
		x, err := t.handed(from, id, held.Name, "ask them")
		if held.Unlisted {
			x, err = held, nil
		}
		if err != nil {
			return "", seat.Refuse("They haven't got it to give any more.")
		}
		x.To = id
		return t.gets(now, id, a, x)
	}
	if strings.TrimSpace(a.Offered) != "" {
		return t.accepts(now, id, from, name, a)
	}
	return t.snatches(now, id, game.Exchange{From: from, To: id, Thing: game.Thing{Name: game.Bare(a.What)}}, a)
}

// accepts has somebody take what they were offered in so many words. Whether that was
// an offer is for the GM to judge, who can put it right.
func (t *Table) accepts(now *turn, id, from, name string, a takeArgs) (string, error) {
	if !t.sits(id) && !t.offeredIn(id, from, name, a.Offered) {
		return "", seat.Refuse("Put in offered only words that %s said to you, or that you were told, exactly as they were, and only the first time you take it. If they haven't offered it, leave that out, and the Game Master settles whether you get it.", t.calling(id)(from))
	}
	x, err := t.handed(from, id, name, "ask them")
	if err != nil {
		return "", seat.Refuse("They haven't got that to give you.")
	}
	if !t.surelyHas(from, name) {
		x.Unlisted = true
	}
	x.Offered = true
	return t.gets(now, id, a, x)
}

// offeredIn is whether these words are something that somebody heard from another, or
// that the GM told them of anybody no player's sheet says anything about, since they
// last had such a thing from them.
func (t *Table) offeredIn(id, from, name, words string) bool {
	from = t.state().Beheld(id, from)
	for _, e := range slices.Backward(game.Witnessed(t.Log.Events(), id)) {
		if e.Kind == game.Hand && e.Exchange.From == from && e.Exchange.To == id && game.Alike(e.Exchange.Name, name) {
			return false
		}
		theirs := e.Actor == from || (e.Kind == game.Narration && (from == "" || game.Outside(from)))
		if theirs && e.Played() && seat.Quotes(e.Text, words) {
			return true
		}
	}
	return false
}

// picksUp lets somebody have what they say is there. The GM can say otherwise.
func (t *Table) picksUp(now *turn, id, name string, a takeArgs) (string, error) {
	if sum, money := t.Campaign.Money.Read(name); money {
		if !t.lyingThere(id, sum) {
			return "", seat.Refuse("Nobody has said that there's %s there, or you've had it already. Take as much as you were told of. If nobody has said how much there is, pick it up with act, and the Game Master will.", name)
		}
		x, err := t.paid(game.Exchange{To: id, Unlisted: true}, sum)
		if err != nil {
			return "", err
		}
		return t.gets(now, id, a, x)
	}
	if _, has := t.state().Holds(id, name); has {
		return "", seat.Refuse("You have that already.")
	}
	return t.gets(now, id, a, game.Exchange{To: id, Thing: game.Thing{Name: name}, Unlisted: true})
}

// lyingThere is whether somebody has been told of this much money, or of more, by
// anybody but themselves, since they last saw any picked up. If there was so much for
// each of them, only what they've had themselves counts. Whether it's there for them is
// for the GM to judge, who can put it right.
func (t *Table) lyingThere(id string, sum campaign.Sum) bool {
	enough, gone := t.Campaign.Money.Telling(sum), false
	for _, e := range slices.Backward(game.Witnessed(t.Log.Events(), id)) {
		if x := e.Exchange; e.Kind == game.Hand && x.Coin == sum.Coin && x.From == "" && x.To != "" {
			if gone = true; x.To == id {
				return false
			}
			continue
		}
		if e.Actor == id && e.Kind != game.Hand {
			continue
		}
		told := e.Text
		if e.Kind == game.Hand && e.Exchange.To == "" {
			told = e.Exchange.Name
		}
		if enough(told) {
			return !gone || forEach.MatchString(told)
		}
	}
	return false
}

// gets records what somebody does to get something, and that they have it.
func (t *Table) gets(now *turn, id string, a takeArgs, x game.Exchange) (string, error) {
	seen := t.sees(id, a.Hidden)
	if x.From != "" {
		seen = adding(x.From, seen)
	}
	answer, err := t.does(t.voiced(game.Event{Kind: game.Action, Actor: id, Text: a.How, Mood: a.Mood, SeenBy: seen}), a.Hidden, price{}, "It's yours.")
	if err != nil {
		return "", err
	}
	now.did++
	if err := t.remains(id, a.Leaves, a.Hidden); err != nil {
		return "", err
	}
	return t.record(t.voiced(game.Event{Kind: game.Hand, Actor: id, Exchange: &x, SeenBy: seen}), answer+t.leaves(x, id))
}

// snatches is somebody going for what another has. They're told the same whether or
// not it's there.
func (t *Table) snatches(now *turn, id string, x game.Exchange, a takeArgs) (string, error) {
	e := game.Event{Kind: game.Attempt, Actor: id, Text: a.How, Skill: snatching, Mood: a.Mood, Exchange: &x, SeenBy: t.sees(id, a.Hidden)}
	answer, err := t.does(t.voiced(e), a.Hidden, price{}, "The Game Master will settle it. End your turn here.")
	if err == nil {
		now.tried = true
	}
	return answer, err
}

// reaching is what somebody is trying to take, for the GM, who has to settle it.
func (t *Table) reaching(to string, e game.Event) string {
	if e.Exchange == nil || to != game.GM {
		return ""
	}
	from := "somebody nobody plays"
	if e.Exchange.From != "" {
		from = t.name(e.Exchange.From)
	}
	return fmt.Sprintf(" [%s is trying to take “%s” from %s. Settle it with check, and the table moves it if it works. If it can't go wrong, use no_roll and then change_hands.]", t.name(e.Actor), e.Exchange.Name, from)
}

// snatched has whatever somebody was trying to take change hands if it worked, and
// tells the GM. Where the table can't tell that it was there, the GM says.
func (t *Table) snatched(attempt game.Event, worked bool) (string, error) {
	if attempt.Exchange == nil || !worked {
		return "", nil
	}
	x := *attempt.Exchange
	if !t.surelyHas(x.From, x.Name) {
		return " If it was there to be had, use change_hands now. If it wasn't, narrate what they find instead.", nil
	}
	x, err := t.handed(x.From, x.To, x.Name, "")
	if err != nil {
		return "", err
	}
	if _, err := t.write(game.Event{Kind: game.Hand, Actor: game.GM, Exchange: &x, SeenBy: attempt.SeenBy}); err != nil {
		return "", err
	}
	return fmt.Sprintf(" %s has it now, so don't use change_hands.", t.name(x.To)), nil
}

// surelyHas is whether the table knows that somebody has a thing, or the money.
func (t *Table) surelyHas(id, what string) bool {
	if id == "" {
		return false
	}
	if !t.Campaign.InParty(id) {
		_, has := t.state().Holds(id, what)
		return has
	}
	_, err := t.handed(id, "", what, "")
	return err == nil
}

// grabs settles somebody outside the party trying to take something. They have no
// sheet, so the GM says how good they are.
func (t *Table) grabs(id string, a checkArgs) (string, error) {
	s := t.state()
	i := slices.IndexFunc(s.Pending, func(e game.Event) bool { return e.Actor == id })
	if i < 0 {
		return "", seat.Refuse("%s isn't trying anything. Only the party roll otherwise.", t.name(id))
	}
	if a.Bonus < -5 || a.Bonus > 20 {
		return "", seat.Refuse("A bonus runs from -5 to 20.")
	}
	more, helped, err := t.lent(a.odds)
	if err != nil {
		return "", err
	}
	others, err := t.party(a.SeenBy)
	if err != nil {
		return "", err
	}
	mode := a.Mode
	if why := t.hampered(id, a.Skill); why != "" {
		mode = worse(mode)
	}
	return t.settle(id, a, t.Roll.D20(a.Bonus+more, mode), helped, "", others)
}

// offers holds something out for somebody to take or leave.
func (t *Table) offers(now *turn, x game.Exchange, hidden bool, seen []string) (string, error) {
	answer, err := t.does(t.voiced(game.Event{Kind: game.HeldOut, Actor: x.From, Exchange: &x, SeenBy: seen}), hidden, price{}, "It's there for the taking.")
	if err == nil {
		now.did++
	}
	return answer, err
}

func (t *Table) tellHeldOut(to, who string, e game.Event) string {
	whom := "anybody"
	switch e.Exchange.To {
	case "":
	case to:
		whom = "you"
	default:
		whom = t.namesTo(to, []string{e.Exchange.To})[0]
	}
	told := fmt.Sprintf("[%s holds out %s to %s", who, e.Exchange.What(), whom)
	if to != game.GM && to != e.Actor && (e.Exchange.To == "" || e.Exchange.To == to) {
		told += ". Use take if you want it"
	}
	return told + "]"
}
