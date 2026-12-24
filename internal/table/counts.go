package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps count of what people use up, such as spell slots, of what
// builds up in them, such as heat, and of what a rest does about either.

type (
	useArgs struct {
		What    string `json:"what"`
		HowMany int    `json:"how_many"`
	}
	tallyArgs struct {
		Who    string `json:"who"`
		What   string `json:"what"`
		Change int    `json:"change"`
	}
	restArgs struct {
		Who  []string `json:"who"`
		Long bool     `json:"long"`
	}
)

func (t *Table) countingTools() []seat.Tool {
	return []seat.Tool{
		seat.NewTool("rest", "Give party members a rest: an hour, or 8 hours' sleep if long. The table gives back what it restores, such as hit points and spell slots, and tells you. Use it instead of heal, tally or condition. Narrate how the time goes.",
			seat.Object(seat.List("who", "Everyone who rests at the same time."), seat.Maybe(seat.Flag("long", "true for a night's sleep, or as good as one."))),
			gmTool(t, t.rest)),
		seat.NewTool("tally", "Change something on a party member's What Runs Out or What Builds Up, when it changes without them saying so: a slot spent on a reaction or a smite, a slot recovered, heat lost to cold water. Whatever they say they use in try or act is counted already.",
			seat.Object(seat.Text("who", "The party member."), seat.Text("what", "Its name on their sheet."), seat.Number("change", "-1 for one used, 1 for one got back. For what builds up, 2 makes it 2 higher.")),
			gmTool(t, t.tally)),
	}
}

// usingField lets somebody say what a deed uses up, if they have anything that
// can be.
func usingField(uses []string) []seat.Field {
	if len(uses) == 0 {
		return nil
	}
	return []seat.Field{seat.Maybe(seat.Each("using", "What this uses up, from What Runs Out on your sheet. A spell of 1st level or higher uses a slot. Leave out if it uses nothing.",
		seat.OneOf("what", "Which.", uses...), seat.Maybe(seat.Number("how_many", "Leave out for one."))))}
}

// spends works out what a character is left with after using things up, or says
// why they can't.
func (t *Table) spends(id string, using []useArgs) ([]game.Count, error) {
	if len(using) == 0 {
		return nil, nil
	}
	c, _ := t.Campaign.Character(id)
	counts := ledger{character: c, state: t.state()}
	for _, u := range using {
		what, ok := c.Sheet.Find(u.What)
		if !ok || !what.Usable() {
			return nil, seat.Refuse("You have no %s to use. You can use: %s.", u.What, strings.Join(c.Sheet.Uses(), ", "))
		}
		many := max(1, u.HowMany)
		if now := counts.of(what).Now; now < many {
			return nil, seat.Refuse("%s", tooFew(what, now))
		}
		counts.change(what, -many)
	}
	return counts.changed, nil
}

func tooFew(what campaign.Counted, now int) string {
	says := fmt.Sprintf("You have only %d left of %s.", now, what.Name)
	if now == 0 {
		says = fmt.Sprintf("You have none left of %s.", what.Name)
	}
	switch what.Back {
	case campaign.Short:
		return says + " It takes a rest to get that back. Do something else."
	case campaign.Long:
		return says + " It takes a night's sleep to get that back. Do something else."
	}
	return says + " Do something else."
}

// ledger is several changes to what one character counts, made at once.
type ledger struct {
	character campaign.Character
	state     game.State
	changed   []game.Count
}

func (l *ledger) of(what campaign.Counted) game.Count {
	if i := l.find(what); i >= 0 {
		return l.changed[i]
	}
	return l.character.Count(l.state, what)
}

func (l *ledger) find(what campaign.Counted) int {
	return slices.IndexFunc(l.changed, func(c game.Count) bool { return c.Name == what.Name })
}

// change adds to a count, and to whatever builds up with it when it is a spell
// slot that is spent.
func (l *ledger) change(what campaign.Counted, by int) {
	now := l.of(what)
	now.Now += by
	now.Change += by
	if i := l.find(what); i >= 0 {
		l.changed[i] = now
	} else {
		l.changed = append(l.changed, now)
	}
	if what.Slot == 0 || by > 0 {
		return
	}
	for _, other := range l.character.Sheet.Counts {
		if other.WithSlots {
			l.change(other, -by*what.Slot)
		}
	}
}

func (t *Table) tally(_ *turn, a tallyArgs) (string, error) {
	c, err := t.member(a.Who)
	if err != nil {
		return "", err
	}
	what, ok := c.Sheet.Find(a.What)
	if !ok {
		return "", seat.Refuse("%s doesn't count that. They count: %s.", c.Name, strings.Join(countedBy(c), ", "))
	}
	if a.Change == 0 {
		return "", seat.Refuse("Say how much it changes by.")
	}
	counts := ledger{character: c, state: t.state()}
	now := counts.of(what)
	switch after := now.Now + a.Change; {
	case after < 0:
		return "", seat.Refuse("%s has only %d of %s.", c.Name, now.Now, what.Name)
	case !what.Rises && after > now.Of:
		return "", seat.Refuse("%s has %d of %d %s, so they can't have that many back.", c.Name, now.Now, now.Of, what.Name)
	}
	counts.change(what, a.Change)
	return t.counted(c.ID, counts.changed)
}

func countedBy(c campaign.Character) []string {
	var all []string
	for _, what := range c.Sheet.Counts {
		all = append(all, what.Name)
	}
	return all
}

// counted records changes to what somebody counts, which only they and the GM know.
func (t *Table) counted(id string, changes []game.Count) (string, error) {
	if len(changes) == 0 {
		return "", nil
	}
	return t.record(game.Event{Kind: game.Tally, Actor: id, Counts: changes, SeenBy: []string{game.GM, id}}, t.name(id)+": "+changing(changes)+".")
}

func (t *Table) rest(_ *turn, a restArgs) (string, error) {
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
	known := slices.Clone(ids)
	for _, id := range ids {
		for _, other := range perceiving(s, s.Beside(id), id, game.Blinded) {
			if !slices.Contains(known, other) {
				known = append(known, other)
			}
		}
	}
	if _, err := t.Log.Record(t.taking(game.Event{Kind: game.Rest, Actor: game.GM, Who: ids, Long: a.Long, SeenBy: withGM(known)}, takes)); err != nil {
		return "", err
	}
	lines := []string{"Rested." + t.passed(s.Clock)}
	for _, id := range ids {
		how, err := t.rested(id, a.Long)
		if err != nil {
			return "", err
		}
		lines = append(lines, how)
	}
	return strings.Join(lines, "\n"), nil
}

// rested is what a rest does for one character, in words for the GM.
func (t *Table) rested(id string, long bool) (string, error) {
	for _, h := range t.state().Bodies[id].Conditions {
		if h.Turns > 0 || h.Is(game.Asleep) || (long && h.Is(game.Exhausted)) {
			if _, err := t.cure(id, h.Name); err != nil {
				return "", err
			}
		}
	}
	mended, err := t.mends(id, long)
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
func (t *Table) mends(id string, long bool) (int, error) {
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
		if _, err := t.counted(id, counts.changed); err != nil {
			return 0, err
		}
	}
	mended := left - before.Left
	if mended == 0 {
		return 0, nil
	}
	after := game.Points{Change: mended, Left: left, Of: before.Of}
	_, err := t.Log.Record(game.Event{Kind: game.Hurt, Actor: id, Text: "a rest", Points: &after, SeenBy: []string{game.GM, id}})
	return mended, err
}

// changing says what has been used, got back or built up.
func changing(changes []game.Count) string {
	parts := make([]string, 0, len(changes))
	for _, c := range changes {
		switch {
		case c.Rises() && c.Change > 0:
			parts = append(parts, fmt.Sprintf("%s goes up to %d", c.Name, c.Now))
		case c.Rises():
			parts = append(parts, fmt.Sprintf("%s falls to %d", c.Name, c.Now))
		default:
			parts = append(parts, left(c))
		}
	}
	return strings.Join(parts, "; ")
}

// remaining is what somebody is short of, or has built up, if anything.
func (t *Table) remaining(s game.State, id string) string {
	c, ok := t.Campaign.Character(id)
	if !ok {
		return ""
	}
	var short []string
	for _, what := range c.Sheet.Counts {
		now := c.Count(s, what)
		switch {
		case now.Untouched():
		case now.Rises():
			short = append(short, fmt.Sprintf("%s at %d", now.Name, now.Now))
		default:
			short = append(short, left(now))
		}
	}
	return strings.Join(short, "; ")
}

func left(c game.Count) string { return fmt.Sprintf("%s, %d of %d left", c.Name, c.Now, c.Of) }

// used tells somebody what they have left, as their turn comes, if they've used
// anything.
func (t *Table) used(id string) string {
	what := t.remaining(t.state(), id)
	if what == "" {
		return ""
	}
	return "What you've used, or that has built up: " + what + ".\n\n"
}

// shortages is what the GM should bear in mind about what people have left.
func (t *Table) shortages(s game.State) []string {
	var lines []string
	for _, id := range s.Present() {
		if what := t.remaining(s, id); what != "" {
			lines = append(lines, "What "+t.name(id)+" has: "+what+".")
		}
	}
	return lines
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
