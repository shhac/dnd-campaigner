package table

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
		looksArgs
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
	whom := []seat.Field{
		seat.Text("who", "Who they are, by name if they have one. Only you and their player see this."),
		seat.Maybe(seat.Text("as", "What the party would call them now. Use a description until they've learnt the name.")),
		seat.Maybe(seat.Text("brief", "What they know, want, hide and sound like, spoken to them as \"you\". This, what everyone knows, and their own page in cast/ if they have one, is all they have. Required for someone without a page.")),
		seat.Maybe(seat.Text("place", "Where they are. Leave out if they are with the party.")),
	}
	return []seat.Tool{
		seat.NewTool("enter", "Bring someone outside the party into play, with a player of their own who speaks and acts for them. Use it again to tell them more, or when the party learns what to call them.",
			seat.Object(append(whom, t.looksFields()...)...),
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
	if s.Past == game.Telling && !t.Campaign.InPrologue(inner) {
		return "", seat.Refuse("%s isn't in the prologue. Their page knows what comes later.", name)
	}
	pages := t.Campaign.PersonForGM(inner, s.Past)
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
	looks, err := t.appearance(id, name, a.looksArgs, !returning && len(pages) == 0)
	if err != nil {
		return "", err
	}
	if looks.self != "" {
		brief = strings.TrimSpace(brief + "\n\nHow you look: " + looks.self + ".")
	}
	if _, err := t.Log.Record(game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{id}, Name: name, Voice: as, Place: place, Look: looks.look, Text: brief, SeenBy: []string{game.GM, id}}); err != nil {
		return "", err
	}
	if looks.draw {
		t.commission(id)
	}
	if returning {
		return strings.TrimSpace(fmt.Sprintf("%s is known as %q, at %s. %s", name, as, place, looks.news)), nil
	}
	parts := []string{fmt.Sprintf("%s is in play, known as %q, at %s. Narrate what the party sees, then cue them.", name, as, place)}
	if looks.news != "" {
		parts = append(parts, looks.news)
	}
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
		if t.state().Helpless(id) {
			return "", seat.Refuse("%s can't do anything just now.", t.name(id))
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
		_, told := game.Names(t.Log.Events(), id)
		if campaign.Goes(name, append(slices.Collect(maps.Values(told)), role.Name, role.Called)...) {
			found = append(found, id)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// called is what the party calls someone outside it, or last did, before being
// told anything better.
func (t *Table) called(id string) string {
	if called, _ := game.Names(t.Log.Events(), id); called != "" {
		return called
	}
	return "someone"
}

// voiced is something said or done by anyone, with what those who only know them
// by sight would call them.
func (t *Table) voiced(e game.Event) game.Event {
	if game.Outside(e.Actor) {
		e.Voice, e.Told = game.Names(t.Log.Events(), e.Actor)
	}
	return e
}

// given is the name that someone outside the party tells people with these words,
// if any. Saying their own name means deciding: one who says "Tane? Never heard
// of him" isn't telling anyone who they are.
func (t *Table) given(id, text, knownAs string) (string, error) {
	role, ok := t.state().Cast[id]
	if !ok {
		return "", nil
	}
	knownAs = strings.TrimSpace(knownAs)
	switch {
	case strings.EqualFold(knownAs, role.Called):
		return "", nil
	case knownAs == "" && campaign.Named(text, role.Name) && !campaign.Named(role.Called, role.Name):
		return "", seat.Refuse("That has your own name in it. If it tells them who you are, say it again with known_as as the name they'd now use. If they still wouldn't know, put %q there.", role.Called)
	case knownAs == "":
		return "", nil
	case slices.ContainsFunc(strings.Fields(knownAs), func(part string) bool { return !campaign.Named(text, part) }):
		return "", seat.Refuse("known_as is only for a name that is in these words, no fuller than you say it.")
	case t.Campaign.Answers(knownAs):
		return "", seat.Refuse("Someone here already goes by %s.", knownAs)
	}
	return knownAs, nil
}

// unknown refuses words that would tell a witness a name they haven't learnt.
func (t *Table) unknown(id, text string, witnesses []string) error {
	role, ok := t.state().Cast[id]
	if !ok || !campaign.Named(text, role.Name) || campaign.Named(role.Called, role.Name) {
		return nil
	}
	_, told := game.Names(t.Log.Events(), id)
	stranger := func(who string) bool { return who != game.GM && who != id && !campaign.Named(told[who], role.Name) }
	if !slices.ContainsFunc(witnesses, stranger) {
		return nil
	}
	return seat.Refuse("Not everyone here knows your name. Call yourself %q, or tell them your name aloud with say.", role.Called)
}

// knownAs is what each person knows someone outside the party as. It is for the
// GM: whoever it is can't be told who heard them.
func (t *Table) knownAs(id string) string {
	called, told := game.Names(t.Log.Events(), id)
	all := []string{fmt.Sprintf("%q", called)}
	for _, who := range slices.Sorted(maps.Keys(told)) {
		if who != game.GM && who != id {
			all = append(all, fmt.Sprintf("%q to %s", told[who], t.name(who)))
		}
	}
	return strings.Join(all, ", and as ")
}

// overheard is the real name of someone outside the party, if the party has heard
// it but nobody has been told whose it is.
func (t *Table) overheard(id string, role game.Role) bool {
	events := t.Log.Events()
	if _, told := game.Names(events, id); len(told) > 0 || campaign.Named(role.Called, role.Name) {
		return false
	}
	return slices.ContainsFunc(events, func(e game.Event) bool {
		return (e.Kind == game.Speech || e.Kind == game.Narration) && campaign.Named(e.Text, role.Name) && slices.ContainsFunc(e.SeenBy, t.Campaign.InParty)
	})
}

func (t *Table) castContext(id string, upTo int) string {
	inner, _ := game.InCast(id)
	return t.contextWith(id, t.Campaign.ForPerson(inner, t.state().Past), upTo)
}
