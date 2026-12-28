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

// This file remembers what people have promised each other, in the words they
// used, and what became of it. Whoever heard the words knows of the promise, so
// there's never a question of who may be told.

const (
	maxVow = 160
	// maxOwed is how many promises somebody is reminded of on each turn.
	maxOwed = 5
	// maxWonders is how many questions one journal can leave open.
	maxWonders = 5
	maxWonder  = 140
	// manyWords is how often somebody speaks in a scene before the GM is asked how
	// they seem by the end of it.
	manyWords = 2
)

type (
	vowing struct {
		Vow   string   `json:"promising"`
		VowTo []string `json:"promised_to"`
	}
	promiseArgs struct {
		Who   string   `json:"who"`
		Words string   `json:"words"`
		To    []string `json:"to"`
	}
	outcomeArgs struct {
		Which int      `json:"which"`
		How   string   `json:"how"`
		Known []string `json:"known_to"`
	}
	journalArgs struct {
		Text      string       `json:"text"`
		People    []regardArgs `json:"people"`
		Learnt    string       `json:"learnt"`
		Wondering []wonderArgs `json:"wondering"`
	}
	wonderArgs struct {
		About string `json:"about"`
		What  string `json:"what"`
	}
)

func vowingFields() []seat.Field {
	return []seat.Field{
		seat.Maybe(seat.Text("promising", "Only when you give your word about something that matters, and they'd hold you to it: the part of text that's the promise, exactly as it is there. You'll both be reminded of it until it's kept, broken or let go.")),
		seat.Maybe(seat.List("promised_to", "With promising: who you're promising.")),
	}
}

func wonderingField() seat.Field {
	return seat.Maybe(seat.Each("wondering", "What you'd still like to know about people you've met, at most five things. It takes the place of what you were wondering before, so say again what you still don't know.",
		seat.Text("about", "Who it's about, by the name you know them by."),
		seat.Brief("what", maxWonder, "The question, in a few words, such as: Why was the boat already packed?")))
}

func (t *Table) promiseTool() seat.Tool {
	return seat.NewTool("promise", "Have the table remember a promise somebody has just made aloud, if it matters and it wasn't noted when they said it. Whoever heard it is reminded, and you see it until you say what came of it.",
		seat.Object(
			seat.Text("who", "Who made it."),
			seat.Brief("words", maxVow, "The part of what they said that's the promise, word for word."),
			seat.List("to", "Whom they promised.")),
		gmTool(t, t.promise))
}

func (t *Table) outcomeTool() seat.Tool {
	return seat.NewTool("promise_over", "Say what came of a promise, once somebody can tell. Do it after the scene in which it's kept or broken has been played.",
		seat.Object(
			seat.Number("which", "Its number, from the list you're given."),
			seat.OneOf("how", "What came of it.", game.PromiseKept, game.PromiseBroken, game.LetOff),
			seat.List("known_to", "Everyone in play who knows that this came of it. Leave out anyone who'd still be waiting.")),
		during(t, game.GM, wondering, t.outcome))
}

// vowed is who a promise in somebody's words is made to, if there's one in them.
func (t *Table) vowed(id string, a sayArgs) ([]string, error) {
	if strings.TrimSpace(a.Vow) == "" {
		return nil, nil
	}
	if !seat.Quotes(a.Text, a.Vow) {
		return nil, seat.Refuse("Put in promising only words that are in text, just as they are there.")
	}
	heard := t.hears(id, a.To)
	to, err := t.promisees(id, heard, a.VowTo)
	if err != nil {
		return nil, err
	}
	if tooLong(a.Vow, maxVow) {
		return nil, seat.Refuse("Put only the promise itself in promising.")
	}
	return to, nil
}

// promisees are those a promise is made to, all of whom have to hear it.
func (t *Table) promisees(from string, heard, names []string) ([]string, error) {
	others := slices.DeleteFunc(slices.Clone(heard), func(id string) bool { return id == game.GM || id == from })
	var to []string
	for _, name := range names {
		id, ok := t.reach(from, name, others)
		if !ok {
			return nil, seat.Refuse("%s can't have heard it. Those who did: %s", name, strings.Join(t.namesTo(from, t.state().BeheldAll(from, others)), ", "))
		}
		if !slices.Contains(to, id) {
			to = append(to, id)
		}
	}
	switch {
	case len(to) > 0:
		return to, nil
	case len(others) == 1:
		return others, nil
	case len(others) == 0:
		return nil, seat.Refuse("Nobody else would hear that promise.")
	}
	return nil, seat.Refuse("Say who you're promising, in promised_to: %s", strings.Join(t.namesTo(from, t.state().BeheldAll(from, others)), ", "))
}

func (t *Table) vow(said game.Event, words string, to []string) error {
	_, err := t.write(game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{said.Actor}, To: to, Text: game.Unquoted(strings.TrimSpace(words)), Of: said.Seq, SeenBy: said.SeenBy})
	return err
}

func (t *Table) promise(_ *turn, a promiseArgs) (string, error) {
	who, ok := t.find(a.Who)
	if !ok {
		return "", seat.Refuse("%s isn't one person in this game.", a.Who)
	}
	if tooLong(a.Words, maxVow) {
		return "", seat.Refuse("Give only the promise itself.")
	}
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind != game.Speech || e.Actor != who || !seat.Quotes(e.Text, a.Words) {
			continue
		}
		if slices.ContainsFunc(t.state().Promises, func(p game.Promise) bool { return p.Said == e.Seq }) {
			return "It's remembered already.", nil
		}
		to, err := t.promisees(who, e.SeenBy, a.To)
		if err != nil {
			return "", err
		}
		return "It'll be remembered.", t.vow(e, a.Words, to)
	}
	return "", seat.Refuse("%s hasn't said that. Give their words just as they were, or cue them if they haven't promised yet.", a.Who)
}

func (t *Table) outcome(_ *turn, a outcomeArgs) (string, error) {
	s := t.state()
	i := slices.IndexFunc(s.Promises, func(p game.Promise) bool { return p.Seq == a.Which && p.How == "" })
	if i < 0 {
		return "", seat.Refuse("No promise by that number is waiting. The ones that are: %s", strings.Join(append(t.promises(s), "none"), " "))
	}
	p := s.Promises[i]
	ids, err := t.people(a.Known)
	if err != nil {
		return "", err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return !slices.Contains(p.Heard, id) })
	if len(ids) == 0 {
		return "", seat.Refuse("None of them knew of the promise. If nobody who did can tell what came of it, leave it until they can.")
	}
	return t.record(game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{p.From}, To: p.To, Text: p.Words, Of: p.Seq, Outcome: a.How, SeenBy: withGM(ids)}, "They'll remember.")
}

// promises reminds the GM of every one that nothing has come of yet.
func (t *Table) promises(s game.State) []string {
	var lines []string
	for _, p := range s.Promises {
		if p.How == "" {
			lines = append(lines, fmt.Sprintf("Promise %d, by %s to %s: “%s”. Use promise_over once something comes of it.", p.Seq, t.name(p.From), strings.Join(t.names(p.To), ", "), p.Words))
		}
	}
	return lines
}

// vows reminds somebody of that, in full only when it has changed.
func (t *Table) vows(id string) string {
	full := t.owes(id)
	if full == "" || !t.heard.again(id, "promises", full) {
		return full
	}
	return "What you've promised and been promised is as you were last told.\n\n"
}

// unsettled has the GM see to promises in the last turns of a scene.
func (t *Table) unsettled(s game.State) []string {
	if !t.nearlyOver() || len(t.promises(s)) == 0 {
		return nil
	}
	return []string{"Look through those promises before the scene ends, and use promise_over for any that has been kept, broken or let go by now."}
}

// owes is what somebody has promised and been promised, as far as they know, as
// their turn starts.
func (t *Table) owes(id string) string {
	var lines []string
	for _, p := range t.known(id).Promises {
		switch {
		case p.How != "" || !p.Between(id):
		case p.From == id:
			lines = append(lines, fmt.Sprintf("You promised %s: “%s”", strings.Join(t.namesTo(id, p.To), " and "), p.Words))
		default:
			lines = append(lines, fmt.Sprintf("%s promised you: “%s”", t.namesTo(id, []string{p.From})[0], p.Words))
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "Still to be made good, unless you've changed your mind:\n- " + strings.Join(lines[max(0, len(lines)-maxOwed):], "\n- ") + "\n\n"
}

func (t *Table) tellPromise(to string, e game.Event) string {
	if e.Outcome != "" {
		return fmt.Sprintf("[The promise “%s” by %s was %s]", e.Text, t.namesTo(to, e.Who)[0], e.Outcome)
	}
	if to != game.GM {
		return "" // they're told on each turn, and heard the words
	}
	return fmt.Sprintf("[Promise %d, to %s: “%s”]", e.Seq, strings.Join(t.names(e.To), ", "), e.Text)
}

// unread asks once, as a scene ends, how anybody who has had a lot to say in it
// seems by now, unless it has been asked already.
func (t *Table) unread(now *turn) error {
	who := t.muchHeard()
	if len(who) == 0 || t.nearlyOver() || !now.once("how somebody seems") {
		return nil
	}
	return seat.Refuse("How does the party find %s by now? %s Then end the scene again. If nothing's worth saying, end it again just as you did.", strings.Join(who, ", "), sayHow)
}

const sayHow = "If somebody has come to seem warmer or colder, or has never been said to seem anything, use introduce with seems, and to if it isn't the same for all of them."

// seeming asks the same in the last turns of a scene, so that it isn't asked once
// its ending has been told.
func (t *Table) seeming() []string {
	who := t.muchHeard()
	if len(who) == 0 || !t.nearlyOver() {
		return nil
	}
	return []string{"How does the party find " + strings.Join(who, ", ") + " by now? " + sayHow}
}

// muchHeard is who the party has heard a lot from in this scene, and not been told
// since how they seem.
func (t *Table) muchHeard() []string {
	words := map[string]int{}
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind == game.Beat || (e.Kind == game.Session && !e.Closed) {
			break
		}
		switch {
		case e.Kind == game.Introduced && e.Seems != "":
			words[e.Who[0]] = -len(t.Log.Events()) // said since
		case e.Kind == game.Speech && game.Outside(e.Actor) && t.Campaign.PartySaw(e):
			words[e.Actor]++
		}
	}
	var who []string
	for _, id := range t.state().Outsiders() {
		if words[id] >= manyWords {
			who = append(who, t.name(id))
		}
	}
	return who
}

// wonders keeps the questions that are about somebody this person has met.
func (t *Table) wonders(id string, all []wonderArgs) []game.Question {
	var kept []game.Question
	met := t.known(id)
	for _, w := range all[:min(maxWonders, len(all))] {
		about, ok := t.whoever(id, w.About)
		if what := strings.TrimSpace(w.What); ok && about != id && what != "" && !tooLong(what, maxWonder) && t.hasMet(id, about, met) {
			kept = append(kept, game.Question{About: about, What: what})
		}
	}
	return kept
}

// whoever is whom somebody means by a name, in play or not.
func (t *Table) whoever(by, name string) (string, bool) {
	if id, ok := t.meaning(by, name); ok {
		return id, true
	}
	events, asked := t.Log.Events(), map[string]bool{}
	for _, e := range slices.Backward(events) {
		if e.Kind != game.Enter || asked[e.Who[0]] {
			continue
		}
		asked[e.Who[0]] = true
		called, told := game.Names(events, e.Who[0])
		if campaign.Goes(name, append(slices.Collect(maps.Values(told)), called, e.Name)...) {
			return e.Who[0], true
		}
	}
	return "", false
}

// readOf is whether somebody's own page tells them who another is, as it does of their
// own family.
func (t *Table) readOf(id, other string) bool {
	docs := t.Campaign.ForPlayer(id, t.state().Past)
	if inner, outside := game.InCast(id); outside {
		docs = t.Campaign.ForPerson(inner, t.state().Past)
	}
	return len(docs) > 0 && campaign.Named(docs[len(docs)-1].Text, t.fullName(other))
}

// hasMet is whether somebody has ever seen another do anything, or been told who
// they are.
func (t *Table) hasMet(id, other string, known game.State) bool {
	return known.About[other].Known != "" || t.readOf(id, other) || slices.Contains(t.company(id), other) || slices.Contains(t.acquaintance(id), other)
}
