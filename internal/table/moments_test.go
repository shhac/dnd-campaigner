package table

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/overhear"
)

type easel struct {
	mu     sync.Mutex
	drawn  []art.Moment
	broken bool
}

func (e *easel) draw(_ context.Context, _ int, m art.Moment) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.drawn = append(e.drawn, m)
	if e.broken {
		return "", errors.New("no paint")
	}
	return "1.webp", nil
}

func pictured(log *game.Log) (all []game.Event) {
	for _, e := range log.Events() {
		if e.Kind == game.Pictured {
			all = append(all, e)
		}
	}
	return all
}

// oneTurn is a session in which the GM does something on their first turn, and
// ends the scene on the next.
func oneTurn(gm func(use call)) script {
	return func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who != game.GM:
			use("say", m{"text": "I did it. I burnt the map."})
		case turn == 1:
			gm(use)
			use("hand_over", handTo("Ossara"))
		default:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	}
}

func TestAMomentIsDrawnForThoseWhoSawIt(t *testing.T) {
	log, hand := openLog(t), &easel{}
	var answers []string
	table := ember(t, log, 1, newFake(t, oneTurn(func(use call) {
		all := []string{"everyone"}
		picture := func(words, what string, who ...string) {
			answers = append(answers, use("illustrate", m{"words": words, "what": what, "who": who}))
		}
		use("condition", m{"who": "Lasinne", "condition": "blinded", "to": all})
		use("narrate", m{"text": "It smells of rain.", "to": []string{"Lasinne"}}) // so that somebody has missed something
		use("enter", m{"who": "Currodze", "as": "the woman at the crates", "brief": "Hide."})
		use("narrate", m{"text": "The bell falls. Dust fills the square.", "to": all})
		picture("The bell rises.", "A bell.", "Ossara")
		picture("The bell falls.", "A bell, and a woman watching.", "Ossara", "the woman at the crates")
		use("introduce", m{"who": "the woman at the crates", "known_for": "She mends nets.", "to": []string{"Ossara", "Verdakho", "Drakkenne"}})
		use("narrate", m{"text": "A woman steps out.", "to": all})
		picture("The bell falls.", "A bell, and a woman watching.", "Ossara", "the woman at the crates")
		picture("The bell falls.", "The duke's bell.", "Ossara")
		picture("The bell falls.", "A bell comes down.", "Ossara", "Verdakho")
		picture("The bell falls.", "A bell comes down.", "Ossara")
		use("move", m{"who": []string{"Drakkenne"}, "place": "the mill"})
		use("narrate", m{"text": "The wheel turns.", "to": []string{"Drakkenne"}})
		picture("The wheel turns.", "A wheel.", "Drakkenne")
		picture("A woman steps out.", "A woman.", "Ossara", "the woman at the crates")
		use("narrate", m{"text": "The rain stops.", "to": []string{"Ossara"}})
		picture("The rain stops.", "A wet square.", "Ossara")
	})))
	table.DrawMoment = hand.draw
	table.Overhear = func(_ context.Context, _ []string, _, passage string) (overhear.Slip, bool) {
		return overhear.Slip{Who: "Ossara", Words: "the duke's bell"}, strings.Contains(passage, "duke")
	}
	play(t, table)
	for i, want := range []string{"None of the party", "Not everybody", "Not everybody", "", "being drawn. Carry on", "being drawn already", "Play hasn't got to them", "being drawn", "2 pictures"} {
		if i >= len(answers) || !strings.Contains(answers[i], want) {
			t.Fatalf("answer %d isn't about %q: %q", i, want, answers)
		}
	}
	got := pictured(log)
	if len(got) != 2 || got[0].Look != "1.webp" {
		t.Fatalf("recorded %+v", got)
	}
	bell := got[slices.IndexFunc(got, func(e game.Event) bool { return e.Text == "The bell falls." })]
	if bell.Witnessed("lasinne") || !bell.Witnessed("ossara") || !bell.Witnessed(game.GM) {
		t.Errorf("the picture went to %v", bell.SeenBy)
	}
	i := slices.IndexFunc(hand.drawn, func(m art.Moment) bool { return m.What == "A bell comes down." })
	if i < 0 || len(hand.drawn[i].Who) != 2 || hand.drawn[i].Who[0].Looks == "" || hand.drawn[i].Light != game.Day {
		t.Errorf("drawn from %+v", hand.drawn)
	}
}

func TestAMomentThatCannotBeDrawnIsLeftOut(t *testing.T) {
	log, hand := openLog(t), &easel{broken: true}
	table := ember(t, log, 1, newFake(t, oneTurn(func(use call) {
		use("narrate", m{"text": "The bell falls.", "to": []string{"everyone"}})
		use("illustrate", m{"words": "The bell falls.", "what": "A bell.", "who": []string{"Ossara"}})
	})))
	table.DrawMoment = hand.draw
	play(t, table)
	if len(hand.drawn) != 1 || len(pictured(log)) != 0 {
		t.Errorf("drew %d and recorded %d", len(hand.drawn), len(pictured(log)))
	}
}

func TestNobodyIsAskedForPicturesThatCannotBeDrawn(t *testing.T) {
	table := ember(t, openLog(t), 1, newFake(t, nil))
	if tools := table.momentTools(); len(tools) != 0 {
		t.Errorf("offered %d", len(tools))
	}
}

// Somebody made up in play can be given pictures of their own afterwards. They're
// then shown by those, even in a game that chose an extra for them.
func TestSomebodyWithTheirOwnPicturesIsDrawnFromThem(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	table := ember(t, openLog(t), 1, newFake(t, nil))
	table.Gallery = gallery
	own, ok := gallery.Of("verdakho", art.Usual, art.Neutral)
	if !ok {
		t.Fatal("nobody is planted with pictures")
	}
	got := table.sitter("verdakho", game.State{Faces: map[string]string{"verdakho": "extras/1"}, Wearing: map[string]string{}})
	if got.Picture != own.File {
		t.Errorf("drawn from %q", got.Picture)
	}
}
