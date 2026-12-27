package table

import (
	"regexp"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps count of what people eat and drink. A model with a table in
// front of it goes on eating for ever, unless it hears that it's full.

const (
	// maxHelpings is how much of something people can be given at once.
	maxHelpings = 6
	// ordinaryHead is how many strong drinks somebody without a sheet can take
	// before they feel it.
	ordinaryHead = 2
)

var (
	// swallows is somebody having something themselves, in the words of an action.
	swallows = regexp.MustCompile(`(?i)\b(eats|drinks|sips|swallows|chews|gulps|drains|munches|nibbles|bites (into|off)|(takes|has) (a|another) (bite|sip|mouthful|swallow|swig|gulp|drink)|finishes (the|his|her|their) (\w+ )?(soup|bread|tea|ale|beer|wine|bowl|mug|cup|glass|supper|dinner|breakfast|porridge|drink))\b`)
	// swallowed is somebody swallowing something that may not be food, such as their
	// pride, and fare is what makes it so.
	swallowed = regexp.MustCompile(`(?i)\b(swallows?|chews|gulps?|drains)\b`)
	surely    = regexp.MustCompile(`(?i)\b(eats|drinks|sips?|munches|nibbles|bite|mouthful|swig|drink|finishes)\b`)
	fare      = regexp.MustCompile(`(?i)\b(soup|broth|stew|porridge|toast|bread|loaf|crusts?|cheese|bacon|meat|fish|eggs?|apples?|fruit|tea|coffee|water|milk|ale|beer|gin|rum|brandy|wine|whisk(e)?y|cider|mead|mugs?|cups?|glass|tankard|bowls?|buns?|cakes?|pies?|biscuits?|potato(es)?|drink|food|supper|breakfast|dinner|lunch)\b`)
	liquor    = regexp.MustCompile(`(?i)\b(ale|beer|gin|rum|brandy|wine|whisky|whiskey|cider|mead|spirits|liquor|grog|sherry|port)\b`)
	liquid    = regexp.MustCompile(`(?i)\b(drinks|sips|gulps|drains|sip|swig|swallow|gulp|drink|tea|water|milk|coffee|cup|mug|glass)\b`)
	whole     = regexp.MustCompile(`(?i)\b(all of it|the lot|every (bit|scrap|drop)|finishes|supper|dinner|breakfast|a meal|bowlful)\b`)
	soupy     = regexp.MustCompile(`(?i)\b(soup|broth|stew|porridge)\b`)
)

type eatArgs struct {
	Who   []string `json:"who"`
	What  string   `json:"what"`
	Times int      `json:"times"`
}

func havingField() seat.Field {
	return seat.Maybe(seat.OneOf("having", "Only if they eat or drink something as they do it: how much. \"strong drink\" is one of anything with alcohol in it. The table keeps count, and says how it leaves them.", game.Fare...))
}

func (t *Table) eatTool() seat.Tool {
	return seat.NewTool("eat_drink", "Count what people eat or drink when you have them do it, as when the party sits down to a meal or time goes by with one in it. The table says when they're hungry, thirsty or drunk, and when it wears off, so don't use condition for that. What they have on their own turns is counted already.",
		seat.Object(
			seat.List("who", "Who has it."),
			seat.OneOf("what", "What each of them has. \"strong drink\" is one of anything with alcohol in it.", game.Fare...),
			seat.Maybe(seat.Number("times", "How many each, if it's more than one."))),
		gmTool(t, t.feed))
}

func (t *Table) feed(_ *turn, a eatArgs) (string, error) {
	ids, err := t.people(a.Who)
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		return "", seat.Refuse("Say who has it.")
	}
	if t.state().Clock == 0 {
		return "", movesByItself
	}
	if a.Times < 0 || a.Times > maxHelpings {
		return "", seat.Refuse("That's too much at once. Let some time pass first.")
	}
	if err := t.countIn(ids); err != nil {
		return "", err
	}
	for range max(1, a.Times) {
		if _, err := t.write(game.Event{Kind: game.Ate, Actor: game.GM, Who: ids, Had: a.What, SeenBy: []string{game.GM}}); err != nil {
			return "", err
		}
	}
	answer := "Counted."
	for _, id := range ids {
		how, err := t.fed(id, t.name(id), a.What)
		if err != nil {
			return "", err
		}
		answer += how
	}
	return answer, nil
}

// countIn starts the count for anybody it hasn't been kept for.
func (t *Table) countIn(ids []string) error {
	s := t.state()
	fresh := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { _, counted := s.Needs[id]; return counted })
	if len(fresh) == 0 || s.Clock == 0 {
		return nil
	}
	_, err := t.write(game.Event{Kind: game.Ate, Actor: game.GM, Who: fresh, Had: game.Settled, SeenBy: []string{game.GM}})
	return err
}

// fed is all that what somebody has just had does to them, in words that call them
// who. Whatever has come of it already is told first.
func (t *Table) fed(id, who, had string) (string, error) {
	feels := t.sated(id, who, had)
	how, err := t.digest(id, who)
	return feels + how, err
}

// digest gives somebody whatever condition what they've had leaves them in, and
// takes away what has worn off. It returns what's new, in words that call them who.
func (t *Table) digest(id, who string) (string, error) {
	if err := t.countIn([]string{id}); err != nil {
		return "", err
	}
	s := t.state()
	n, counted := s.Needs[id]
	if !counted {
		return "", nil
	}
	now, said := n.Ails(s.Clock, t.head(id)), ""
	if game.Outside(id) { // the GM knows whether a stranger has had their dinner before this
		now = slices.DeleteFunc(now, func(name string) bool { return !merry(name) && name != game.Overfull })
	}
	for _, h := range s.Bodies[id].Conditions {
		if h.Kept && !slices.Contains(now, h.Name) {
			if _, err := t.cure(id, h.Name); err != nil {
				return "", err
			}
			said += " " + be(who) + "n't " + h.Name + " any more."
		}
	}
	for _, name := range now {
		if s.Has(id, name) {
			continue
		}
		known := []string{game.GM, id}
		if merry(name) {
			known = adding(id, t.sees(id, false))
		}
		held := game.Condition{Name: name, Notes: means[name], Until: ends[name], Kept: true}
		if _, err := t.write(game.Event{Kind: game.Afflict, Actor: id, Condition: &held, SeenBy: known}); err != nil {
			return "", err
		}
		said += " " + be(who) + " " + name + "."
	}
	return said, nil
}

// merry is whether a condition comes of drink, which anybody can see.
func merry(name string) bool {
	return slices.Contains([]string{game.Tipsy, game.Drunk, game.Legless}, name)
}

// ends is what does away with each of the conditions that come of eating and
// drinking, or not.
var ends = map[string]string{
	game.Hungry: "you've eaten", game.Famished: "you've eaten",
	game.Overfull: "it settles",
	game.Thirsty:  "you've had a drink", game.Parched: "you've had a drink",
	game.Tipsy: "it wears off", game.Drunk: "it wears off", game.Legless: "it wears off",
}

// head is how many strong drinks somebody can take before they feel it.
func (t *Table) head(id string) int {
	c, ok := t.Campaign.Character(id)
	if !ok {
		return ordinaryHead
	}
	return max(1, ordinaryHead+c.Sheet.Abilities["CON"]/2)
}

// having is what somebody has as they do something: what an AI says or, if it says
// nothing and for a person, what can be made out from the words. Nobody is stopped.
// They're told how it leaves them, and feel it if it's too much.
func (t *Table) having(id string, a actArgs) string {
	switch {
	case t.state().Clock == 0:
		return ""
	case a.Having == "" || t.played.seated[id]:
		return madeOut(a.Text)
	}
	return a.Having
}

// sated is how what somebody has just had leaves them, if it leaves them wanting no
// more. Digest says the rest.
func (t *Table) sated(id, who, had string) string {
	s := t.state()
	n := s.Needs[id]
	switch {
	case had == game.Strong && n.Drinks(s.Clock) > 3*t.head(id):
		return " " + be(who) + " barely able to keep that down."
	case had == game.Drink && n.Quenched(s.Clock):
		return " " + be(who) + " not thirsty any more."
	case had != game.Bite && had != game.Meal:
		return ""
	case s.Has(id, game.Overfull):
		return " " + be(who) + " overfull already, and that made it worse."
	case n.Full(s.Clock) && !slices.Contains(n.Ails(s.Clock, t.head(id)), game.Overfull):
		return " " + be(who) + " full."
	}
	return ""
}

// madeOut is what somebody had, going by the words for it.
func madeOut(text string) string {
	switch {
	case !swallows.MatchString(text), swallowed.MatchString(text) && !surely.MatchString(text) && !fare.MatchString(text):
		return ""
	case liquor.MatchString(text):
		return game.Strong
	case liquid.MatchString(text) && !soupy.MatchString(text):
		return game.Drink
	case whole.MatchString(text):
		return game.Meal
	}
	return game.Bite
}
