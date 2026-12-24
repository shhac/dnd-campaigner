package table

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

const (
	// maxMoments is how many moments one session may have drawn, so that they stay
	// the big ones.
	maxMoments = 2
	maxInPlate = 5
	maxPlate   = 400
	maxCaption = 160
	// maxDrying is how long the end of a session waits for a picture of it.
	maxDrying = 90 * time.Second
)

// plates are the pictures of moments being drawn while play goes on.
type plates struct {
	asked map[int]bool // the events they're of
	left  int          // how many aren't finished
	done  chan plate
}

type plate struct {
	of       game.Event
	caption  string
	picture  string // nothing, if it couldn't be drawn
	seenBy   []string
	problems error
}

func newPlates() plates {
	return plates{asked: map[int]bool{}, done: make(chan plate, maxMoments)}
}

type illustrateArgs struct {
	Words string   `json:"words"`
	What  string   `json:"what"`
	Who   []string `json:"who"`
}

func (t *Table) momentTools() []seat.Tool {
	if t.DrawMoment == nil {
		return nil
	}
	return []seat.Tool{seat.NewTool("illustrate", "Have a picture drawn of a moment that has just been played, for the people who saw it. It's for the biggest there are, two in a session at most: somebody owns up, is taken away, is lost or is saved. Use it straight after the moment, then carry on: nothing waits for it.",
		seat.Object(
			seat.Text("words", "The line that it goes with, word for word from what was just told, said or done. It's printed under the picture, so choose the part that matters."),
			seat.Text("what", "What a picture of it shows, in one or two sentences: who is doing what, and how they look doing it. Only what those who saw it could see, with nothing anyone thinks, knows or says."),
			seat.List("who", "Everyone to be seen in it, at most five.")),
		vetted(t, t.illustrated, gmTool(t, t.illustrate)))}
}

// scene is when and where a moment was, and who saw it.
type scene struct {
	of     game.Event
	before []game.Event // everything up to it
	then   game.State
	place  string
	seenBy []string
}

// sceneOf finds a moment by its words. Whoever only heard it from elsewhere, or
// couldn't see, gets no picture of it.
func (t *Table) sceneOf(words string) (scene, bool) {
	events := t.Log.Events()
	from := len(events) - len(t.thisSession())
	for i, e := range slices.Backward(events) {
		if i < from {
			break
		}
		switch e.Kind {
		case game.Narration, game.Speech, game.Action, game.Attempt:
		default:
			continue
		}
		if !quotes(e.Text, words) {
			continue
		}
		s := scene{of: e, before: events[:i+1], then: game.Replay(events[:i+1])}
		saw := slices.DeleteFunc(slices.Clone(e.SeenBy), func(id string) bool { return !t.Campaign.InParty(id) })
		s.place, _ = s.then.Where(e.Actor)
		if e.Actor == game.GM && len(saw) > 0 {
			s.place, _ = s.then.Where(saw[0])
		}
		there := perceiving(s.then, s.then.Company(s.place), e.Actor, game.Blinded)
		s.seenBy = slices.DeleteFunc(saw, func(id string) bool { return !slices.Contains(there, id) })
		return s, len(s.seenBy) > 0
	}
	return scene{}, false
}

func (t *Table) illustrated(a illustrateArgs) []passage {
	s, ok := t.sceneOf(a.Words)
	if !ok {
		return nil
	}
	return []passage{{text: a.What, to: s.seenBy}}
}

func (t *Table) illustrate(_ *turn, a illustrateArgs) (string, error) {
	s, ok := t.sceneOf(a.Words)
	words, what := strings.TrimSpace(game.Unquoted(a.Words)), strings.TrimSpace(a.What)
	switch {
	case t.drawnSoFar() >= maxMoments:
		return "", seat.Refuse("This session has had its %d pictures. Carry on.", maxMoments)
	case !ok && t.untold(a.Words):
		return "", seat.Refuse("Play hasn't got to them yet, so nobody has been told that. Have it drawn once they have.")
	case !ok:
		return "", seat.Refuse("None of the party saw anything in those words this session. Give them just as they were told, said or done.")
	case t.plates.asked[s.of.Seq]:
		return "It's being drawn already.", nil
	case len([]rune(words)) > maxCaption:
		return "", seat.Refuse("Give only the part of it that matters, up to %d letters.", maxCaption)
	case needs(what) != nil:
		return "", needs(what)
	case len([]rune(what)) > maxPlate:
		return "", seat.Refuse("Say what's in it in one or two sentences.")
	case len(a.Who) == 0 || len(a.Who) > maxInPlate:
		return "", seat.Refuse("Name everyone to be seen in it, at most %d.", maxInPlate)
	}
	m := art.Moment{What: what, Like: s.then.Sights[s.place].Open, Light: cmp.Or(s.then.Light, game.Day)}
	for _, name := range a.Who {
		id, ok := t.find(name)
		if !ok || !t.plainlyThere(id, s) {
			return "", seat.Refuse("Not everybody who saw it could have seen %s there. Leave them out.", name)
		}
		m.Who = append(m.Who, t.sitter(id, s.then))
	}
	if p, light, shown := t.Gallery.Shown(s.place, s.then.Scenery(s.place)); shown {
		m.Place = p.File(light)
	}
	t.sketch(plate{of: s.of, caption: words, seenBy: withGM(s.seenBy)}, m)
	return "It's being drawn. Carry on: nobody waits for it.", nil
}

// plainlyThere is whether everyone who saw a moment knew that somebody was there.
// Having noticed them since isn't enough, or the picture would say they had been.
func (t *Table) plainlyThere(id string, s scene) bool {
	if !slices.Contains(s.then.Company(s.place), id) && !slices.Contains(s.then.Dead, id) {
		return false
	}
	return !slices.ContainsFunc(s.seenBy, func(viewer string) bool {
		return viewer != id && len(noticedBy(viewer, []string{id}, s.before)) == 0
	})
}

// sitter is how somebody looked at the time.
func (t *Table) sitter(id string, then game.State) art.Sitter {
	s := art.Sitter{Name: t.name(id), Looks: t.Campaign.Appearance(id).Text}
	face, look := cmp.Or(then.Faces[id], id), wearing(then, id)
	if then.Past == game.Telling && then.Wearing[id] == "" {
		look = art.Before
	}
	for _, one := range []string{look, art.Usual} {
		if p, ok := t.Gallery.Of(face, one, art.Neutral); ok {
			s.Picture = p.File
			break
		}
	}
	if looks, ok := t.portraits.looks[id]; ok && s.Looks == "" {
		s.Looks = art.Describe(looks.Shows())
	}
	return s
}

// drawnSoFar counts those that are still being drawn, too.
func (t *Table) drawnSoFar() int {
	n := len(t.plates.asked)
	for _, e := range t.thisSession() {
		if e.Kind == game.Pictured && !t.plates.asked[e.Settle] {
			n++
		}
	}
	return n
}

func (t *Table) sketch(p plate, m art.Moment) {
	t.plates.asked[p.of.Seq] = true
	t.plates.left++
	go func(ctx context.Context) {
		p.picture, p.problems = t.DrawMoment(ctx, p.of.Seq, m)
		t.plates.done <- p
	}(t.life)
}

// bind puts a finished picture with the moment it's of.
func (t *Table) bind(p plate) error {
	t.plates.left--
	if p.problems != nil {
		if t.life.Err() == nil {
			t.Status("a moment couldn't be drawn: " + p.problems.Error())
		}
		return nil
	}
	_, err := t.write(game.Event{Kind: game.Pictured, Actor: game.GM, Settle: p.of.Seq, Text: p.caption, Look: p.picture, SeenBy: p.seenBy})
	return err
}

// dry waits a while for the pictures of a session that is about to close.
func (t *Table) dry(ctx context.Context) error {
	late := time.After(maxDrying)
	for t.plates.left > 0 {
		t.Status("A picture is being finished")
		select {
		case p := <-t.plates.done:
			if err := t.bind(p); err != nil {
				return err
			}
		case <-late:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// worthDrawing asks the GM about a moment that they may not have thought of as
// one, since it's over before they know it.
func (t *Table) worthDrawing(s game.State) []string {
	if t.DrawMoment == nil || t.drawnSoFar() >= maxMoments {
		return nil
	}
	for _, e := range slices.Backward(t.thisSession()) {
		switch {
		case e.Kind == game.Prompt:
			return nil // the GM has had a turn since anything before this
		case e.Kind == game.Dying && slices.Contains(s.Dead, e.Actor):
			return []string{fmt.Sprintf("%s has just died. Once that has been told, have it drawn with illustrate.", t.name(e.Actor))}
		case e.Kind == game.Speech && len(e.Reveals) > 0 && len(e.Others()) > 0 && !t.plates.asked[e.Seq]:
			return []string{fmt.Sprintf("%s has just told somebody a secret of theirs. If it was one of the biggest moments of the session, have it drawn with illustrate.", t.name(e.Actor))}
		}
	}
	return nil
}
