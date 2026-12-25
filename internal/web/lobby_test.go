package web

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// counter is a menu that plays games that are over already.
type counter struct {
	t     *testing.T
	site  *Site
	asked []string
	no    error
}

func (c *counter) Shelves() ([]Shelf, error) {
	s := open(c.t, "the-dimming")
	return []Shelf{{Campaign: s.Campaign, Theme: s.Theme, Gallery: s.Gallery, Games: []Saved{{Game: game.Game{ID: "one"}}}}}, nil
}

func (c *counter) put(what string) error {
	c.asked = append(c.asked, what)
	if c.no != nil {
		return c.no
	}
	events := []game.Event{{Seq: 1, Kind: game.Narration, Text: "Rain."}}
	c.site.Show(New(Config{Campaign: open(c.t, "the-dimming").Campaign, Events: func() []game.Event { return events }}))
	return nil
}

func (c *counter) Start(id string, how Choices) error {
	if _, err := how.Over(game.DefaultSettings(), 3); err != nil {
		return err
	}
	return c.put("start " + id)
}
func (c *counter) Resume(id string, _ *Choices) error { return c.put("resume " + id) }
func (c *counter) Back(id string, _ int) error        { return c.put("back " + id) }
func (c *counter) PutAway(id string, _ bool) error    { c.asked = append(c.asked, "away "+id); return nil }
func (c *counter) Leave() error {
	c.asked = append(c.asked, "leave")
	c.site.Show(nil)
	return nil
}

func withMenu(t *testing.T) (*counter, *Solo) {
	t.Helper()
	c := &counter{t: t}
	site, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(site.Close)
	c.site = site
	return c, &Solo{Site: site}
}

func press(t *testing.T, s *Solo, body string) (int, string) {
	t.Helper()
	r, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, s.URL()+"menu", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://"+s.Address())
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	said, _ := io.ReadAll(answer.Body)
	return answer.StatusCode, string(said)
}

func get(t *testing.T, address string) (int, string) {
	t.Helper()
	answer, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	said, _ := io.ReadAll(answer.Body)
	return answer.StatusCode, string(said)
}

func TestOneAddressHasTheMenuAndThenTheGame(t *testing.T) {
	c, s := withMenu(t)
	if _, page := get(t, s.URL()); !strings.Contains(page, "menu.js") {
		t.Error("the address doesn't open on the menu")
	}
	if status, _ := get(t, s.URL()+"events"); status == http.StatusOK {
		t.Error("there are events with no game on")
	}
	if status, said := press(t, s, `{"do":"resume","game":"one"}`); status != http.StatusNoContent {
		t.Fatalf("going on with a game gave %d %s", status, said)
	}
	if _, page := get(t, s.URL()); !strings.Contains(page, "page.js") {
		t.Error("the game isn't at the same address")
	}
	_, run := get(t, s.URL()+"run")
	if status, _ := press(t, s, `{"do":"leave"}`); status != http.StatusGone {
		t.Error("a menu opened before the game was on can stop it")
	}
	if status, _ := press(t, s, `{"run":"`+run+`","do":"leave"}`); status != http.StatusNoContent {
		t.Error("a game can't be left from its own page")
	}
	if _, page := get(t, s.URL()); !strings.Contains(page, "menu.js") {
		t.Error("leaving a game doesn't come back to the menu")
	}
	if want := []string{"resume one", "leave"}; !slices.Equal(c.asked, want) {
		t.Errorf("asked for %v", c.asked)
	}
}

func TestLeavingTellsEveryPageThatIsOpen(t *testing.T) {
	_, s := withMenu(t)
	press(t, s, `{"do":"resume","game":"one"}`)
	answer, err := http.Get(s.URL() + "events")
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	_, run := get(t, s.URL()+"run")
	since := time.Now()
	press(t, s, `{"run":"`+run+`","do":"leave"}`)
	told, _ := io.ReadAll(answer.Body)
	if !strings.Contains(string(told), "event: gone") {
		t.Error("a page wasn't told that its game was put away")
	}
	if waited := time.Since(since); waited > 2*time.Second {
		t.Errorf("leaving took %s", waited)
	}
}

func TestTheMenuSaysWhyNot(t *testing.T) {
	c, s := withMenu(t)
	how := `{"beats":4,"gm":"claude:opus","players":"claude:opus","npcs":"claude:sonnet"}`
	for body, want := range map[string]int{
		`{"do":"start","campaign":"x"}`: http.StatusConflict,
		`{"do":"start","campaign":"x","how":{"beats":99,"gm":"claude:opus","players":"claude:opus","npcs":"claude:sonnet"}}`:        http.StatusConflict,
		`{"do":"start","campaign":"x","how":{"beats":4,"gm":"claude:opus --flag","players":"claude:opus","npcs":"claude:sonnet"}}`:  http.StatusConflict,
		`{"do":"start","campaign":"x","how":{"beats":4,"act":4,"gm":"claude:opus","players":"claude:opus","npcs":"claude:sonnet"}}`: http.StatusConflict,
		`{"do":"burn"}`: http.StatusConflict,
		`not json`:      http.StatusBadRequest,
	} {
		if status, said := press(t, s, body); status != want {
			t.Errorf("%s gave %d %s", body, status, said)
		}
	}
	if len(c.asked) != 0 {
		t.Errorf("something was put on: %v", c.asked)
	}
	c.no = seat.Refuse("Not today.")
	if _, said := press(t, s, `{"do":"start","campaign":"x","how":`+how+`}`); !strings.Contains(said, "Not today.") {
		t.Errorf("a refusal reads %q", said)
	}
	c.no = io.ErrUnexpectedEOF
	if status, said := press(t, s, `{"do":"resume","game":"one"}`); status != http.StatusInternalServerError || strings.Contains(said, "EOF") {
		t.Errorf("something going wrong reads %d %q", status, said)
	}
}

func TestTheMenuIsForTheOwner(t *testing.T) {
	c, s := withMenu(t)
	pin := s.Share(away, owner)
	mine := []string{"Tailscale-User-Login", owner}
	if answer, _ := ask(t, s, "GET", "/menu", "", mine...); answer.StatusCode != http.StatusOK {
		t.Errorf("the owner's phone gets %s for the menu", answer.Status)
	}
	in := knock(t, s, pin)
	if len(in.Cookies()) == 0 {
		t.Fatal("the PIN lets nobody in")
	}
	guest := []string{"Cookie", in.Cookies()[0].String(), "Origin", "https://" + away, "Content-Type", "application/json"}
	for _, try := range [][2]string{{"GET", "/menu"}, {"GET", "/menu/picture/cover/the-dimming/tall"}, {"POST", "/menu"}} {
		if answer, _ := ask(t, s, try[0], try[1], `{"do":"resume","game":"one"}`, guest...); answer.StatusCode != http.StatusForbidden {
			t.Errorf("a guest gets %s for %s %s", answer.Status, try[0], try[1])
		}
	}
	if answer, _ := ask(t, s, "POST", "/menu", `{"do":"resume","game":"one"}`, "Content-Type", "application/json", "Tailscale-User-Login", owner, "Origin", "https://elsewhere.example.com"); answer.StatusCode < 400 {
		t.Error("another site can press the menu's buttons")
	}
	if len(c.asked) != 0 {
		t.Errorf("something was put on: %v", c.asked)
	}
	press(t, s, `{"do":"resume","game":"one"}`)
	if answer, _ := ask(t, s, "GET", "/events", "", guest...); answer.StatusCode != http.StatusOK {
		t.Errorf("a guest gets %s for the game that's on", answer.Status)
	}
}

func TestThePageKnowsWhetherThereIsAMenu(t *testing.T) {
	_, s := withMenu(t)
	press(t, s, `{"do":"resume","game":"one"}`)
	if h, done := visit(t, s, ""); !h.Menu {
		t.Error("a game's page isn't told that there's a menu")
	} else {
		done()
	}
	if h, done := visit(t, open(t, "the-dimming", game.Event{Kind: game.Narration}), ""); h.Menu {
		t.Error("a game shown by itself has a menu")
	} else {
		done()
	}
}

func TestThePageGoesOnWhereItWasLeft(t *testing.T) {
	c := open(t, "the-dimming").Campaign
	who := c.Starting[0]
	events := []game.Event{}
	for i := range 6 {
		events = append(events, game.Event{Seq: i + 1, Kind: game.Narration, Text: "Rain.", SeenBy: withGM(c.Starting...)})
	}
	s, err := Start(Config{Campaign: c, Events: func() []game.Event { return events }, Left: &game.Bookmark{Read: 3, As: who}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h, done := visit(t, s, "")
	done()
	if h.As != s.look.handle(who) || h.At == 0 || h.At >= len(events) {
		t.Errorf("it opens at %d through %q's eyes", h.At, h.As)
	}
	if h, done := visit(t, s, "as="); h.As != "" {
		t.Error("asking for everybody's eyes gives whoever's were left")
	} else {
		done()
	}
}

func TestPicturesOnTheMenuAreOnlyThoseItShows(t *testing.T) {
	_, s := withMenu(t)
	if status, _ := get(t, s.URL()+"menu/picture/cover/the-dimming/tall"); status != http.StatusNotFound {
		t.Error("a picture can be had before the menu has been")
	}
	_, menu := get(t, s.URL()+"menu")
	if !json.Valid([]byte(menu)) {
		t.Fatal(menu)
	}
	if status, _ := get(t, s.URL()+"menu/picture/cover/the-dimming/tall"); status != http.StatusOK {
		t.Error("a cover on the menu can't be had")
	}
	for _, name := range []string{"cover/the-dimming/../../campaign.json", "place/one", "cover/banked-fires/tall", "/etc/hosts"} {
		if status, _ := get(t, s.URL()+"menu/picture/"+name); status == http.StatusOK {
			t.Errorf("the menu hands out %s", name)
		}
	}
}

// With nobody signed in to Tailscale here, the owner can't be told from anybody
// else, so the PIN has to be enough.
func TestThePINOpensTheMenuWhenTheComputerHasNoOwner(t *testing.T) {
	_, s := withMenu(t)
	pass := knock(t, s, s.Share(away, "")).Cookies()
	if len(pass) == 0 {
		t.Fatal("the PIN lets nobody in")
	}
	if answer, _ := ask(t, s, "GET", "/menu", "", "Cookie", pass[0].String()); answer.StatusCode != http.StatusOK {
		t.Errorf("the PIN gets %s for the menu", answer.Status)
	}
	if answer, _ := ask(t, s, "GET", "/menu", "", personHeader, owner); answer.StatusCode == http.StatusOK {
		t.Error("somebody with no PIN has the menu")
	}
}
