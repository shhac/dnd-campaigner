package table

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps track of money, and of who has what worth remembering. Somebody
// who has been robbed without noticing goes on believing they have it.

const maxThing = 80

type (
	giveArgs struct {
		What   string `json:"what"`
		To     string `json:"to"`
		Offer  bool   `json:"offer"`
		Hidden bool   `json:"hidden"`
		Leaves string `json:"leaves"`
	}
	handArgs struct {
		What  string   `json:"what"`
		From  string   `json:"from"`
		Into  string   `json:"into"`
		Notes string   `json:"notes"`
		To    []string `json:"to"`
	}
)

func (t *Table) belongingTools() []seat.Tool {
	return []seat.Tool{
		seat.NewTool("change_hands", "Someone gets, loses or takes a thing worth remembering, or money. Use it whenever a party member finds, buys, pockets, spends or uses up something, and narrate it. When they give something away themselves, it's done already. The table keeps their money, so don't keep count yourself.",
			seat.Object(
				seat.Text("what", "One thing, such as \"the brass key\", or money, such as \"3 "+t.Campaign.Money.First()+"\". Money here is "+t.Campaign.Money.Names()+"."),
				seat.Maybe(seat.Text("from", "Who loses it. Leave out if it comes from nobody in play.")),
				seat.Maybe(seat.Text("into", "Who gets it. Leave out if it's spent, lost or used up.")),
				seat.Maybe(seat.Brief("notes", maxNotes, "What whoever gets it can tell about it, spoken to them as \"you\". Only they see this.")),
				seat.List("to", "Who notices: names, or \"everyone\". Whoever gets it always knows. If whoever loses it doesn't notice, name only those who do.")),
			gmTool(t, t.changeHands)),
	}
}

func (t *Table) giveTool(id string) seat.Tool {
	return seat.NewTool("give", "Hand something you have to somebody with you, pay them, or part with it.",
		seat.Object(
			seat.Text("what", "One of your things, or money, such as \"3 "+t.Campaign.Money.First()+"\"."),
			seat.Maybe(seat.Text("to", "Who gets it. Leave out to spend it, leave it somewhere or throw it away.")),
			seat.Maybe(seat.Flag("offer", "true to hold it out for them to take or leave, and for anybody here if you leave out to. Otherwise it's in their hands.")), hiddenFlag(), leavingField()),
		during(t, id, playing, func(now *turn, a giveArgs) (string, error) { return t.give(now, id, a) }))
}

func (t *Table) give(now *turn, id string, a giveArgs) (string, error) {
	if err := now.allows(a.What); err != nil {
		return "", err
	}
	if now.did == maxDid {
		return "", plenty
	}
	to := ""
	if a.To != "" {
		var ok bool
		if to, ok = t.reach(id, a.To, t.state().Beside(id)); !ok || to == id {
			return "", seat.Refuse("There's nobody called %s with you.", a.To)
		}
	}
	if _, money := t.Campaign.Money.Read(a.What); money && game.Outside(id) && now.once("paying") {
		return "", seat.Refuse("Nobody keeps count of your money but you. If you'd have that much on you and mean to part with it, do it again just as you did.")
	}
	if err := t.misses(id, a.What); err != nil {
		return "", err
	}
	if err := t.leaving(a.Leaves); err != nil {
		return "", err
	}
	x, err := t.handed(id, to, a.What, "send it again")
	if err != nil && t.trifle(id, a.What) && !now.once("giving away "+game.Bare(a.What)) {
		x, err = game.Exchange{From: id, To: to, Thing: game.Thing{Name: game.Bare(a.What)}, Unlisted: true}, nil
	}
	if err != nil {
		return "", err
	}
	if _, has := t.state().Holds(id, x.Name); game.Outside(id) && !has && x.Coin == "" {
		x.Unlisted = true
	}
	hidden, err := t.sneaks(now, id, a.Hidden)
	if err != nil {
		return "", err
	}
	seen := t.sees(id, hidden)
	if to != "" {
		seen = adding(to, seen)
	}
	if a.Offer {
		return t.offers(now, x, hidden, seen)
	}
	who, how := x.How(t.calling(id), true)
	answer, err := t.does(t.voiced(game.Event{Kind: game.Hand, Actor: id, Exchange: &x, SeenBy: seen}), hidden, price{}, who+" "+how+"."+t.leaves(x, id))
	if err != nil {
		return "", err
	}
	now.did++
	return answer, t.remains(id, a.Leaves, hidden)
}

func (t *Table) changeHands(now *turn, a handArgs) (string, error) {
	from, err := t.holder(a.From)
	if err != nil {
		return "", err
	}
	into, err := t.holder(a.Into)
	if err != nil {
		return "", err
	}
	notes := strings.TrimSpace(a.Notes)
	switch {
	case from == into:
		return "", seat.Refuse("Say who loses it in from, or who gets it in into.")
	case tooLong(notes, maxNotes):
		return "", seat.Refuse("Keep the notes to a sentence or two.")
	}
	whom := into
	if !t.Campaign.InParty(whom) {
		whom = from
	}
	known, err := t.audienceOf(whom, a.To)
	if err != nil {
		return "", err
	}
	x, err := t.handed(from, into, a.What, "leave out from")
	if err != nil {
		return "", err
	}
	if _, has := t.state().Holds(into, x.Name); from == "" && x.Coin == "" && has && now.once("another "+x.Name) {
		return "", seat.Refuse("%s has %s already, so that's done. If this is another one, do it again just as it was.", t.name(into), x.What())
	}
	if x.Coin == "" && notes != "" {
		x.Notes = notes
	}
	if into != "" {
		known = adding(into, known)
	}
	who, how := x.How(t.name, true)
	return t.record(game.Event{Kind: game.Hand, Actor: game.GM, Exchange: &x, SeenBy: known}, who+" "+how+"."+t.leaves(x, from)+t.leaves(x, into))
}

// holder is somebody in play, or one of the party who has died, or nobody.
func (t *Table) holder(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", nil
	}
	if id, ok := t.find(name); ok && slices.Contains(t.state().Dead, id) {
		return id, nil
	}
	ids, err := t.people([]string{name})
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

// handed works out what changes hands, or says why it can't. Only the party's
// money is counted, and only they have a sheet to say what they began with.
func (t *Table) handed(from, to, what, unwritten string) (game.Exchange, error) {
	x := game.Exchange{From: from, To: to}
	if sum, ok := t.Campaign.Money.Read(what); ok {
		return t.paid(x, sum)
	}
	x.Name = game.Bare(what)
	if x.Name == "" || tooLong(x.Name, maxThing) {
		return x, seat.Refuse("Say what it is in a few words.")
	}
	if from == "" {
		return x, nil
	}
	s := t.state()
	if lot, ok := t.lot(from, what); ok {
		x.Of = lot
		x.Many, x.Name, _ = game.Portion(what, lot)
		return x, nil
	}
	if had, ok := s.Holds(from, x.Name); ok {
		x.Name = had.Name // what the last one could tell about it is still theirs alone
		return x, nil
	}
	if c, ok := t.Campaign.Character(from); ok && (!c.Began(x.Name) || s.Parted(from, x.Name)) {
		return x, seat.Refuse("%s has no %s. Use its name from the sheet, or from what they've come by since: %s. If they'd have had it all along, or have made it, and nobody has written that down, %s.", c.Name, x.Name, cmp.Or(t.carrying(s, from), "nothing yet"), unwritten)
	}
	return x, nil
}

// lot is what somebody has several of, when they mean only some of them.
func (t *Table) lot(id, what string) (string, bool) {
	s := t.state()
	some := func(whole string) bool { _, _, ok := game.Portion(what, whole); return ok }
	for _, had := range s.Things[id] {
		if some(had.Name) {
			return had.Name, true
		}
	}
	c, ok := t.Campaign.Character(id)
	if !ok || s.Parted(id, what) {
		return "", false
	}
	lots := c.Lots()
	i := slices.IndexFunc(lots, some)
	if i < 0 {
		return "", false
	}
	return lots[i], true
}

// trifle is whether a thing that somebody isn't down as having could still be about
// them, such as a button or a bit of string: it isn't money, nor anything they've
// already parted with. The GM can say otherwise.
func (t *Table) trifle(id, what string) bool {
	if _, money := t.Campaign.Money.Read(what); money {
		return false
	}
	return !t.state().Parted(id, game.Bare(what)) && !game.GaveAway(t.Log.Events(), id, game.Bare(what))
}

// misses is somebody reaching for what they think they have, and learning that
// it's gone.
func (t *Table) misses(id, what string) error {
	c, ok := t.Campaign.Character(id)
	if !ok {
		return nil
	}
	x, gone := t.missesThing(c, game.Bare(what))
	if sum, money := t.Campaign.Money.Read(what); money {
		x, gone = t.missesMoney(c, sum)
	}
	if !gone {
		return nil
	}
	if _, err := t.write(game.Event{Kind: game.Hand, Actor: id, Exchange: &x, SeenBy: withGM([]string{id})}); err != nil {
		return err
	}
	who, how := x.How(t.name, true)
	return seat.Refuse("%s %s.%s Nobody else knows yet.", who, how, t.leaves(x, id))
}

// missesMoney is whether somebody has less of a coin than they think, and too
// little for this.
func (t *Table) missesMoney(c campaign.Character, sum campaign.Sum) (game.Exchange, bool) {
	left := c.Purse(t.state())[sum.Coin]
	gone := left < sum.Many && left != c.Purse(t.known(c.ID))[sum.Coin]
	return game.Exchange{From: c.ID, Missed: true, Thing: game.Thing{Name: "money"}, Coin: sum.Coin, Left: map[string]int{c.ID: left}}, gone
}

// missesThing is whether somebody thinks they have a thing, and hasn't.
func (t *Table) missesThing(c campaign.Character, name string) (game.Exchange, bool) {
	real, thought := t.state(), t.known(c.ID)
	if had, ok := thought.Holds(c.ID, name); ok {
		name = had.Name
	} else if !c.Began(name) || thought.Parted(c.ID, name) {
		return game.Exchange{}, false
	}
	_, has := real.Holds(c.ID, name)
	return game.Exchange{From: c.ID, Missed: true, Thing: game.Thing{Name: name}}, !has && (!c.Began(name) || real.Parted(c.ID, name))
}

func (t *Table) paid(x game.Exchange, sum campaign.Sum) (game.Exchange, error) {
	x.Name, x.Coin, x.Left = t.Campaign.Money.Say(sum), sum.Coin, map[string]int{}
	s := t.state()
	for id, change := range map[string]int{x.From: -sum.Many, x.To: sum.Many} {
		c, ok := t.Campaign.Character(id)
		if !ok {
			continue
		}
		left := c.Purse(s)[sum.Coin] + change
		if left < 0 {
			return x, seat.Refuse("%s hasn't that much. They have %s.", c.Name, t.Campaign.Money.Say(campaign.Sum{Coin: sum.Coin, Many: left - change}))
		}
		x.Left[id] = left
	}
	return x, nil
}

// leaves is what money somebody has after some of it changed hands.
func (t *Table) leaves(x game.Exchange, id string) string {
	left, counted := x.Left[id]
	if !counted {
		return ""
	}
	return fmt.Sprintf(" %s has %s now.", t.name(id), t.Campaign.Money.Say(campaign.Sum{Coin: x.Coin, Many: left}))
}

// known is how a game stands as far as one person has seen.
func (t *Table) known(id string) game.State {
	if id == game.GM {
		return t.state()
	}
	return game.Replay(game.Witnessed(t.Log.Events(), id))
}

// carrying is what somebody has that isn't as their sheet says.
func (t *Table) carrying(s game.State, id string) string {
	var parts []string
	for _, thing := range s.Things[id] {
		parts = append(parts, noted(thing))
	}
	c, ok := t.Campaign.Character(id)
	if gone := s.Parting[id]; ok && len(gone) > 0 {
		parts = append(parts, "no longer "+strings.Join(gone, ", "))
	}
	if ok && len(s.Purses[id]) > 0 {
		wealth := t.Campaign.Money.Wealth(c.Purse(s))
		if wealth == "" {
			wealth = "no money"
		}
		parts = append(parts, wealth)
	}
	return strings.Join(parts, "; ")
}

func noted(thing game.Thing) string {
	if notes := strings.TrimRight(thing.Notes, "."); notes != "" {
		return thing.Name + " (" + notes + ")"
	}
	return thing.Name
}

// possessions tells somebody what they carry that their sheet doesn't say.
func (t *Table) possessions(id string) string {
	has := t.carrying(t.known(id), id)
	if has == "" {
		return ""
	}
	return "What you have now, besides what's on your sheet: " + has + ".\n\n"
}

// holdings is the same for everybody, for the GM.
func (t *Table) holdings(s game.State) []string {
	var lines []string
	for _, id := range slices.Sorted(maps.Keys(s.Cast)) {
		if has := t.carrying(s, id); has != "" {
			lines = append(lines, t.name(id)+" has: "+has+".")
		}
	}
	for _, id := range s.Present() {
		if has := t.carrying(s, id); has != "" {
			lines = append(lines, t.name(id)+" has, besides what's on their sheet: "+has+".")
		}
	}
	return lines
}

// tellHand puts something changing hands into words for somebody who noticed.
func (t *Table) tellHand(to string, e game.Event) string {
	x := *e.Exchange
	name := func(id string) string {
		if id == to {
			return "you"
		}
		return t.namesTo(to, []string{id})[0]
	}
	line := "[" + x.Name
	if x.Missed {
		line = fmt.Sprintf("[%s finds %s gone", name(x.From), x.Name)
		if x.From == to {
			line = "[You find " + x.Name + " gone"
		}
	}
	switch {
	case x.Missed:
	case x.To == "":
		line += ", from " + name(x.From) + ", gone"
	case x.From == "":
		line += ", to " + name(x.To)
	default:
		line += ", from " + name(x.From) + ", to " + name(x.To)
	}
	if x.Notes != "" && (to == x.To || to == game.GM) {
		line += ": " + x.Notes
	}
	if left, ok := x.Left[to]; ok {
		line += fmt.Sprintf(". You have %s now", t.Campaign.Money.Say(campaign.Sum{Coin: x.Coin, Many: left}))
	}
	if x.Unlisted && x.From == "" && to == game.GM {
		return line + ". Nobody had said that it was there for the taking. If it couldn't be, or somebody would stop them, say so in play, and put it right with change_hands]"
	}
	if x.Made && to == game.GM {
		return line + ". They've just made it. If they couldn't have, say so in play, and put it right with change_hands]"
	}
	if x.Offered && to == game.GM {
		line += ". They took it as offered to them. If it wasn't, or not as much, say so in play, and put it right with change_hands"
	} else if x.Unlisted && to == game.GM {
		line += ". Nobody had written down that they had it. If they couldn't have, say so in play, and put it right with change_hands"
	}
	return strings.TrimSuffix(line, ".") + "]"
}
