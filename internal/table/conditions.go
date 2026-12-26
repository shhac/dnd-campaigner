package table

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has whatever has hold of somebody, or is a help to them: what it does,
// how long it lasts and who can tell.

const (
	maxNotes = 300
	maxLasts = 100
)

type conditionArgs struct {
	Who     string   `json:"who"`
	Name    string   `json:"condition"`
	Notes   string   `json:"notes"`
	Skills  []string `json:"skills"`
	Turns   int      `json:"turns"`
	Minutes int      `json:"minutes"`
	Until   string   `json:"until"`
	Unaware bool     `json:"unaware"`
	Over    bool     `json:"over"`
	To      []string `json:"to"`
}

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
	game.Hungry:      "you've gone long enough without a meal to notice",
	game.Famished:    "you've had nothing to eat for a day, and have disadvantage on checks",
	game.Overfull:    "you've eaten more than you've room for, and don't want to move fast or smell food",
	game.Thirsty:     "your mouth's dry",
	game.Parched:     "you've had nothing to drink for a day, and have disadvantage on checks",
	game.Tipsy:       "you're warm, louder than you mean to be and surer of yourself than you should be",
	game.Drunk:       "you say more than you mean to, your feet aren't quite where you left them, and you have disadvantage on checks",
	game.Legless:     "you can hardly stand or string words together, and you have disadvantage on checks",
}

func (t *Table) conditionTool() seat.Tool {
	return seat.NewTool("condition", "Give someone a condition, change one they have, or end it. It can be anything, good or bad: poisoned, blessed, or one of your own. The table acts by itself on "+strings.Join(slices.Sorted(maps.Keys(means)), ", ")+". For any other, you decide what it lets them do or stops them doing.",
		seat.Object(
			seat.Text("who", "Who has it, in the party or brought in with enter."),
			seat.Text("condition", "What it's called, in a word or two that follow \"they are\"."),
			seat.Maybe(seat.Brief("notes", maxNotes, "What it means for them and what they could do with it, spoken to them as \"you\". Needed for any condition of your own.")),
			seat.Maybe(seat.List("skills", "Skills that they're proficient in while it lasts, such as insight, when something of theirs gives them one for a while. The table counts it when they roll.")),
			seat.Maybe(seat.Number("turns", "How many of their own turns it lasts. The table counts them and ends it.")),
			seat.Maybe(seat.Number("minutes", "Or how many minutes it lasts, such as 60 for an hour. The table ends it when the clock gets there.")),
			seat.Maybe(seat.Text("until", "Or what ends it, such as \"until dawn\". You end it, with over.")),
			seat.Maybe(seat.Flag("unaware", "true if they have it without knowing.")),
			seat.Maybe(seat.Flag("over", "true to end it.")),
			seat.Maybe(seat.List("to", "Who else can tell that they have it: names, or \"everyone\". Leave out if nobody else can."))),
		gmTool(t, t.condition))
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
	case tooLong(notes, maxNotes):
		return "", seat.Refuse("Keep the notes to a sentence or two.")
	case a.Turns < 0 || a.Turns > maxLasts:
		return "", seat.Refuse("It can last from 1 to %d turns. For longer, use until.", maxLasts)
	case a.Turns > 0 && until != "":
		return "", seat.Refuse("Use turns or until, but not both.")
	case a.Minutes < 0 || a.Minutes > 0 && (a.Turns > 0 || until != ""):
		return "", seat.Refuse("Use only one of turns, minutes and until.")
	}
	skills, err := gained(a.Skills)
	if err != nil {
		return "", err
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
	held := game.Condition{Name: name, Notes: notes, Turns: a.Turns, Until: until, Ends: ends, Skills: skills}
	return t.record(game.Event{Kind: game.Afflict, Actor: id, Condition: &held, SeenBy: withGM(others)}, t.name(id)+" is "+name+lasts(held)+".")
}

// gained is the skills that a condition gives somebody, by the names that sheets use.
func gained(skills []string) ([]string, error) {
	var all []string
	for _, s := range skills {
		name := strings.ToLower(strings.TrimSpace(s))
		if !slices.Contains(campaign.SkillNames(), name) {
			return nil, seat.Refuse("%q isn't a skill. Use any of %s.", s, strings.Join(campaign.SkillNames(), ", "))
		}
		all = append(all, name)
	}
	return all, nil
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
	for _, id := range s.InPlay() {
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

func described(c game.Condition) string {
	text := c.Name + lasts(c)
	if len(c.Skills) > 0 {
		text += ", and proficient in " + strings.Join(c.Skills, " and ") + " while you are"
	}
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

func (t *Table) tellCondition(to, who string, e game.Event) string {
	c := *e.Condition
	if e.Closed {
		return "[" + be(who) + " no longer " + c.Name + "]"
	}
	if !(game.Eyes{As: to}).Means(e.Actor) {
		return "[" + be(who) + " " + c.Name + "]"
	}
	return "[" + be(who) + " " + described(c) + "]"
}
