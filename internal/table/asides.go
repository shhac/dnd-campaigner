package table

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/explain"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has somebody stop to ask about the game, outside the story. A helper
// that's given only what they have been shown answers at once. If something needs
// putting right, the GM hears of it when their next turn starts, and answers too.

const (
	maxAside = 500
	// recalled is how many of somebody's earlier questions an answer can lean on.
	recalled = 4
	passedOn = "The Game Master will look at that on their next turn."
)

// query is something the GM is to look at, and who asked.
type query struct{ who, text string }

// asides are what has been asked and answered. The table's mu guards them.
type asides struct {
	answered []answered
	waiting  []query // for the GM's next turn to begin
	open     []query // told to the GM, who hasn't answered
	pressed  string  // the one they were last stopped over
}

type answered struct {
	who  string
	upTo int
	explain.Exchange
}

// AskGM answers somebody's question about the game. Who is the character they are
// looking through, or nobody, and upTo how many events they've been shown, because
// the game can be ahead of whoever is reading it.
func (t *Table) AskGM(ctx context.Context, who, question string, upTo int) (string, error) {
	question = strings.TrimSpace(question)
	if err := needs(question); err != nil {
		return "", err
	}
	if len([]rune(question)) > maxAside {
		return "", seat.Refuse("That's long for one question. Ask it in a sentence or two.")
	}
	if t.Answer == nil {
		return t.passOn(query{who, question}), nil
	}
	got, err := t.Answer(ctx, t.question(who, question, upTo))
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		t.Status("a question couldn't be answered, so it went to the Game Master: " + err.Error())
		return t.passOn(query{who, question}), nil
	}
	t.mu.Lock()
	t.asides.answered = append(t.asides.answered, answered{who, upTo, explain.Exchange{Asked: question, Answer: got.Text}})
	t.mu.Unlock()
	if got.Look != "" {
		t.passOn(query{who, "“" + question + "” " + got.Look})
	}
	return got.Text, nil
}

func (t *Table) passOn(q query) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.asides.waiting = append(t.asides.waiting, q)
	return passedOn
}

// question gathers what somebody has been shown, and nothing else.
func (t *Table) question(who, asked string, upTo int) explain.Question {
	upTo = min(upTo, len(t.Log.Events()))
	q := explain.Question{Asked: asked}
	if who == watching {
		q.Seen = t.shownToAll(upTo)
	} else {
		q.For, q.Seen, q.Now = t.fullName(who), t.playerContext(who, upTo), t.stoodThen(who, upTo)
	}
	q.Now = append(q.Now, t.onTheirPage(who, upTo)...)
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, a := range t.asides.answered {
		if a.who == who && a.upTo <= upTo {
			q.Earlier = append(q.Earlier, a.Exchange)
		}
	}
	q.Earlier = q.Earlier[max(0, len(q.Earlier)-recalled):]
	return q
}

// shownToAll is what anybody looking on has seen, which nobody's own papers are in.
func (t *Table) shownToAll(upTo int) string {
	var story []string
	for _, e := range t.Log.Events()[:upTo] {
		thrown := e.Kind == game.Roll && slices.ContainsFunc(e.SeenBy, t.Campaign.InParty) // the page shows them the dice
		if !thrown && !t.took(watching, e) {
			continue
		}
		if line := t.tell(watching, e); line != "" {
			story = append(story, line)
		}
	}
	return "<the-story-so-far>\n" + recent(story) + "\n</the-story-so-far>"
}

// onTheirPage is the rest of the party as the page shows them by then, which can be
// before the story has said a word about somebody.
func (t *Table) onTheirPage(who string, upTo int) []string {
	events := t.Log.Events()[:upTo]
	seen := slices.DeleteFunc(slices.Clone(events), func(e game.Event) bool {
		if who == watching {
			return !slices.ContainsFunc(e.SeenBy, t.Campaign.InParty)
		}
		return !e.Witnessed(who)
	})
	about := game.Replay(seen).About
	var lines []string
	for _, id := range game.Replay(events).Present() {
		if id == who {
			continue
		}
		c, _ := t.Campaign.Character(id)
		line := c.FullName + " is one of the party, and on their page."
		if says := t.Campaign.Cover.Lines[id]; says != "" {
			line += " " + says
		}
		if known := about[id].Known; known != "" {
			line += " Known for: " + ended(known)
		}
		if !slices.ContainsFunc(seen, func(e game.Event) bool { return t.tellsOf(e, c) }) {
			line += " " + justCome
		}
		lines = append(lines, line)
	}
	return lines
}

const justCome = "They've only just come into it, and the story hasn't shown yet who they are."

// tellsOf is whether something has somebody in it, or their name.
func (t *Table) tellsOf(e game.Event, c campaign.Character) bool {
	return t.took(watching, e) && (e.Actor == c.ID || campaign.Named(e.Text, c.Name))
}

// stoodThen is how somebody was, by their own numbers, when they had seen this much.
func (t *Table) stoodThen(who string, upTo int) []string {
	s := game.Replay(t.Log.Events()[:upTo])
	c, _ := t.Campaign.Character(who)
	lines := []string{"Hit points: " + c.Points(s).String() + "."}
	for _, what := range c.Sheet.Counts {
		lines = append(lines, countLine(c.Count(s, what)))
	}
	for _, h := range s.Bodies[who].Conditions {
		if slices.Contains(h.KnownTo, who) {
			lines = append(lines, "They're "+described(h.Condition)+".")
		}
	}
	if s.Clock > 0 {
		lines = append(lines, "It's "+t.Campaign.Time.Dated(s.Clock)+".")
	}
	return lines
}

// hearAsides tells the GM, as their turn starts, what they've been asked.
func (t *Table) hearAsides(who string) error {
	if who != game.GM {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, q := range t.asides.waiting {
		if _, err := t.write(game.Event{Kind: game.Aside, Actor: q.who, Text: q.text, SeenBy: []string{game.GM}}); err != nil {
			return err
		}
	}
	t.asides.open = append(t.asides.open, t.asides.waiting...)
	t.asides.waiting = nil
	return nil
}

type answerArgs struct {
	Text string `json:"text"`
}

func (t *Table) answerTool() seat.Tool {
	return seat.NewTool("answer_player", "Answer a question that somebody at the table asked you outside the story, when you've been told of one. If they're right, put it right first. Only they see this. It isn't narration.",
		seat.Object(seat.Text("text", "What you tell them, in a sentence or two of plain words: what you've put right, or why it's as it is. Say nothing that hasn't come out in the story.")),
		vetted(t, t.answering, during(t, game.GM, wondering, func(_ *turn, a answerArgs) (string, error) {
			text := strings.TrimSpace(a.Text)
			switch {
			case len(t.asides.open) == 0:
				return "", seat.Refuse("Nobody has asked you anything.")
			case needs(text) != nil:
				return "", needs(text)
			case len([]rune(text)) > maxAside:
				return "", seat.Refuse("Keep it to a sentence or two.")
			}
			q := t.asides.open[0]
			if _, err := t.write(game.Event{Kind: game.Aside, Actor: game.GM, Text: text, SeenBy: q.asker()}); err != nil {
				return "", err
			}
			t.asides.open = t.asides.open[1:]
			if len(t.asides.open) > 0 {
				return "They've been told. Next: " + t.asides.open[0].text, nil
			}
			return "They've been told. Go on with the story.", nil
		})))
}

// asker is who sees the answer. One for somebody watching is seen by nobody in
// the party.
func (q query) asker() []string {
	if q.who == watching {
		return withGM(nil)
	}
	return withGM([]string{q.who})
}

func (t *Table) answering(a answerArgs) []passage {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.asides.open) == 0 {
		return nil
	}
	to := []string{t.asides.open[0].who}
	if to[0] == watching {
		to = t.state().Present()
	}
	return []passage{{text: a.Text, to: to}}
}

// unreplied stops the GM once from going on without answering what they were asked.
func (t *Table) unreplied() error {
	open := slices.DeleteFunc(slices.Clone(t.asides.open), func(q query) bool { return q.text == t.asides.pressed })
	if len(open) == 0 {
		return nil
	}
	t.asides.pressed = open[0].text
	return seat.Refuse("You were asked this, outside the story: %s\nIf something should be put right, do it now with the tools that keep count. Then use answer_player to tell them, and send this again.", open[0].text)
}

func countLine(n game.Count) string {
	if n.Rises() {
		return fmt.Sprintf("%s: %d.", n.Name, n.Now)
	}
	return left(n) + "."
}
