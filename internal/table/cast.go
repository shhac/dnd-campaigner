package table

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
	// maxCues is how often the GM can cue people in one turn, so that two of
	// them don't play a scene at the party.
	maxCues = 5
	// cueLimit is how long someone outside the party may take. The GM is kept
	// waiting meanwhile.
	cueLimit = 90 * time.Second
)

type (
	enterArgs struct {
		Who   string `json:"who"`
		As    string `json:"as"`
		Brief string `json:"brief"`
		Place string `json:"place"`
	}
	cueArgs struct {
		Who    string `json:"who"`
		Prompt string `json:"prompt"`
	}
	exitArgs struct {
		Who string `json:"who"`
	}
)

// castGMTools let the GM bring in people who then speak for themselves.
func (t *Table) castGMTools() []seat.Tool {
	return []seat.Tool{
		seat.NewTool("enter", "Bring someone outside the party into play, with a player of their own who speaks and acts for them. Use it again to tell them more, or when the party learns what to call them.",
			seat.Object(
				seat.Text("who", "Who they are, by name if they have one. Only you and their player see this."),
				seat.Maybe(seat.Text("as", "What the party would call them now. Use a description until they've learnt the name.")),
				seat.Maybe(seat.Text("brief", "What they know, want, hide and sound like, spoken to them as \"you\". This, what everyone knows, and their own page in cast/ if they have one, is all they have. Required for someone without a page.")),
				seat.Maybe(seat.Text("place", "Where they are. Leave out if they are with the party."))),
			gmTool(t, t.enter)),
		seat.NewTool("cue", "Give someone you've brought in a moment to speak or act, and hear what they do. They've seen and heard what happened around them.",
			seat.Object(
				seat.Text("who", "Who."),
				seat.Text("prompt", "What is in front of them, in a sentence. Only they see this. Say what they notice or feel, not what to say.")),
			t.cue),
		seat.NewTool("exit", "Let someone you brought in go, once they've left the story for now.",
			seat.Object(seat.Text("who", "Who.")),
			gmTool(t, t.exit)),
	}
}

func (t *Table) castTools(id string) []seat.Tool {
	return []seat.Tool{
		t.sayTool(id),
		t.actTool(id, "Do something. One or two sentences, third person, present tense. If it might fail, describe only the attempt, and the Game Master says how it goes."),
		t.passTool(id),
	}
}

func (t *Table) enter(_ *turn, a enterArgs) (string, error) {
	who, as, brief := strings.TrimSpace(a.Who), strings.TrimSpace(a.As), strings.TrimSpace(a.Brief)
	if campaign.Slug(who) == "" {
		return "", seat.Refuse("Say who.")
	}
	for _, name := range []string{who, as} {
		if t.Campaign.Answers(name) {
			return "", seat.Refuse("Someone in the party goes by %s, and only their player speaks for them. If this is someone else, use a fuller name.", name)
		}
	}
	id, name, err := t.identify(who)
	if err != nil {
		return "", err
	}
	s := t.state()
	before, returning := s.Cast[id]
	if as == "" {
		as = before.Called
	}
	if as == "" {
		return "", seat.Refuse("Say in as what the party would call them.")
	}
	inner, _ := game.InCast(id)
	pages := t.Campaign.PersonForGM(inner)
	if brief == "" && !returning && len(pages) == 0 {
		return "", seat.Refuse("%s has no page in cast/, so say in brief who they are, what they know and what they want.", who)
	}
	for other, role := range s.Cast {
		if other != id && strings.EqualFold(role.Called, as) {
			return "", seat.Refuse("%s is already called %q. Tell them apart.", role.Name, as)
		}
	}
	place, err := t.placeFor(a.Place, before, s)
	if err != nil {
		return "", err
	}
	if _, err := t.Log.Record(game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{id}, Name: name, Voice: as, Place: place, Text: brief, SeenBy: []string{game.GM, id}}); err != nil {
		return "", err
	}
	if returning {
		return fmt.Sprintf("%s is known as %q, at %s.", name, as, place), nil
	}
	parts := []string{fmt.Sprintf("%s is in play, known as %q, at %s. Narrate what the party sees, then cue them.", name, as, place)}
	for _, d := range pages {
		parts = append(parts, t.document(game.GM, d))
	}
	return strings.Join(parts, "\n\n"), nil
}

// identify matches a name with someone already in play or a page in cast/, and
// otherwise makes someone new of it.
func (t *Table) identify(who string) (id, name string, err error) {
	if id, ok := t.inCast(who); ok {
		return id, t.state().Cast[id].Name, nil
	}
	switch people := t.Campaign.People(who); len(people) {
	case 0:
		return game.CastID(campaign.Slug(who)), who, nil
	case 1:
		return game.CastID(people[0].ID), people[0].Name, nil
	default:
		var all []string
		for _, p := range people {
			all = append(all, p.Name)
		}
		return "", "", seat.Refuse("%s could be any of: %s", who, strings.Join(all, ", "))
	}
}

func (t *Table) placeFor(asked string, before game.Role, s game.State) (string, error) {
	if strings.TrimSpace(asked) != "" {
		return t.samePlace(asked), nil
	}
	if before.Place != "" {
		return before.Place, nil
	}
	if !s.Together() {
		return "", seat.Refuse("The party is split up, so say in place who they are with: %s.", strings.Join(places(s), ", or "))
	}
	return places(s)[0], nil
}

// cue gives someone outside the party a turn inside the GM's own, so that what
// they do can be answered in the same breath.
func (t *Table) cue(ctx context.Context, a cueArgs) (string, error) {
	var gm *turn
	id, err := gmTool(t, func(now *turn, a cueArgs) (string, error) {
		id, ok := t.inCast(a.Who)
		if !ok {
			return "", seat.Refuse("%s isn't in play. Bring them in with enter first.", a.Who)
		}
		if err := needs(a.Prompt); err != nil {
			return "", err
		}
		if now.cues == maxCues {
			return "", seat.Refuse("That's plenty from them for now. Hand over, so the party can answer.")
		}
		now.cues++
		now.nested.Add(1)
		gm = now
		return t.record(game.Event{Kind: game.Prompt, Actor: game.GM, Who: []string{id}, Text: a.Prompt, SeenBy: []string{game.GM, id}}, id)
	})(ctx, a)
	if gm == nil {
		return "", err
	}
	defer gm.nested.Done()
	if err != nil {
		return "", err
	}
	before := len(t.Log.Events())
	asks, reminder := t.asks(id)
	t.Thinking(id)
	defer t.Thinking(game.GM)
	if _, err := t.take(gm.ctx, &turn{who: id}, asks, reminder); err != nil {
		t.fail(gm, err)
		return "", err
	}
	var done []string
	for _, e := range t.Log.Events()[before:] {
		done = append(done, t.tell(game.GM, e))
	}
	if len(done) == 0 {
		return t.name(id) + " lets the moment go by.", nil
	}
	return strings.Join(done, "\n\n"), nil
}

// fail stops the table for a fault met during a turn. A turn that was cut short
// isn't a fault, and is dealt with where its time is kept.
func (t *Table) fail(now *turn, err error) {
	if now.ctx.Err() != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now.failure = errors.Join(now.failure, err)
}

func (t *Table) exit(_ *turn, a exitArgs) (string, error) {
	id, ok := t.inCast(a.Who)
	if !ok {
		return "", seat.Refuse("%s isn't in play.", a.Who)
	}
	name := t.name(id)
	if _, err := t.Log.Record(game.Event{Kind: game.Exit, Actor: game.GM, Who: []string{id}, Voice: name, SeenBy: []string{game.GM, id}}); err != nil {
		return "", err
	}
	t.stand(id)
	return name + " is out of play. They will remember this if you bring them back.", nil
}

// inCast finds the one person in play outside the party who goes by a name.
func (t *Table) inCast(name string) (string, bool) {
	var found []string
	for id, role := range t.state().Cast {
		if campaign.Goes(name, role.Name, role.Called) {
			found = append(found, id)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// called is what the party calls someone outside it, or last did.
func (t *Table) called(id string) string {
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind == game.Enter && slices.Contains(e.Who, id) {
			return e.Voice
		}
	}
	return "someone"
}

// voice is what an event says of who acted, for someone the listeners may only
// know by sight.
func (t *Table) voice(id string) string {
	if _, ok := game.InCast(id); ok {
		return t.called(id)
	}
	return ""
}

// unknown refuses words that would tell the party a name they haven't learnt.
func (t *Table) unknown(id, text string) error {
	role, ok := t.state().Cast[id]
	if !ok || !campaign.Named(text, role.Name) || campaign.Named(role.Called, role.Name) {
		return nil
	}
	return seat.Refuse("They don't know your name yet. Call yourself %q here, or tell them your name aloud with say.", role.Called)
}

func (t *Table) castContext(id string, upTo int) string {
	inner, _ := game.InCast(id)
	return t.contextWith(id, t.Campaign.ForPerson(inner), upTo)
}
