package table

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file keeps count of what people eat and drink. A model with a table in
// front of it puts food in every line, and nobody was ever full.

const (
	// feastWindow is how many of the last things said or done are looked over for
	// food, and feastMost how many can have any before it's all the scene is about.
	// In games that weren't stuck on it, there were never more than that.
	feastWindow = 12
	feastMost   = 4
	// maxHelpings is how much of something people can be given at once.
	maxHelpings = 6
	// ordinaryHead is how many strong drinks somebody without a sheet can take
	// before they feel it.
	ordinaryHead = 2
)

var (
	food = regexp.MustCompile(`(?i)\b(eat(s|ing|en)?|ate|drink(s|ing)?|drank|sip(s|ped)?|soup|broth|stew|porridge|toast|bread|loaf|crusts?|cheese|bacon|tea|ale|beer|gin|rum|brandy|wine|whisky|cider|mead|mugs?|cups?|bowls?|spoons?|ladles?|supper|breakfast|dinner|lunch|kettle|teapot|buns?|cakes?|pies?|biscuits?|potato(es)?)\b`)
	// swallows is somebody having something themselves, in the words of an action.
	swallows = regexp.MustCompile(`(?i)\b(eats|drinks|sips|swallows|chews|gulps|drains|munches|nibbles|bites (into|off)|(takes|has) (a|another) (bite|sip|mouthful|swallow|swig|gulp|drink)|finishes (the|his|her|their) (\w+ )?(soup|bread|tea|ale|beer|wine|bowl|mug|cup|glass|supper|dinner|breakfast|porridge|drink))\b`)
	liquor   = regexp.MustCompile(`(?i)\b(ale|beer|gin|rum|brandy|wine|whisky|whiskey|cider|mead|spirits|liquor|grog|sherry|port)\b`)
	liquid   = regexp.MustCompile(`(?i)\b(drinks|sips|gulps|drains|sip|swig|swallow|gulp|drink|tea|water|milk|coffee|cup|mug|glass)\b`)
	whole    = regexp.MustCompile(`(?i)\b(all of it|the lot|every (bit|scrap|drop)|finishes|supper|dinner|breakfast|a meal|bowlful)\b`)
	soupy    = regexp.MustCompile(`(?i)\b(soup|broth|stew|porridge)\b`)
)

type eatArgs struct {
	Who   []string `json:"who"`
	What  string   `json:"what"`
	Times int      `json:"times"`
}

func havingField() seat.Field {
	return seat.Maybe(seat.OneOf("having", "Only if they eat or drink something as they do it: how much. \"strong drink\" is one of anything with alcohol in it. The table keeps count, and says when they've had enough.", game.Fare...))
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
		how, err := t.digest(id)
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

// digest gives somebody whatever condition what they've had leaves them in, and
// takes away what has worn off. It returns what's new, in words for the GM.
func (t *Table) digest(id string) (string, error) {
	if err := t.countIn([]string{id}); err != nil {
		return "", err
	}
	s := t.state()
	n, counted := s.Needs[id]
	if !counted {
		return "", nil
	}
	now, said := n.Ails(s.Clock, t.head(id)), ""
	if game.Outside(id) { // the GM knows whether a stranger has had their dinner
		now = slices.DeleteFunc(now, func(name string) bool { return !merry(name) })
	}
	for _, h := range s.Bodies[id].Conditions {
		if h.Kept && !slices.Contains(now, h.Name) {
			if _, err := t.cure(id, h.Name); err != nil {
				return "", err
			}
			said += " " + t.name(id) + " isn't " + h.Name + " any more."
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
		said += " " + t.name(id) + " is " + name + "."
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

// having is what somebody has as they do something. An AI is asked, and stopped
// once in a turn when it's more than anybody would want, or it would never put
// the cup down. A person isn't: what they have is made out from their words. Either
// can have too much, and feel it.
func (t *Table) having(now *turn, id string, a actArgs) (string, error) {
	s := t.state()
	if s.Clock == 0 {
		return "", nil
	}
	if t.played.seated[id] {
		return madeOut(a.Text), nil
	}
	if a.Having == "" {
		if swallows.MatchString(a.Text) && now.once("eating without saying what") {
			return "", seat.Refuse("If they eat or drink something there, say what in having. If they don't, send it again just as it was.")
		}
		return "", nil
	}
	if enough := t.enough(s, id, a.Having); enough != "" && now.once(enough) {
		return "", seat.Refuse("%s Do something else, and leave it where it is. If you'd have it all the same, do this again just as it was, and you'll feel it.", enough)
	}
	return a.Having, nil
}

// enough is why somebody wouldn't want any more of something, if they wouldn't.
func (t *Table) enough(s game.State, id, what string) string {
	n := s.Needs[id]
	switch {
	case (what == game.Bite || what == game.Meal) && n.Full(s.Clock):
		return "You've eaten, and you're full."
	case what == game.Drink && n.Quenched(s.Clock):
		return "You've had a drink, and don't want another yet."
	case what == game.Strong && n.Drinks(s.Clock) > 3*t.head(id):
		return "You could hardly keep another one down."
	}
	return ""
}

// madeOut is what somebody had, going by the words for it.
func madeOut(text string) string {
	switch {
	case !swallows.MatchString(text):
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

// feasting is how many of the last things that somebody saw or heard were about
// food, if it's too many. The GM sees them all.
func (t *Table) feasting(id string) (n int, tooMany bool) {
	seen := 0
	for _, e := range slices.Backward(t.Log.Events()) {
		if !e.Witnessed(id) || !e.Played() {
			continue
		}
		if food.MatchString(e.Text) {
			n++
		}
		if seen++; seen == feastWindow {
			break
		}
	}
	return n, n > feastMost
}

// changeOfSubject stops an AI, once in a turn, from putting food in yet another
// line. Something that turns on it goes through the second time.
func (t *Table) changeOfSubject(now *turn, id, text string) error {
	if t.played.seated[id] || !food.MatchString(text) || t.craves(id) {
		return nil
	}
	n, tooMany := t.feasting(id)
	if !tooMany || !now.once("food again") {
		return nil
	}
	return seat.Refuse("Food and drink were in %d of the last %d things said and done here, and there's nothing new left in them. Leave them out: use something else that's there, or nothing. If this really turns on it, send it again just as it was.", n, feastWindow)
}

// craves is whether somebody is hungry or thirsty, and has reason to talk of food.
func (t *Table) craves(id string) bool {
	return slices.ContainsFunc(t.state().Bodies[id].Conditions, func(h game.Held) bool {
		return slices.Contains([]string{game.Hungry, game.Famished, game.Thirsty, game.Parched}, h.Name)
	})
}

// plainFare tells somebody so before they start.
func (t *Table) plainFare(id string) string {
	if t.craves(id) {
		return ""
	}
	if n, tooMany := t.feasting(id); tooMany {
		return fmt.Sprintf("Food and drink were in %d of the last %d things said and done here. Leave them alone now, unless something turns on them.\n\n", n, feastWindow)
	}
	return ""
}

func (t *Table) feastLines() []string {
	if said := strings.TrimSpace(t.plainFare(game.GM)); said != "" {
		return []string{said + " Don't put them in what you ask people, either."}
	}
	return nil
}
