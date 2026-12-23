package table

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// stocked is a gallery with only these extras in it, whose pictures say which
// they are.
func stocked(t *testing.T, extras map[string]map[string]string) art.Gallery {
	t.Helper()
	dir := t.TempDir()
	for id, shows := range extras {
		shelve(t, filepath.Join(dir, "art", "extras"), id, shows)
	}
	gallery, err := art.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return gallery
}

func shelve(t *testing.T, extras, id string, shows map[string]string) {
	t.Helper()
	folder := filepath.Join(extras, id, art.Usual)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Error(err)
	}
	tags, _ := json.Marshal(m{"who": id, "look": art.Usual, "mood": art.Neutral, "shows": shows, "head": m{"x": .5, "top": .1}, "approved": true})
	for name, text := range map[string][]byte{"neutral.json": tags, "neutral.webp": []byte("<<extra " + id + ">>")} {
		if err := os.WriteFile(filepath.Join(folder, name), text, 0o600); err != nil {
			t.Error(err)
		}
	}
}

// stranger is what the GM says of an old lamplighter, tall and stooped.
func stranger(who, as string, more m) m {
	looks := m{"people": "Human", "sex": "man", "age": "old", "build": "Tall and stooped", "hair": "white", "skin": "pale", "clothes": "a long grey coat"}
	for k, v := range more {
		looks[k] = v
	}
	return m{"who": who, "as": as, "brief": "You want your share.", "looks": looks}
}

func TestAStrangerGetsThePictureOfSomeoneLikeThem(t *testing.T) {
	gallery := stocked(t, map[string]map[string]string{
		"01": {"kind": "human man", "age": "old", "build": "tall, stooped", "clothes": "long grey coat", "carrying": "a lantern"},
		"02": {"kind": "human man", "age": "old", "build": "stout", "clothes": "white apron", "marks": "a wooden leg"},
		"03": {"kind": "human woman", "age": "old", "build": "tall, stooped", "clothes": "long grey coat"},
		"04": {"kind": "dwarf man", "age": "old", "build": "tall, stooped", "clothes": "long grey coat"},
	})
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Pell":
			use("say", m{"text": "Evening."})
		case who == "Brack":
			use("say", m{"text": "Morning."})
		case who == game.GM && turn == 1:
			if refused := use("enter", m{"who": "Pell", "as": "the lamplighter", "brief": "You want your share."}); !strings.Contains(refused, "how they look") {
				t.Errorf("nobody asked what a stranger looks like: %s", refused)
			}
			if refused := use("enter", stranger("Pell", "the lamplighter", m{"clothes": "a coat with Pell sewn on it"})); !strings.Contains(refused, "see a name") {
				t.Errorf("a name was let into what a stranger can see: %s", refused)
			}
			if got := use("enter", stranger("Pell", "the lamplighter", nil)); !strings.Contains(got, "carrying a lantern") {
				t.Errorf("the GM wasn't told what the picture shows: %s", got)
			}
			use("cue", m{"who": "Pell", "prompt": "They look up."})
			// The same looks again: the only one who fits has been somebody else.
			if got := use("enter", stranger("Brack", "the other lamplighter", nil)); strings.Contains(got, "players see") || !strings.Contains(got, "extras/02") {
				t.Errorf("a second person got a picture, or wasn't offered one: %s", got)
			}
			if refused := use("enter", m{"who": "Brack", "picture": "extras/01"}); !strings.Contains(refused, "already been someone else") {
				t.Errorf("one picture was two people: %s", refused)
			}
			if got := use("enter", stranger("Dunn", "the beggar", m{"striking": "no arms"})); strings.Contains(got, "picture") {
				t.Errorf("somebody striking was given an ordinary picture: %s", got)
			}
			if got := use("enter", m{"who": "Brack", "picture": "extras/02"}); !strings.Contains(got, "wooden leg") {
				t.Errorf("the GM couldn't choose: %s", got)
			}
			use("exit", m{"who": "Pell"})
			use("enter", m{"who": "Pell", "as": "the lamplighter", "brief": "You are back."})
			use("cue", m{"who": "Brack", "prompt": "They look at you."})
			use("hand_over", handTo("Ossara"))
		case who == game.GM:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Gallery = gallery
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if given := fake.given["Pell"].String(); !strings.Contains(given, "How you look: old human man; tall, stooped; wearing long grey coat") {
		t.Errorf("nobody told Pell how they look:\n%s", given)
	}
	if faces := table.state().Faces; faces["cast/pell"] != "extras/01" || faces["cast/brack"] != "extras/02" || faces["cast/dunn"] != "" {
		t.Errorf("the wrong faces: %v", faces)
	}

	page, err := web.Start(web.Config{Campaign: table.Campaign, Gallery: gallery, Theme: theme(t), Scenes: 1, Events: log.Events, Finished: true})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	sent, all := look(t, page.URL()+"events")
	if strings.Contains(sent, "extras") {
		t.Error("the page was told that a picture is a stock one")
	}
	for text, want := range map[string]string{"Evening.": "<<extra 01>>", "Morning.": "<<extra 02>>"} {
		for _, l := range all.Lines {
			if len(l.Text) > 0 && l.Text[0].T == text {
				if got := fetch(t, page.URL()+"art/"+all.Page+"/"+l.From+"/usual/neutral"); got != want {
					t.Errorf("whoever said %q is shown as %s", text, got)
				}
			}
		}
	}
}

// Sharing a build and a colour of hair isn't enough to be taken for somebody.
func TestADifferentTradeIsNotAMatch(t *testing.T) {
	gallery := stocked(t, map[string]map[string]string{"01": {"kind": "human man", "age": "old", "build": "tall, stooped", "hair": "white", "clothes": "ink-stained robe"}})
	ids, close := gallery.Suiting(art.Looks{People: "human", Sex: "man", Age: "old", Build: "tall and stooped", Hair: "white", Skin: "pale", Clothes: "a sailor's jersey"}, func(string) bool { return false })
	if len(ids) != 1 || close != 0 {
		t.Errorf("offered %v, %d of them unasked", ids, close)
	}
}

// When the GM turns a picture down, the person is drawn as they were described.
func TestSomeoneWhosePictureIsTurnedDownIsDrawn(t *testing.T) {
	asked := make(chan art.Looks, 1)
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) || who != game.GM {
			return nil
		}
		if turn == 1 {
			use("enter", stranger("Pell", "the lamplighter", nil))
			use("enter", m{"who": "Pell", "picture": game.Unlike})
			use("hand_over", handTo("Ossara"))
			return nil
		}
		use("end_beat", m{"summary": "Done."})
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	table.Gallery = stocked(t, map[string]map[string]string{"01": {"kind": "human man", "age": "old", "build": "tall, stooped", "clothes": "long grey coat"}})
	table.Draw = func(_ context.Context, looks art.Looks) (string, error) {
		asked <- looks
		return "", context.Canceled
	}
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case looks := <-asked:
		if looks.Clothes != "a long grey coat" {
			t.Errorf("drawn from the wrong description: %+v", looks)
		}
	case <-time.After(5 * time.Second):
		t.Error("nobody was asked to draw them")
	}
}

func TestSomeoneNoPictureSuitsHasNone(t *testing.T) {
	var got string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) || who != game.GM {
			return nil
		}
		if turn == 1 {
			use("enter", stranger("Pell", "the lamplighter", nil))
			got = use("enter", m{"who": "Pell", "picture": game.Unlike})
			use("hand_over", handTo("Ossara"))
			return nil
		}
		use("end_beat", m{"summary": "Done."})
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	table.Gallery = stocked(t, map[string]map[string]string{"01": {"kind": "human man", "age": "old", "build": "tall, stooped", "clothes": "long grey coat"}})
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if face := table.state().Faces["cast/pell"]; face != "" || !strings.Contains(got, "No picture") {
		t.Errorf("still shown as %q: %s", face, got)
	}
}

// While somebody is drawn, play goes on without their picture. It turns up later
// on the page of someone who has met them.
func TestAStrangerIsDrawnWhilePlayGoesOn(t *testing.T) {
	gallery := stocked(t, nil)
	stock := t.TempDir()
	drawing, answered := make(chan struct{}), false
	draw := func(ctx context.Context, looks art.Looks) (string, error) {
		<-drawing // for as long as it takes
		shelve(t, filepath.Join(stock, "extras"), "77", looks.Shows())
		return "extras/77", gallery.Stock(stock)
	}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Pell":
			use("say", m{"text": "Evening."})
		case who == "Ossara" && !answered:
			answered = true
			use("say", m{"text": "Is that your ladder?"})
			close(drawing)
		case who == game.GM && turn == 1:
			use("enter", stranger("Pell", "the lamplighter", nil))
			use("cue", m{"who": "Pell", "prompt": "They look up."})
			use("hand_over", handTo("Ossara"))
		case who == game.GM:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Gallery, table.Draw = gallery, draw
	table.Hold = func(context.Context) error {
		for answered && len(table.portraits.done) == 0 && len(table.state().Faces) == 0 {
			time.Sleep(time.Millisecond) // reading, while the artist finishes
		}
		return nil
	}
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if faces := table.state().Faces; faces["cast/pell"] != "extras/77" {
		t.Fatalf("the picture was never put up: %v", faces)
	}
	page, err := web.Start(web.Config{Campaign: table.Campaign, Gallery: gallery, Theme: theme(t), Scenes: 1, Events: log.Events, Finished: true})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	_, all := look(t, page.URL()+"events")
	for _, l := range all.Lines {
		if len(l.Text) > 0 && l.Text[0].T == "Evening." {
			if got := fetch(t, page.URL()+"art/"+all.Page+"/"+l.From+"/usual/neutral"); got != "<<extra 77>>" {
				t.Errorf("they are shown as %s", got)
			}
		}
	}
}
