package table

import (
	"context"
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
	opened := func() (page *web.Solo, ossaras openPage, verdakho string) {
		t.Helper()
		page = serve(t, web.Config{Campaign: load(t, dir), Gallery: gallery, Theme: theme(t), Events: log.Events, Finished: true})
		_, table := look(t, page.URL()+"events")
		for _, eyes := range table.Live.Eyes {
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
	play(t, table)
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

// Nobody need own what they put on, and whoever is there sees it. Their picture
// stays as it was, unless the owner wants such things drawn.
func TestAnythingCanBeWorn(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	table := opened(t, placedAt("lasinne", "the well"))
	table.Gallery = gallery
	wear := func(a wearArgs) string {
		t.Helper()
		if answer, err := table.wear(&turn{who: "verdakho"}, "verdakho", a); err != nil {
			return err.Error()
		} else {
			return answer
		}
	}
	for _, c := range []struct {
		wearArgs
		says, look, clad string
	}{
		{wearArgs{Outfit: "garb-open"}, "Changed.", "garb-open", ""},
		{wearArgs{Into: "wearing a borrowed  oilskin."}, "Changed.", "garb-open", "a borrowed oilskin"},
		{wearArgs{Into: "A borrowed oilskin"}, "wearing that already", "garb-open", "a borrowed oilskin"},
		{wearArgs{}, "Say what goes on", "garb-open", "a borrowed oilskin"},
		{wearArgs{Into: strings.Repeat("a hat ", 40)}, "in a few words", "garb-open", "a borrowed oilskin"},
		{wearArgs{Outfit: "ballgown"}, "Use into for anything else", "garb-open", "a borrowed oilskin"},
		{wearArgs{Outfit: "garb-open"}, "Changed.", "garb-open", ""},
		{wearArgs{Into: "a sack"}, "Changed.", "garb-open", "a sack"},
	} {
		if got := wear(c.wearArgs); !strings.Contains(got, c.says) {
			t.Errorf("%+v: %s", c.wearArgs, got)
		}
		if s := table.state(); s.Wearing["verdakho"] != c.look || s.Clad["verdakho"] != c.clad {
			t.Errorf("%+v: drawn in %q, and wearing %q", c.wearArgs, s.Wearing["verdakho"], s.Clad["verdakho"])
		}
	}
	last := table.Log.Events()[len(table.Log.Events())-1]
	if told := table.tell("ossara", last); !strings.Contains(told, "Verdakho is now wearing a sack") || last.Witnessed("lasinne") {
		t.Errorf("Ossara was told %q, and Lasinne at the well: %v", told, last.Witnessed("lasinne"))
	}
	for id, want := range map[string]bool{"ossara": true, "lasinne": false} {
		if got := strings.Contains(table.clothes(id), "Verdakho is in a sack"); got != want {
			t.Errorf("%s is reminded: %v", id, got)
		}
	}
	if odd := table.oddlyDressed([]string{"verdakho"}); !strings.Contains(odd, "Verdakho, wearing a sack") {
		t.Errorf("the GM is told %q", odd)
	}
}

// Somebody who came unnoticed isn't given away by what they have on.
func TestClothesDontGiveAwayWhoIsThere(t *testing.T) {
	unnoticed := wren
	unnoticed.Unnoticed = []string{"ossara"}
	table := opened(t, unnoticed, game.Event{Kind: game.Dress, Actor: game.GM, Who: []string{wrenID}, Clad: "a sack", SeenBy: withGM([]string{wrenID})})
	if got := table.clothes("ossara"); got != "" {
		t.Errorf("Ossara was told %q", got)
	}
	if got := table.clothes(wrenID); !strings.Contains(got, "You're in a sack") {
		t.Errorf("Wren was told %q", got)
	}
}

func TestClothesAreDrawnOnlyIfTheOwnerWantsThat(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	table := opened(t)
	table.Gallery = gallery
	wear := func(clad string) {
		t.Helper()
		if err := table.change(&turn{}, "verdakho", []string{"verdakho"}, wearArgs{Into: clad}); err != nil {
			t.Fatal(err)
		}
	}
	wear("a sack")
	if len(table.portraits.sewn) != 0 {
		t.Fatal("it was drawn unasked")
	}
	var asked []art.Fitting
	table.life = t.Context()
	table.DrawOutfit = func(_ context.Context, f art.Fitting) error { asked = append(asked, f); return nil }
	hang := func() {
		t.Helper()
		if err := (<-table.studio.done)(); err != nil {
			t.Fatal(err)
		}
	}
	wear("a blue gown")
	hang()
	drawn := table.state().Wearing["verdakho"]
	if len(asked) != 1 || asked[0].Face != "party/verdakho" || asked[0].Clothes != "a blue gown" || asked[0].Look != drawn || !strings.HasPrefix(drawn, art.Worn) {
		t.Fatalf("they're drawn in %q, from %+v", drawn, asked)
	}
	last := table.Log.Events()[len(table.Log.Events())-1]
	if last.Kind != game.Fitted || len(last.SeenBy) != 1 {
		t.Errorf("who was told of it: %+v", last)
	}
	wear("a red coat")
	if err := table.change(&turn{}, "verdakho", []string{"verdakho"}, wearArgs{Outfit: "garb-open"}); err != nil {
		t.Fatal(err)
	}
	hang()
	if got := table.state().Wearing["verdakho"]; got != "garb-open" {
		t.Errorf("once the coat they've taken off is drawn, they're shown in %q", got)
	}
	wear("a sack")
	hang()
	wear("a blue gown")
	if got := table.state().Wearing["verdakho"]; got != drawn || len(asked) != 3 {
		t.Errorf("in the gown again they're shown in %q, after %d drawings", got, len(asked))
	}
	wear("a fourth thing")
	if len(table.portraits.sewn) != maxSewn {
		t.Errorf("%d were drawn in one session", len(table.portraits.sewn))
	}
}
