package table

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

func TestClothesChangedOutOfSightShowWhenTheyMeetAgain(t *testing.T) {
	dir := planted(t)
	gallery, err := art.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	log := openLog(t)
	both := []string{"verdakho", "ossara"}
	record := func(e game.Event) {
		t.Helper()
		if _, err := log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	opened := func() (page *web.Server, ossaras openPage, verdakho string) {
		t.Helper()
		page, err := web.Start(web.Config{Campaign: load(t, dir), Gallery: gallery, Theme: theme(t), Scenes: 1, Events: log.Events, Finished: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { page.Close() })
		_, table := look(t, page.URL()+"events")
		for _, eyes := range table.Eyes {
			switch eyes.Name {
			case "Ossara":
				_, ossaras = look(t, page.URL()+"events?as="+eyes.ID)
			case "Verdakho":
				verdakho = eyes.ID
			}
		}
		return page, ossaras, verdakho
	}
	seenIn := func(p openPage, id string) (looks []string) {
		for _, l := range p.Lines {
			for _, m := range l.Met {
				if m.ID == id {
					looks = append(looks, m.Look)
				}
			}
		}
		return slices.Compact(looks)
	}
	status := func(address string) int {
		t.Helper()
		answer, err := http.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		answer.Body.Close()
		return answer.StatusCode
	}

	record(game.Event{Kind: game.Session, Who: both, SeenBy: withGM(both)})
	record(game.Event{Kind: game.Arrival, Who: both, Place: "the inn", SeenBy: withGM(both)})
	record(game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(both)})
	record(game.Event{Kind: game.Move, Who: both[:1], Place: "the stair", SeenBy: withGM(both[:1])}) // Ossara hasn't noticed
	record(game.Event{Kind: game.Dress, Actor: "verdakho", Who: both[:1], Look: "garb-secret", Text: "dressed for a test", SeenBy: withGM(both[:1])})
	record(game.Event{Kind: game.Speech, Actor: "ossara", Text: "Quiet tonight.", SeenBy: []string{game.GM, "ossara"}})
	page, ossaras, verdakho := opened()
	if got := seenIn(ossaras, verdakho); !slices.Equal(got, []string{art.Usual}) {
		t.Errorf("while they were apart Ossara saw Verdakho in %q", got)
	}
	if got := status(page.URL() + "art/" + ossaras.Page + "/" + verdakho + "/garb-secret/neutral"); got != http.StatusNotFound {
		t.Errorf("Ossara was given a picture of clothes she hasn't seen: %d", got)
	}

	record(game.Event{Kind: game.Move, Who: both[:1], Place: "the inn", SeenBy: withGM(both[:1])})
	record(game.Event{Kind: game.Narration, Actor: game.GM, Text: "He's back.", SeenBy: withGM(both)})
	page, ossaras, verdakho = opened()
	if got := seenIn(ossaras, verdakho); !slices.Equal(got, []string{art.Usual, "garb-secret"}) {
		t.Errorf("once they met again Ossara had seen Verdakho in %q", got)
	}
	for _, look := range []string{art.Usual, "garb-secret"} { // older lines still show the first
		if got := status(page.URL() + "art/" + ossaras.Page + "/" + verdakho + "/" + look + "/neutral"); got != http.StatusOK {
			t.Errorf("no picture of Verdakho in %s: %d", look, got)
		}
	}
}

func TestPeopleChangeTheirClothes(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	var briefing, ossara string
	var refused []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == "Verdakho":
			use("wear", m{"outfit": "garb-open"})
			refused = append(refused, use("wear", m{"outfit": "garb-open"}))
		case who == "Ossara":
			ossara += told
			use("pass", m{})
		case who != game.GM:
			use("pass", m{})
		case turn == 1:
			refused = append(refused, use("dress", m{"who": []string{"Verdakho", "Tsveri"}, "outfit": "garb-open"}), use("dress", m{"who": []string{"Ossara"}, "outfit": "garb-open"}))
			use("hand_over", handTo("Verdakho", "Ossara"))
		default:
			briefing += told
			use("dress", m{"who": []string{"Verdakho"}, "outfit": "usual"})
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
	for i, want := range []string{"Tsveri", "Ossara has nothing like that. They have: usual", "wearing that already"} {
		if i >= len(refused) || !strings.Contains(refused[i], want) {
			t.Errorf("mistakes were answered with %q, want %q", refused, want)
		}
	}
	if want := "Verdakho is in <<garb-open="; !strings.Contains(ossara, want) {
		t.Errorf("Ossara wasn't reminded what Verdakho has on: %s", ossara)
	}
	if want := "Not in their usual clothes: Verdakho, dressed for a test."; !strings.Contains(briefing, want) {
		t.Errorf("the GM wasn't told %q in: %s", want, briefing)
	}
	if got := game.Replay(log.Events()).Wearing["verdakho"]; got != art.Usual {
		t.Errorf("Verdakho ended up in %q", got)
	}
}
