// Package tutor has a model say what somebody's class makes of their next level.
// The rules that are the same for everyone are the campaign package's, and it
// checks everything a model hands in against them.
package tutor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	patience = 4 * time.Minute
	fewest   = 2
	most     = 3
	maxGains = 4
	maxName  = 40
	maxText  = 260
	maxLimit = 100
)

const task = `You know the rules of Dungeons & Dragons, fifth edition, thoroughly. A character is going up one level, and you say what their class and subclass give them for it. You are given their whole sheet as it is now.

The game has already dealt with whatever you're told it has. Don't mention any of that. You hand in the rest with the level tool:
- comes_with: what everybody of their class and subclass gets at exactly this level, with no choice about it. Often there's nothing. If something they have simply gets stronger, replace it, by the exact name it has on their sheet.
- ways: whatever their class has them choose at this level, as two or three ways to grow. Each is a whole choice that they could take, and different in kind from the others. If the level has them learn a spell, each way is a spell, or a set of them if they learn several. If it lets them improve their abilities, each way is either 2 points in all or a feat of about the same worth. If there's nothing to choose, hand in no ways.
- Put first the way that fits this person best, by what they do and care about on their sheet.

Rules for writing it:
- Their class may be one made up for this story, or have features that take the place of the usual ones. Go by what the sheet says. For a made-up class, give what a class like it would get at this level, no stronger, and in keeping with it.
- Name things as their sheet would, and say in one or two plain sentences what each lets them do, with its numbers. Somebody who has never played should follow it. Write about them as the sheet does, by "he", "she" or "they".
- Say what a way is in its name, plainly: "Quicker hands", "Fireball". Not "Option A", and with no numbers or rules in it.
- Use nothing about their life that isn't on the sheet, and don't add to their story.`

// Tutor asks a model, afresh each time.
type Tutor struct {
	Opener seat.Opener
	Model  seat.Model
}

type gain struct {
	Name     string `json:"name"`
	Text     string `json:"what_it_does"`
	Replaces string `json:"replaces"`
}

type limit struct {
	What string `json:"what"`
	Many int    `json:"how_many"`
	Back string `json:"back_after"`
}

type raise struct {
	Ability string `json:"ability"`
	By      int    `json:"by"`
}

type part struct {
	Gains  []gain  `json:"gains"`
	Limits []limit `json:"runs_out"`
}

type way struct {
	part
	Name      string   `json:"name"`
	Abilities []raise  `json:"abilities"`
	Skills    []string `json:"skills"`
}

type levelArgs struct {
	ComesWith part  `json:"comes_with"`
	Ways      []way `json:"ways"`
}

func gains(about string) seat.Field {
	return seat.Maybe(seat.Each("gains", about,
		seat.Text("name", "What it's called."),
		seat.Text("what_it_does", "What it lets them do, in one or two sentences."),
		seat.Maybe(seat.Text("replaces", "Only if it takes the place of something in their Features & Traits: that one's exact name."))))
}

func limits() seat.Field {
	return seat.Maybe(seat.Each("runs_out", "Things they can use only so many times, if this gives them one or changes how many they have.",
		seat.Text("what", "Its name, as in What Runs Out on their sheet if it's there already."),
		seat.Number("how_many", "How many they have in all now."),
		seat.OneOf("back_after", "What gives it back.", "short rest", "long rest", "-")))
}

// Ways is what somebody could become, each with all that comes of it. When there
// is nothing to choose, there's one.
func (t Tutor) Ways(ctx context.Context, m campaign.Character, next game.Growth) ([]game.Way, error) {
	ctx, done := context.WithTimeout(ctx, patience)
	defer done()
	var ways []game.Way
	comes := seat.Field{Name: "comes_with", Type: seat.Object(gains("What they can do now, at most four."), limits())}
	tool := seat.NewTool("level", "Hand in all of it at once.",
		seat.Object(seat.Maybe(comes),
			seat.Maybe(seat.Each("ways", "Two or three, the likeliest first, or none if there's nothing to choose.",
				seat.Text("name", "What it is, in a few words."),
				seat.Maybe(seat.Each("abilities", "Abilities that go up.", seat.OneOf("ability", "Which.", "STR", "DEX", "CON", "INT", "WIS", "CHA"), seat.Number("by", "1 or 2."))),
				seat.Maybe(seat.List("skills", "Skills that they become proficient in, or expert if they are already. Leave out unless this gives them one.")),
				gains("What they can do now."), limits()))),
		func(_ context.Context, a levelArgs) (string, error) {
			taken, err := a.check(m, next)
			if err != nil {
				return "", seat.Refuse("%v.", err)
			}
			ways = taken
			return "Thank you. That's all.", nil
		})
	err := seat.Once(ctx, t.Opener, t.Model, task, told(m, next), tool)
	switch {
	case ways != nil:
		return ways, nil
	case err != nil:
		return nil, err
	}
	return nil, errors.New("nothing was handed in")
}

func told(m campaign.Character, next game.Growth) string {
	dealt := []string{"their level, hit points, hit dice and proficiency bonus, and every number that follows from those or from an ability going up"}
	if m.Slots() {
		dealt = append(dealt, "their spell slots")
	}
	choice := "At this level nobody's abilities go up."
	if m.Improves(next.Level) {
		choice = "This is a level at which they improve their abilities or take a feat, so there have to be ways."
	}
	return fmt.Sprintf("They go from level %d to level %d. %s\n\nThe game has dealt with %s.\n\n<sheet>\n%s\n</sheet>", next.Level-1, next.Level, choice, strings.Join(dealt, ", and "), m.Page())
}

// check turns what was handed in into ways to grow, if they all fit the sheet.
func (a levelArgs) check(m campaign.Character, next game.Growth) ([]game.Way, error) {
	always, err := a.ComesWith.growth(m)
	if err != nil {
		return nil, err
	}
	next = m.With(next, always)
	if err := m.Allowed(next); err != nil {
		return nil, fmt.Errorf("in comes_with, %w", err)
	}
	if len(a.Ways) == 0 {
		if m.Improves(next.Level) {
			return nil, errors.New("they improve their abilities or take a feat at this level, so hand in two or three ways")
		}
		return []game.Way{{Growth: next}}, nil
	}
	if len(a.Ways) < fewest || len(a.Ways) > most {
		return nil, errors.New("hand in two or three ways, or none")
	}
	var ways []game.Way
	for _, w := range a.Ways {
		more, err := w.growth(m)
		if err == nil {
			more, err = m.With(next, more), m.Allowed(m.With(next, more))
		}
		name := strings.TrimSpace(w.Name)
		switch {
		case err != nil:
			return nil, fmt.Errorf("in %q, %w", w.Name, err)
		case name == "" || len([]rune(name)) > maxName:
			return nil, fmt.Errorf("give each way a name of a few words, not %q", w.Name)
		case slices.ContainsFunc(ways, func(o game.Way) bool { return strings.EqualFold(o.Name, name) }):
			return nil, fmt.Errorf("two ways are called %q", name)
		case len(w.Abilities)+len(w.Skills)+len(w.Gains)+len(w.Limits) == 0:
			return nil, fmt.Errorf("%q changes nothing", name)
		}
		ways = append(ways, game.Way{Name: name, Growth: more})
	}
	return ways, nil
}

func (w way) growth(m campaign.Character) (game.Growth, error) {
	g, err := w.part.growth(m)
	g.Skills = w.Skills
	for _, r := range w.Abilities {
		if g.Abilities == nil {
			g.Abilities = map[string]int{}
		}
		g.Abilities[r.Ability] += r.By
	}
	return g, err
}

func (p part) growth(m campaign.Character) (game.Growth, error) {
	var g game.Growth
	if len(p.Gains) > maxGains {
		return g, fmt.Errorf("that's %d gains, and the most is %d", len(p.Gains), maxGains)
	}
	for _, one := range p.Gains {
		name, text := strings.TrimSpace(one.Name), strings.Join(strings.Fields(one.Text), " ")
		if len([]rune(name)) > maxName || text == "" || len([]rune(text)) > maxText {
			return g, fmt.Errorf("%q needs a short name, and one or two sentences of up to %d letters. It has %d", one.Name, maxText, len([]rune(text)))
		}
		g.Gains = append(g.Gains, game.Gain{Name: name, Text: text, Replaces: strings.TrimSpace(one.Replaces)})
	}
	for _, one := range p.Limits {
		if m.Slots() && strings.Contains(strings.ToLower(one.What), "spell slot") {
			return g, errors.New("the game has dealt with their spell slots already, so leave those out")
		}
		if one.Many < 1 || one.Many > maxLimit {
			return g, fmt.Errorf("nobody has %d of %s", one.Many, one.What)
		}
		g.Limits = append(g.Limits, game.Limit{Name: strings.TrimSpace(one.What), Of: one.Many, Back: one.Back})
	}
	return g, nil
}
