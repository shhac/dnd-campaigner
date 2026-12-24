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
		Who  string   `json:"who"`
		Dice string   `json:"dice"`
		From string   `json:"from"`
		To   []string `json:"to"`
	}
	conditionArgs struct {
		Who     string   `json:"who"`
		Name    string   `json:"condition"`
		Notes   string   `json:"notes"`
		Turns   int      `json:"turns"`
		Until   string   `json:"until"`
		Unaware bool     `json:"unaware"`
		Over    bool     `json:"over"`
		To      []string `json:"to"`
	}
)

// means is what the table's own conditions do, for somebody who has one.
var means = map[string]string{
	game.Asleep:      "you take in nothing until you wake",
	game.Blinded:     "you can't see what anyone does",
	game.Deafened:    "you can't hear what anyone says",
	game.Exhausted:   "you have disadvantage on checks",
	game.Frightened:  "you have disadvantage on checks, and can't bring yourself to go nearer to what scares you",
	game.Paralysed:   "you can't move or speak",
	game.Petrified:   "you can't move or speak",
	game.Poisoned:    "you have disadvantage on checks",
	game.Restrained:  "you can't move from where you are, and have disadvantage on dexterity saves",
	game.Stunned:     "you can't do anything",
	game.Unconscious: "you take in nothing until you come round",
}

func (t *Table) healthTools() []seat.Tool {
	to := seat.List("to", "Who else can tell: names, or \"everyone\". Whoever it happens to always knows. If nobody else could, name only them.")
	return []seat.Tool{
		seat.NewTool("hurt", "Take hit points from a party member. The table rolls, counts, and says when they go down, so don't keep count yourself. Then narrate it.",
			seat.Object(seat.Text("who", "The party member."), seat.Text("dice", "How much: dice such as 1d6+2, or a number."), seat.Text("from", "What hurts them, in a few words they'd use themselves, such as \"the fall\"."), to),
			gmTool(t, t.hurt)),
		seat.NewTool("heal", "Give a party member hit points back, for a spell, a rest or good care. It brings round someone who is down.",
			seat.Object(seat.Text("who", "The party member."), seat.Text("dice", "How much: dice such as 1d8+3, a number, or \"all\"."), seat.Text("from", "What helps them, in a few words they'd use themselves."), to),
			gmTool(t, t.heal)),
		seat.NewTool("condition", "Give someone a condition, change one they have, or end it. It can be anything, good or bad: poisoned, blessed, or one of your own. The table acts by itself on "+strings.Join(slices.Sorted(maps.Keys(means)), ", ")+". For any other, you decide what it lets them do or stops them doing.",
			seat.Object(
				seat.Text("who", "Who has it, in the party or brought in with enter."),
				seat.Text("condition", "What it's called, in a word or two that follow \"they are\"."),
				seat.Maybe(seat.Text("notes", "What it means for them and what they could do with it, spoken to them as \"you\". Needed for any condition of your own.")),
				seat.Maybe(seat.Number("turns", "How many of their own turns it lasts. The table counts them and ends it.")),
				seat.Maybe(seat.Text("until", "Or what ends it, such as \"until dawn\". You end it, with over.")),
				seat.Maybe(seat.Flag("unaware", "true if they have it without knowing.")),
				seat.Maybe(seat.Flag("over", "true to end it.")),
				seat.Maybe(seat.List("to", "Who else can tell that they have it: names, or \"everyone\". Leave out if nobody else can."))),
			gmTool(t, t.condition)),
	}
}

// points is how many hit points one of the party has.
func (t *Table) points(c campaign.Character) game.Points {
	if p, known := t.state().Points[c.ID]; known {
		return p
	}
	return game.Points{Left: c.Sheet.Left, Of: c.Sheet.HitPoints}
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

func (t *Table) hurt(_ *turn, a hurtArgs) (string, error) {
	c, known, err := t.patient(a)
	if err != nil {
		return "", err
	}
	lost, rolled, err := t.amount(a.Dice)
	if err != nil {
		return "", err
	}
	before, s := t.points(c), t.state()
	left := max(0, before.Left-lost)
	if s.Past == game.Telling {
		left = max(1, left) // they live, or there'd be no story
	}
	after := game.Points{Change: left - before.Left, Left: left, Of: before.Of}
	if _, err := t.Log.Record(game.Event{Kind: game.Hurt, Actor: c.ID, Text: a.From, Roll: rolled, Points: &after, SeenBy: known}); err != nil {
		return "", err
	}
	switch {
	case before.Left == 0:
		saves := s.Saves[c.ID]
		if saves.Stable() {
			saves = game.Saves{}
		}
		saves.Failed++
		return c.Name + " was already down, so that's a failed death save.", t.fares(c.ID, saves)
	case left == 0:
		return c.Name + " has no hit points left and is out cold. They take in nothing and have no turns. The table rolls their death saves as each round begins, and heal brings them round. Narrate it.", nil
	}
	return fmt.Sprintf("%s loses %d and has %d of %d left. Narrate it, without the numbers.", c.Name, lost, left, before.Of), nil
}

func (t *Table) heal(_ *turn, a hurtArgs) (string, error) {
	c, known, err := t.patient(a)
	if err != nil {
		return "", err
	}
	before := t.points(c)
	if before.Left >= before.Of {
		return "", seat.Refuse("%s isn't hurt.", c.Name)
	}
	gained, rolled := before.Of, (*dice.Result)(nil)
	if !strings.EqualFold(strings.TrimSpace(a.Dice), "all") {
		if gained, rolled, err = t.amount(a.Dice); err != nil {
			return "", err
		}
	}
	left := min(before.Of, before.Left+gained)
	after := game.Points{Change: left - before.Left, Left: left, Of: before.Of}
	return t.record(game.Event{Kind: game.Hurt, Actor: c.ID, Text: a.From, Roll: rolled, Points: &after, SeenBy: known},
		fmt.Sprintf("%s has %d of %d. Narrate it, without the numbers.", c.Name, left, before.Of))
}

// patient is whose hit points change, and who knows.
func (t *Table) patient(a hurtArgs) (campaign.Character, []string, error) {
	c, err := t.member(a.Who)
	if err != nil {
		return c, nil, err
	}
	if err := needs(a.From); err != nil {
		return c, nil, err
	}
	known, err := t.audience(a.To)
	if err != nil {
		return c, nil, err
	}
	return c, withGM(with(c.ID, known[1:])), nil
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
	}
	known := []string{game.GM}
	if len(a.To) > 0 {
		if known, err = t.audience(a.To); err != nil {
			return "", err
		}
	}
	others := slices.DeleteFunc(slices.Clone(known[1:]), func(other string) bool { return other == id })
	if !a.Unaware {
		others = with(id, others)
	}
	held := game.Condition{Name: name, Notes: notes, Turns: a.Turns, Until: until}
	return t.record(game.Event{Kind: game.Afflict, Actor: id, Condition: &held, SeenBy: withGM(others)}, t.name(id)+" is "+name+lasts(held)+".")
}

// cure ends a condition, for everyone who knew of it.
func (t *Table) cure(id, name string) (string, error) {
	held := t.state().Conditions[id]
	i := slices.IndexFunc(held, func(h game.Held) bool { return h.Is(name) })
	if i < 0 {
		return "", seat.Refuse("%s isn't %s.", t.name(id), name)
	}
	return t.record(game.Event{Kind: game.Afflict, Actor: id, Condition: &game.Condition{Name: name}, Closed: true, SeenBy: held[i].KnownTo}, t.name(id)+" isn't "+name+" any more.")
}

// wearsOff counts one of somebody's turns against whatever they have for so
// many, and ends what has run out.
func (t *Table) wearsOff(id string) error {
	left := false
	for _, h := range t.state().Conditions[id] {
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
	_, err := t.Log.Record(game.Event{Kind: game.Tick, Actor: id, SeenBy: []string{game.GM}})
	return err
}

// ailing is what happens as a round begins to whoever can't take a turn in it.
// Someone dying holds on or slips, and time passes for the rest.
func (t *Table) ailing() error {
	s := t.state()
	for _, id := range slices.Concat(s.Present(), slices.Sorted(maps.Keys(s.Cast))) {
		if s.Down(id) && !s.Saves[id].Stable() {
			if err := t.saves(id, s.Saves[id]); err != nil {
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
	if _, err := t.Log.Record(game.Event{Kind: game.Roll, Actor: id, Text: game.RollText("Death save", rolled), Roll: &rolled, SeenBy: known}); err != nil {
		return err
	}
	switch {
	case rolled.Total == 20:
		_, err := t.Log.Record(game.Event{Kind: game.Hurt, Actor: id, Text: "sheer will", Points: &game.Points{Change: 1, Left: 1, Of: t.state().Points[id].Of}, SeenBy: known})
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
	_, err := t.Log.Record(game.Event{Kind: game.Dying, Actor: id, Saves: &so, SeenBy: t.sees(id, false)})
	return err
}

// hampered is why somebody has disadvantage on a check, if they do.
func (t *Table) hampered(id, check string) string {
	s, save := t.state(), strings.Contains(strings.ToLower(check), "sav")
	for _, name := range []string{game.Poisoned, game.Frightened, game.Exhausted} {
		if !save && s.Has(id, name) {
			return name
		}
	}
	if save && strings.HasPrefix(strings.ToLower(check), "dex") && s.Has(id, game.Restrained) {
		return game.Restrained
	}
	return ""
}

// able leaves out whoever can't take a turn.
func (t *Table) able(ids []string) []string {
	s := t.state()
	return slices.DeleteFunc(slices.Clone(ids), s.Helpless)
}

// ---- in words ----

// health tells somebody how they are, as their turn comes, if it's worth saying.
func (t *Table) health(id string) string {
	s := t.state()
	var lines []string
	if p, known := s.Points[id]; known && p.Left < p.Of {
		lines = append(lines, fmt.Sprintf("You have %d of %d hit points left.", p.Left, p.Of))
	}
	aware := slices.DeleteFunc(slices.Clone(s.Conditions[id]), func(h game.Held) bool { return !slices.Contains(h.KnownTo, id) })
	for _, h := range aware {
		lines = append(lines, "You're "+described(h.Condition)+".")
	}
	if len(aware) > 0 {
		lines = append(lines, "If any of that gives you an idea, try it, and the Game Master says whether it can be done.")
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n\n"
}

func described(c game.Condition) string {
	text := c.Name + lasts(c)
	if notes := strings.TrimRight(strings.TrimSpace(c.Notes), "."); notes != "" {
		return text + ": " + notes
	}
	if means[c.Name] != "" {
		return text + ": " + means[c.Name]
	}
	return text
}

func lasts(c game.Condition) string {
	switch {
	case c.Until != "":
		return ", until " + strings.TrimPrefix(strings.TrimSuffix(c.Until, "."), "until ")
	case c.Turns == 1:
		return ", for 1 more turn"
	case c.Turns > 1:
		return fmt.Sprintf(", for %d more turns", c.Turns)
	}
	return ""
}

// ailments is what the GM should bear in mind about how people are.
func (t *Table) ailments(s game.State) []string {
	var lines []string
	for _, id := range slices.Concat(s.Present(), slices.Sorted(maps.Keys(s.Cast))) {
		var how []string
		if p, known := s.Points[id]; known && p.Left < p.Of {
			how = append(how, fmt.Sprintf("%d of %d hit points", p.Left, p.Of))
		}
		if s.Down(id) {
			how = append(how, "out cold, "+faring(s.Saves[id]))
		}
		for _, h := range s.Conditions[id] {
			text := described(h.Condition)
			if !slices.Contains(h.KnownTo, id) {
				text += " (they don't know)"
			}
			how = append(how, text)
		}
		if len(how) > 0 {
			lines = append(lines, "How "+t.name(id)+" is: "+strings.Join(how, "; ")+".")
		}
	}
	if len(s.Dead) > 0 {
		lines = append(lines, "Dead: "+strings.Join(t.names(s.Dead), ", ")+". Only arrive can bring them back, if the story ever does.")
	}
	return lines
}

func faring(so game.Saves) string {
	if so.Stable() {
		return "but out of danger"
	}
	return fmt.Sprintf("dying, with %d of 3 death saves passed and %d of 3 failed", so.Passed, so.Failed)
}

// tellHurt puts a change of hit points into words. Only whoever it happened to and
// the GM are told the numbers.
func (t *Table) tellHurt(to, who string, e game.Event) string {
	p, are := e.Points, "is"
	if who == "You" {
		are = "are"
	}
	if !(game.Eyes{As: to}).Counts(e.Actor) {
		if p.Left == 0 {
			return fmt.Sprintf("[%s goes down: %s]", who, e.Text)
		}
		if p.Change > 0 {
			return fmt.Sprintf("[%s is doing better: %s]", who, e.Text)
		}
		return fmt.Sprintf("[%s is hurt: %s]", who, e.Text)
	}
	if p.Left == 0 {
		return fmt.Sprintf("[%s %s down, with no hit points left: %s]", who, are, e.Text)
	}
	what := fmt.Sprintf("%d hit points gone", -p.Change)
	if p.Change > 0 {
		what = fmt.Sprintf("%d hit points back", p.Change)
	}
	return fmt.Sprintf("[%s: %s, from %s. %d of %d left.]", who, what, e.Text, p.Left, p.Of)
}

func (t *Table) tellCondition(to, who string, e game.Event) string {
	are, c := "is", *e.Condition
	if who == "You" {
		are = "are"
	}
	if e.Closed {
		return fmt.Sprintf("[%s %s no longer %s]", who, are, c.Name)
	}
	if !(game.Eyes{As: to}).Means(e.Actor) {
		return fmt.Sprintf("[%s %s %s]", who, are, c.Name)
	}
	return fmt.Sprintf("[%s %s %s]", who, are, described(c))
}

func tellDying(who string, so game.Saves) string {
	are := "is"
	if who == "You" {
		are = "are"
	}
	switch {
	case so.Dead():
		return "[" + who + " died]"
	case so.Stable():
		return fmt.Sprintf("[%s %s out of danger, but still out cold]", who, are)
	}
	return fmt.Sprintf("[%s %s dying]", who, are)
}
