package table

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps count of what a body can take: hit points, dying, and whatever
// else has hold of somebody.

const (
	maxNotes = 300
	maxLasts = 100
	// deathSave is what a d20 has to reach for somebody dying to hold on.
	deathSave = 10
)

type (
	hurtArgs struct {
		Who   string   `json:"who"`
		Dice  string   `json:"dice"`
		From  string   `json:"from"`
		To    []string `json:"to"`
		Extra bool     `json:"extra"`
	}
	conditionArgs struct {
		Who     string   `json:"who"`
		Name    string   `json:"condition"`
		Notes   string   `json:"notes"`
		Turns   int      `json:"turns"`
		Minutes int      `json:"minutes"`
		Until   string   `json:"until"`
		Unaware bool     `json:"unaware"`
		Over    bool     `json:"over"`
		To      []string `json:"to"`
	}
)

func (t *Table) healthTools() []seat.Tool {
	to := seat.List("to", "Who else can tell: names, or \"everyone\". Whoever it happens to always knows. If nobody else could, name only them.")
	return []seat.Tool{
		seat.NewTool("hurt", "Take hit points from a party member, or somebody they fight, for anything but an attack, such as a fall, a fire or a spell they had to save against. For an attack on the party use strike, and for one of theirs attack. The table rolls, counts, and says when they go down, so don't keep count yourself. Then narrate it.",
			seat.Object(seat.Text("who", "The party member, or somebody whose hit points you've set with foe."), seat.Text("dice", "How much: dice such as 1d6+2, or a number."), seat.Text("from", "What hurts them, in a few words they'd use themselves, such as \"the fall\"."), to),
			gmTool(t, t.hurt)),
		seat.NewTool("heal", "Give a party member, or somebody you've set with foe, hit points back, for good care, a potion or somebody outside the party's spell. It brings round someone who is down. When a party member heals with something on their own sheet, the table has done it already, and you'll have been told.",
			seat.Object(seat.Text("who", "The party member."), seat.Text("dice", "How much: dice such as 1d8+3, a number, or \"all\"."), seat.Text("from", "What helps them, in a few words they'd use themselves."),
				seat.Maybe(seat.Flag("extra", "true for temporary hit points, which are lent to them on top of their own and go first.")), to),
			gmTool(t, t.heal)),
		seat.NewTool("condition", "Give someone a condition, change one they have, or end it. It can be anything, good or bad: poisoned, blessed, or one of your own. The table acts by itself on "+strings.Join(slices.Sorted(maps.Keys(means)), ", ")+". For any other, you decide what it lets them do or stops them doing.",
			seat.Object(
				seat.Text("who", "Who has it, in the party or brought in with enter."),
				seat.Text("condition", "What it's called, in a word or two that follow \"they are\"."),
				seat.Maybe(seat.Text("notes", "What it means for them and what they could do with it, spoken to them as \"you\". Needed for any condition of your own.")),
				seat.Maybe(seat.Number("turns", "How many of their own turns it lasts. The table counts them and ends it.")),
				seat.Maybe(seat.Number("minutes", "Or how many minutes it lasts, such as 60 for an hour. The table ends it when the clock gets there.")),
				seat.Maybe(seat.Text("until", "Or what ends it, such as \"until dawn\". You end it, with over.")),
				seat.Maybe(seat.Flag("unaware", "true if they have it without knowing.")),
				seat.Maybe(seat.Flag("over", "true to end it.")),
				seat.Maybe(seat.List("to", "Who else can tell that they have it: names, or \"everyone\". Leave out if nobody else can."))),
			gmTool(t, t.condition)),
	}
}

// amount is a number, or what some dice come to.
func (t *Table) amount(text string) (int, *dice.Result, error) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err == nil {
		return n, nil, atLeastOne(n)
	}
	rolled, err := t.Roll.Roll(text)
	if err != nil {
		return 0, nil, seat.Refuse("%v", err)
	}
	return max(1, rolled.Total), &rolled, nil
}

func atLeastOne(n int) error {
	if n < 1 {
		return seat.Refuse("It has to be at least 1.")
	}
	return nil
}

func (t *Table) hurt(now *turn, a hurtArgs) (string, error) {
	if f, ok := t.foe(a.Who); ok {
		return t.hurtFoe(now, f, a)
	}
	c, known, err := t.patient(a)
	if err != nil {
		return "", err
	}
	if slices.Contains(now.struck, c.ID) {
		now.struck = except(now.struck, []string{c.ID})
		return "", seat.Refuse("The table has already taken what that attack did from %s. If this is something else, or more on top, send it again.", c.Name)
	}
	lost, rolled, err := t.amount(a.Dice)
	if err != nil {
		return "", err
	}
	return t.harm(c, known, a.From, lost, rolled)
}

// harm takes hit points from one of the party.
func (t *Table) harm(c campaign.Character, known []string, from string, lost int, rolled *dice.Result) (string, error) {
	s := t.state()
	before := c.Points(s)
	if s.Past == game.Telling {
		lost = min(lost, before.Extra+before.Left-1) // they live, or there'd be no story
	}
	after := before.Lose(lost)
	stood, err := t.stands(c, before, &after)
	if err != nil {
		return "", err
	}
	if _, err := t.write(game.Event{Kind: game.Hurt, Actor: c.ID, Text: from, Roll: rolled, Points: &after, SeenBy: known}); err != nil {
		return "", err
	}
	switch {
	case before.Left == 0:
		saves := s.Bodies[c.ID].Saves
		if saves.Stable() {
			saves = game.Saves{}
		}
		saves.Failed++
		return c.Name + " was already down, so that's a failed death save.", t.fares(c.ID, saves)
	case after.Left == 0:
		return c.Name + " has no hit points left and is out cold. They have no turns, and take in nothing unless you narrate it to them alone, such as a dream. The table rolls their death saves as each round begins, and heal brings them round. Narrate it.", nil
	}
	return fmt.Sprintf("%s loses %d and has %s left. %sNarrate it, without the numbers.", c.Name, -after.Change, after, stood), nil
}

// stands has whatever keeps somebody on their feet do so, if they have it left,
// when they'd have gone down.
func (t *Table) stands(c campaign.Character, before game.Points, after *game.Points) (string, error) {
	if after.Left > 0 || before.Left == 0 {
		return "", nil
	}
	what, ok := c.Stands()
	if !ok || c.Count(t.state(), what).Now < 1 {
		return "", nil
	}
	counts := ledger{character: c, state: t.state()}
	counts.change(what, -1)
	if _, err := t.counted(c.ID, counts.changed); err != nil {
		return "", err
	}
	after.Left, after.Change = 1, after.Change+1
	return fmt.Sprintf("That would have put them down, but for this on their sheet, which is now used: “%s”. ", c.Says(what.Name)), nil
}

func (t *Table) heal(_ *turn, a hurtArgs) (string, error) {
	if f, ok := t.foe(a.Who); ok {
		return t.healFoe(f, a)
	}
	c, known, err := t.patient(a)
	if err != nil {
		return "", err
	}
	before := c.Points(t.state())
	if before.Left >= before.Of && !a.Extra {
		return "", seat.Refuse("%s isn't hurt.", c.Name)
	}
	gained, rolled := before.Of, (*dice.Result)(nil)
	if !strings.EqualFold(strings.TrimSpace(a.Dice), "all") {
		if gained, rolled, err = t.amount(a.Dice); err != nil {
			return "", err
		}
	}
	after := before.Gain(gained)
	if a.Extra {
		after = before.Lend(gained)
	}
	if after.Change == 0 {
		return "", seat.Refuse("%s has %d extra hit points already, and they don't add up.", c.Name, before.Extra)
	}
	return t.record(game.Event{Kind: game.Hurt, Actor: c.ID, Text: a.From, Roll: rolled, Points: &after, SeenBy: known},
		fmt.Sprintf("%s has %s. Narrate it, without the numbers.", c.Name, after))
}

// patient is whose hit points change, and who knows.
func (t *Table) patient(a hurtArgs) (campaign.Character, []string, error) {
	c, err := t.member(a.Who)
	if err != nil {
		if !t.Campaign.Answers(a.Who) {
			err = unset(t, a.Who)
		}
		return c, nil, err
	}
	if err := needs(a.From); err != nil {
		return c, nil, err
	}
	known, err := t.audienceOf(c.ID, a.To)
	if err != nil {
		return c, nil, err
	}
	return c, adding(c.ID, known), nil
}

func (t *Table) condition(_ *turn, a conditionArgs) (string, error) {
	ids, err := t.people([]string{a.Who})
	if err != nil {
		return "", err
	}
	id, name := ids[0], game.ConditionName(a.Name)
	if err := needs(name); err != nil {
		return "", err
	}
	if game.Bodily(name) {
		return "", seat.Refuse("The table keeps that by itself, from what they've had. Use eat_drink to say what that was.")
	}
	if a.Over {
		return t.cure(id, name)
	}
	notes, until := strings.TrimSpace(a.Notes), strings.TrimSpace(a.Until)
	switch {
	case notes == "" && means[name] == "":
		return "", seat.Refuse("Say in notes what being %s means for them.", name)
	case len([]rune(notes)) > maxNotes:
		return "", seat.Refuse("Keep the notes to a sentence or two.")
	case a.Turns < 0 || a.Turns > maxLasts:
		return "", seat.Refuse("It can last from 1 to %d turns. For longer, use until.", maxLasts)
	case a.Turns > 0 && until != "":
		return "", seat.Refuse("Use turns or until, but not both.")
	case a.Minutes < 0 || a.Minutes > 0 && (a.Turns > 0 || until != ""):
		return "", seat.Refuse("Use only one of turns, minutes and until.")
	}
	ends := 0
	if a.Minutes > 0 {
		now := t.state().Clock
		if now == 0 {
			return "", seat.Refuse("Nobody keeps the time in this scene. Use turns or until.")
		}
		ends = now + a.Minutes
		until = t.Campaign.Time.Say(ends)
	}
	known := []string{game.GM}
	if len(a.To) > 0 {
		if known, err = t.audienceOf(id, a.To); err != nil {
			return "", err
		}
	}
	others := slices.DeleteFunc(slices.Clone(known[1:]), func(other string) bool { return other == id })
	if !a.Unaware {
		others = with(id, others)
	}
	held := game.Condition{Name: name, Notes: notes, Turns: a.Turns, Until: until, Ends: ends}
	return t.record(game.Event{Kind: game.Afflict, Actor: id, Condition: &held, SeenBy: withGM(others)}, t.name(id)+" is "+name+lasts(held)+".")
}

// cure ends a condition, for everyone who knew of it.
func (t *Table) cure(id, name string) (string, error) {
	held := t.state().Bodies[id].Conditions
	i := slices.IndexFunc(held, func(h game.Held) bool { return h.Is(name) })
	if i < 0 {
		return "", seat.Refuse("%s isn't %s.", t.name(id), name)
	}
	return t.record(game.Event{Kind: game.Afflict, Actor: id, Condition: &game.Condition{Name: name}, Closed: true, SeenBy: held[i].KnownTo}, t.name(id)+" isn't "+name+" any more.")
}

// lapse ends whatever was to last until about now, once the clock has moved.
func (t *Table) lapse() error {
	s := t.state()
	for _, id := range slices.Concat(s.Present(), s.Outsiders()) {
		for _, h := range s.Bodies[id].Conditions {
			if h.Ends == 0 || h.Ends > s.Clock {
				continue
			}
			if _, err := t.cure(id, h.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// wearsOff counts one of somebody's turns against whatever they have for so
// many, and ends what has run out.
func (t *Table) wearsOff(id string) error {
	left := false
	for _, h := range t.state().Bodies[id].Conditions {
		if h.Turns == 1 {
			if _, err := t.cure(id, h.Name); err != nil {
				return err
			}
		}
		left = left || h.Turns > 1
	}
	if !left {
		return nil
	}
	_, err := t.write(game.Event{Kind: game.Tick, Actor: id, SeenBy: []string{game.GM}})
	return err
}

// ailing is what happens as a round begins to whoever can't take a turn in it.
// Someone dying holds on or slips, and time passes for the rest.
func (t *Table) ailing() error {
	s := t.state()
	for _, id := range slices.Concat(s.Present(), s.Outsiders()) {
		if s.Down(id) && !s.Bodies[id].Saves.Stable() {
			if err := t.saves(id, s.Bodies[id].Saves); err != nil {
				return err
			}
		}
		if s.Helpless(id) {
			if err := t.wearsOff(id); err != nil {
				return err
			}
		}
	}
	return nil
}

// saves rolls to see whether somebody dying holds on.
func (t *Table) saves(id string, so game.Saves) error {
	rolled, known := t.Roll.D20(0, dice.Normal), t.sees(id, false)
	if _, err := t.write(game.Event{Kind: game.Roll, Actor: id, Text: game.RollText("Death save", rolled), Roll: &rolled, Need: deathSave, SeenBy: known}); err != nil {
		return err
	}
	switch {
	case rolled.Total == 20:
		_, err := t.write(game.Event{Kind: game.Hurt, Actor: id, Text: "sheer will", Points: &game.Points{Change: 1, Left: 1, Of: t.state().Bodies[id].Points.Of}, SeenBy: known})
		return err
	case rolled.Total == 1:
		so.Failed += 2
	case rolled.Total < deathSave:
		so.Failed++
	default:
		so.Passed++
	}
	return t.fares(id, so)
}

func (t *Table) fares(id string, so game.Saves) error {
	_, err := t.write(game.Event{Kind: game.Dying, Actor: id, Saves: &so, SeenBy: t.sees(id, false)})
	return err
}

// hampered is why somebody has disadvantage on a check, if they do.
func (t *Table) hampered(id, check string) string {
	check = strings.ToLower(check)
	if !strings.Contains(check, " sav") {
		return t.weakened(id)
	}
	if strings.HasPrefix(check, "dex") && t.state().Has(id, game.Restrained) {
		return game.Restrained
	}
	return ""
}

// weakened is why somebody has disadvantage on whatever they try, attacks included,
// but not on saving throws.
func (t *Table) weakened(id string) string {
	s := t.state()
	for _, name := range []string{game.Poisoned, game.Frightened, game.Exhausted, game.Legless, game.Drunk, game.Famished, game.Parched} {
		if s.Has(id, name) {
			return name
		}
	}
	return ""
}

// able leaves out whoever can't take a turn.
func (t *Table) able(ids []string) []string {
	s := t.state()
	return slices.DeleteFunc(slices.Clone(ids), s.Helpless)
}
