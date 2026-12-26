package table

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file sees that nobody is lost, the person watching least of all: who
// somebody is and why they've turned up, and what everyone is trying to do. A GM
// says each of these once in passing, if at all, and forgets that hours go by.

const (
	maxKnown = 80
	maxHere  = 140
	maxSeems = 140
	maxAim   = 240
)

type (
	introArgs struct {
		Known string `json:"known_for"`
		Here  string `json:"here_because"`
		Seems string `json:"seems"`
	}
	introduceArgs struct {
		Who string `json:"who"`
		introArgs
		To []string `json:"to"`
	}
	aimArgs struct {
		What string   `json:"what"`
		Who  []string `json:"who"`
	}
)

func introFields() []seat.Field {
	return []seat.Field{
		seat.Maybe(seat.Text("known_for", fmt.Sprintf("Who they are to the party, in a few words that could follow their name, of at most %d letters, such as: the yard's carter. For a stranger, only what can be seen. Leave out if nobody can see them yet, or if the party has been told and it hasn't changed.", maxKnown))),
		seat.Maybe(seat.Text("here_because", fmt.Sprintf("Why they're here now, in a few words, of at most %d letters, as far as everyone who's told can tell, such as: waiting to take the boiler up the hill. If only one of them knows the reason, give the rest what they'd suppose. If nobody can tell, say what they can be seen doing.", maxHere))),
	}
}

func (t *Table) footingTools() []seat.Tool {
	who := seat.Text("who", "Who, by name.")
	to := seat.Maybe(seat.List("to", "Leave out for everyone with them. Otherwise only those who know this."))
	seems := seat.Maybe(seat.Text("seems", fmt.Sprintf("How they seem towards these people now, in a short sentence of at most %d letters that says what shows it, such as: Wary of you. They counted the coins twice. Only what anybody there could have seen or heard, never what they really feel, and nothing to suggest they're hiding something unless they've been seen to.", maxSeems)))
	return []seat.Tool{
		seat.NewTool("introduce", "Tell the party who somebody is and why they're here, in case they've forgotten or never knew. It's shown beside them. If only some of them know this person, introduce them twice, each time with to, those who know them last. Do it again when the party learns something that changes it, or when they come to seem friendlier or colder.",
			seat.Object(append(append([]seat.Field{who}, introFields()...), seems, to)...), vetted(t, t.presented, gmTool(t, t.introduce))),
		seat.NewTool("aim", "Set down what the party is trying to do in this scene, so that nobody loses the thread. Every scene needs one before anybody has a turn. It's the situation they're in, not how to deal with it, which is up to them.",
			seat.Object(
				seat.Text("what", fmt.Sprintf("In one plain sentence of at most %d letters, what they're trying to do, by when if there's a time to it, and what's lost if they don't. Say it for somebody who has forgotten, using only what these people know.", maxAim)),
				seat.Maybe(seat.List("who", "Leave out for the whole party. If some of them are about something else, or know something the others don't, name who this is for and do the others separately."))),
			vetted(t, t.aimed, gmTool(t, t.aim))),
	}
}

func (t *Table) introduce(_ *turn, a introduceArgs) (string, error) {
	ids, err := t.people([]string{a.Who})
	if err != nil {
		return "", err
	}
	id := ids[0]
	if strings.TrimSpace(a.Known) == "" && t.state().About[id].Known == "" {
		return "", seat.Refuse("Say in known_for who they are.")
	}
	if len(a.To) > 0 {
		if _, err := t.party(a.To); err != nil {
			return "", err
		}
	}
	if err := t.introducible(id, t.called(id), a.introArgs); err != nil {
		return "", err
	}
	if err := t.introduced(id, a.introArgs, t.takenIn(id, a.Who, t.introducedTo(id, a.To))); err != nil {
		return "", err
	}
	return "They'll know.", nil
}

// takenIn is whoever would hear of somebody by a name, when that's who one of the
// party is passing for: nobody who knows better.
func (t *Table) takenIn(id, by string, to []string) []string {
	s := t.state()
	if g := s.Guises[id]; g.As == "" || !campaign.Goes(by, g.As) {
		return to
	}
	return slices.DeleteFunc(slices.Clone(to), func(who string) bool { return s.Beheld(who, id) == id })
}

// introducible refuses an introduction that is too long to sit beside a name, or
// gives away one that the party hasn't learnt.
func (t *Table) introducible(id, called string, a introArgs) error {
	if len([]rune(a.Known)) > maxKnown || len([]rune(a.Here)) > maxHere {
		return seat.Refuse("Keep known_for to %d letters and here_because to %d. They're shown beside the name.", maxKnown, maxHere)
	}
	if len([]rune(a.Seems)) > maxSeems {
		return seat.Refuse("Keep seems to a short sentence or two.")
	}
	name := t.fullName(id)
	if game.Outside(id) && !campaign.Named(called, name) && campaign.Named(a.Known+" "+a.Here+" "+a.Seems, name) {
		return seat.Refuse("The party knows them only as %q, so don't use the name %s.", called, name)
	}
	return nil
}

// introducedTo is whichever of the party an introduction is for: those named, or
// those there. Nobody else is told what's between the party and somebody.
func (t *Table) introducedTo(id string, names []string) []string {
	to := t.state().Beside(id)
	if len(names) > 0 {
		to, _ = t.party(names)
	}
	return slices.DeleteFunc(slices.Clone(to), game.Outside)
}

func (t *Table) introduced(id string, a introArgs, to []string) error {
	known, here, seems := strings.TrimSpace(a.Known), strings.TrimSpace(a.Here), strings.TrimSpace(a.Seems)
	if known == "" && here == "" && seems == "" {
		return nil
	}
	to = slices.DeleteFunc(perceiving(t.state(), to, "", ""), func(other string) bool { return other == id })
	if len(to) == 0 {
		return nil
	}
	now := game.Event{Kind: game.Introduced, Actor: game.GM, Who: []string{id}, Text: known, Here: here, Seems: seems, SeenBy: withGM(to)}
	if t.alreadySaid(now) {
		return nil
	}
	_, err := t.write(now)
	return err
}

// alreadySaid is whether the last introduction of somebody said this to all the
// same people.
func (t *Table) alreadySaid(now game.Event) bool {
	for _, e := range slices.Backward(t.Log.Events()) {
		if e.Kind == game.Introduced && slices.Equal(e.Who, now.Who) {
			return e.Text == now.Text && e.Here == now.Here && e.Seems == now.Seems && !slices.ContainsFunc(now.SeenBy, func(id string) bool { return !e.Witnessed(id) })
		}
	}
	return false
}

func (t *Table) aim(_ *turn, a aimArgs) (string, error) {
	if err := needs(a.What); err != nil {
		return "", err
	}
	if len([]rune(a.What)) > maxAim {
		return "", seat.Refuse("Keep it to one plain sentence, of at most %d letters.", maxAim)
	}
	ids := t.state().Present()
	if len(a.Who) > 0 {
		var err error
		if ids, err = t.party(a.Who); err != nil {
			return "", err
		}
	}
	return t.record(game.Event{Kind: game.Aimed, Actor: game.GM, Who: ids, Text: strings.TrimSpace(a.What), SeenBy: withGM(ids)}, "They'll remember.")
}

// oriented refuses to give people a turn while there's something about where they
// are, who they're with or what they're doing that nobody has told them. It says
// everything that's missing at once.
func (t *Table) oriented(ids ...string) error {
	missing := slices.DeleteFunc(append([]string{t.blank(ids), t.aimless(ids)}, t.strangers(ids)...), func(s string) bool { return s == "" })
	if len(missing) == 0 {
		return nil
	}
	return seat.Refuse("%s\nThen do this again.", strings.Join(missing, "\n"))
}

// unopened refuses to have anything happen in a scene that has begun without
// anybody being told how it opens.
func (t *Table) unopened() error {
	for _, e := range slices.Backward(t.Log.Events()) {
		switch e.Kind {
		case game.Narration:
			return nil
		case game.Beat:
			return seat.Refusal("This scene hasn't opened yet. Use narrate first, so that whoever is watching knows where this is and what's going on.")
		}
	}
	return nil
}

func (t *Table) aimless(ids []string) string {
	s := t.state()
	lost := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !t.Campaign.InParty(id) || s.Aims[id].Fresh })
	if len(lost) == 0 || s.Past == game.Telling {
		return ""
	}
	return fmt.Sprintf("Nobody has said what %s would be trying to do in this scene. Use aim, even if it's the same as before.", strings.Join(t.names(lost), " or "))
}

// strangers is everyone who needs introducing: whoever the party members among
// these can see without knowing who they are, and any of these about to show
// themselves.
func (t *Table) strangers(ids []string) []string {
	var lines []string
	for _, id := range t.strangersAmong(ids) {
		lines = append(lines, fmt.Sprintf("Not everybody there has been told who %q is. Use introduce.", t.name(id)))
	}
	return lines
}

func (t *Table) strangersAmong(ids []string) []string {
	s := t.state()
	var all []string
	meet := func(viewer, other string) {
		met := slices.Contains(t.Campaign.Starting, other) || t.known(viewer).About[other].Known != ""
		if !met && !s.Senseless(viewer) && !slices.Contains(all, other) {
			all = append(all, other)
		}
	}
	for _, id := range ids {
		beside := s.Beside(id)
		if game.Outside(id) {
			for _, viewer := range beside {
				if t.Campaign.InParty(viewer) {
					meet(viewer, id)
				}
			}
			continue
		}
		for _, other := range t.noticed(id, beside) {
			meet(id, other)
		}
	}
	return all
}

// aims reminds the GM what everyone has been told they're trying to do.
func (t *Table) aims(s game.State) []string {
	var aims []string
	whose := map[string][]string{}
	for _, id := range s.Present() {
		if a := s.Aims[id].What; a != "" {
			aims = append(aims, a)
			whose[a] = append(whose[a], t.name(id))
		}
	}
	var lines []string
	for _, a := range slices.Compact(aims) {
		if who := whose[a]; len(who) > 0 {
			lines = append(lines, fmt.Sprintf("What %s has been told they're trying to do: %s", strings.Join(who, ", "), a))
			delete(whose, a)
		}
	}
	return lines
}

// bearings is what somebody is trying to do, as their turn starts.
func (t *Table) bearings(id string) string {
	a := t.state().Aims[id].What
	if a == "" {
		return ""
	}
	if t.heard.again(id, "aim", a) {
		return "What's in front of you is as you were last told, and how you deal with it is still up to you.\n\n"
	}
	return inFront(a) + "\n\n"
}

func inFront(aim string) string {
	return "What's in front of you, though how you deal with it is up to you: " + aim
}

func (t *Table) tellFooting(to string, e game.Event) string {
	if e.Kind == game.Aimed {
		if to != game.GM {
			return "" // they're told on each turn
		}
		return fmt.Sprintf("[What %s would be trying to do] %s", strings.Join(t.names(e.Who), ", "), e.Text)
	}
	return fmt.Sprintf("[Who %s is] %s", t.name(e.Who[0]), introduction(game.About{Known: e.Text, Here: e.Here, Seems: e.Seems}))
}

// introduction is all that somebody was told of another in one go.
func introduction(a game.About) string {
	parts := []string{a.Known}
	if a.Here != "" {
		parts = append(parts, "Here because: "+a.Here)
	}
	if a.Seems != "" {
		parts = append(parts, "How they seem to you: "+a.Seems)
	}
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), ". ")
}
