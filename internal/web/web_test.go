package web

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func open(t *testing.T, id string, events ...game.Event) *Solo {
	t.Helper()
	dir := "../../campaigns/" + id
	c, err := campaign.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	theme, err := ReadTheme(dir)
	if err != nil {
		t.Fatal(err)
	}
	pictures, err := art.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range events {
		events[i].Seq = i + 1
	}
	s, err := Start(Config{Campaign: c, Theme: theme, Gallery: pictures, Events: func() []game.Event { return events }, Finished: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func through(s *Solo, as string) *page {
	return &page{view: newView(Viewer{As: as}, s.Campaign, s.look), all: s.Events}
}

// marked writes spans with [names] and _written parts_ marked.
func marked(all []Span) string {
	var b strings.Builder
	for _, s := range all {
		text := s.Text
		if s.Person != "" {
			text = "[" + text + "]"
		}
		if s.Written {
			text = "_" + text + "_"
		}
		b.WriteString(text)
	}
	return b.String()
}

func TestNamesAreFoundInText(t *testing.T) {
	s := open(t, "the-dimming")
	v := newView(Viewer{}, s.Campaign, s.look)
	for id, name := range map[string]string{"cast/a": "Dr. Îsombré", "cast/b": "Captain Vance", "cast/c": "Osei Vance", "cast/d": "Ash", "cast/e": "a woman in grey"} {
		v.learn(known{id: id, name: name})
	}
	v.look.words = map[string]bool{"ash": true}
	v.spellings = v.spell()
	for text, want := range map[string]string{
		"Îsombré's ledger":                    "[Îsombré]'s ledger",
		"Osei and Vance":                      "[Osei] and Vance", // two people are called Vance
		"Captain Vance":                       "[Captain Vance]",
		"Ash falls. I asked Ash.":             "Ash falls. I asked [Ash].",
		"the Oseing river, Osei-on-sea, OSEI": "the Oseing river, [Osei]-on-sea, OSEI",
		"It says *ask Osei* on the door.":     "It says _ask __[Osei]_ on the door.",
		"a woman in grey":                     "a woman in grey",
		"2 * 3 is six":                        "2 * 3 is six",
	} {
		if got := marked(v.spans(text)); got != want {
			t.Errorf("%q became %q, want %q", text, got, want)
		}
	}
}

func TestOnlyThePageItselfIsAnswered(t *testing.T) {
	s := open(t, "the-ember-tithe")
	for _, c := range []struct {
		why, method, target, host, origin, kind string
		want                                    int
	}{
		{"the page", "GET", s.URL(), "", "", "", http.StatusOK},
		{"no token", "GET", "http://" + s.host + "/", "", "", "", http.StatusNotFound},
		{"another token", "GET", "http://" + s.host + "/AAAA/events", "", "", "", http.StatusNotFound},
		{"a website pointed at this computer", "GET", s.URL() + "events", "example.com", "", "", http.StatusForbidden},
		{"another website's request", "POST", s.URL() + "pace", "", "https://example.com", "application/json", http.StatusForbidden},
		{"a request that doesn't say where from", "POST", s.URL() + "pace", "", "", "application/json", http.StatusForbidden},
		{"a form", "POST", s.URL() + "pace", "", "http://" + s.host, "text/plain", http.StatusForbidden},
		{"a page that has closed", "POST", s.URL() + "pace", "", "http://" + s.host, "application/json", http.StatusGone},
	} {
		r, _ := http.NewRequest(c.method, c.target, strings.NewReader("{}"))
		if c.host != "" {
			r.Host = c.host
		}
		r.Header.Set("Content-Type", c.kind)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		answer, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		answer.Body.Close()
		if answer.StatusCode != c.want {
			t.Errorf("%s: %d, want %d", c.why, answer.StatusCode, c.want)
		}
	}
}

func TestAPictureIsOnlyForThoseWhoHaveMetThePerson(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{"cast/currodze"}, Name: "Currodze", Voice: "a cook", Place: "the yard", SeenBy: []string{game.GM, "cast/currodze"}},
		game.Event{Kind: game.Speech, Actor: "cast/currodze", Voice: "a cook", Text: "Eat.", SeenBy: []string{game.GM, "ossara", "cast/currodze"}},
	)
	for as, want := range map[string]int{"verdakho": http.StatusNotFound, "ossara": http.StatusOK} {
		stream, err := http.Get(s.URL() + "events?as=" + s.look.handle(as))
		if err != nil {
			t.Fatal(err)
		}
		defer stream.Body.Close()
		lines := bufio.NewScanner(stream.Body)
		lines.Buffer(nil, 1<<20)
		lines.Scan()
		lines.Scan()
		var h hello
		if err := json.Unmarshal([]byte(strings.TrimPrefix(lines.Text(), "data: ")), &h); err != nil {
			t.Fatal(err)
		}
		answer, err := http.Get(fmt.Sprintf("%sart/%s/%s/usual/neutral", s.URL(), h.Page, s.look.handle("cast/currodze")))
		if err != nil {
			t.Fatal(err)
		}
		answer.Body.Close()
		if answer.StatusCode != want {
			t.Errorf("%s asking for the cook's picture: %d, want %d", as, answer.StatusCode, want)
		}
	}
}

// Someone out of sight is the Game Master's business until they show themselves,
// and one of the party isn't named.
func TestThinkingDoesNotGiveAnyoneAway(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{"cast/currodze"}, Name: "Currodze", Voice: "a shadow", Place: "the inn", SeenBy: []string{game.GM, "cast/currodze"}},
		game.Event{Kind: game.Move, Actor: game.GM, Who: all[:1], Place: "the yard", SeenBy: []string{game.GM, "verdakho"}},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: []string{game.GM, "ossara"}},
	)
	for _, c := range []struct{ as, who, want string }{
		{"ossara", "ossara", s.look.handle("ossara")},
		{"ossara", "verdakho", othersBusy},
		{"ossara", "cast/currodze", game.GM},
		{"", "cast/currodze", game.GM},
		{"", "verdakho", s.look.handle("verdakho")},
		{"", "", ""},
	} {
		p := through(s, c.as)
		p.catchUp()
		if got := p.thinker(c.who); got != c.want {
			t.Errorf("with %q looking, %q thinking shows as %q, want %q", c.as, c.who, got, c.want)
		}
	}
}

// A class can be the secret itself, so nobody else's page has it.
func TestNumbersAreForTheirOwner(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	s := open(t, "the-ember-tithe", game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(all...)})
	numbers := func(as string) map[string]*Numbers {
		found := map[string]*Numbers{}
		for _, l := range through(s, as).catchUp() {
			for _, p := range l.Met {
				found[p.Name] = p.Numbers
			}
		}
		return found
	}
	own, table := numbers("ossara"), numbers("")
	if own["Ossara"] == nil || own["Ossara"].Class == "" || own["Verdakho"] != nil {
		t.Errorf("Ossara's page has %+v and %+v", own["Ossara"], own["Verdakho"])
	}
	if table["Ossara"] == nil || table["Ossara"].Class != "" || table["Ossara"].Skills != nil {
		t.Errorf("the table's page has %+v", table["Ossara"])
	}
}

func TestEveryCampaignHasALookThatCanBeRead(t *testing.T) {
	looks := map[string]Theme{}
	for _, id := range []string{"the-ember-tithe", "the-dimming"} {
		s := open(t, id)
		looks[id] = s.Theme
		for _, member := range s.Campaign.Starting {
			if s.look.party[member] == "" {
				t.Errorf("%s has no colour in %s", member, id)
			}
		}
		used := slices.Collect(func(yield func(string) bool) {
			for _, c := range s.look.party {
				if !yield(c) {
					return
				}
			}
		})
		slices.Sort(used)
		if len(slices.Compact(slices.Clone(used))) != len(used) {
			t.Errorf("two of the party share a colour in %s: %v", id, used)
		}
	}
	if looks["the-ember-tithe"].Slant == looks["the-dimming"].Slant {
		t.Error("two unlike campaigns look alike")
	}
}

func TestGoingBackToTheOpening(t *testing.T) {
	back := game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"corwin-voss"}, Place: game.OpeningPlace, SeenBy: []string{"corwin-voss"}}
	s := open(t, "the-rot-beneath", back)
	if how := through(s, "").catchUp()[0].How; how != "now at The Back Booth" {
		t.Errorf("going back reads %q", how)
	}
	s.look.gallery = art.Gallery{}
	if how := through(s, "").catchUp()[0].How; how != "back where the story began" {
		t.Errorf("going back to somewhere without a picture reads %q", how)
	}
}

func TestTheOpeningIsCalledByItsOwnName(t *testing.T) {
	arrival := game.Event{Kind: game.Arrival, Who: []string{"corwin-voss", "tilda-brannock"}, Place: game.OpeningPlace, SeenBy: []string{"corwin-voss", "tilda-brannock"}}
	speech := game.Event{Kind: game.Speech, Actor: "corwin-voss", Text: "Evening.", SeenBy: arrival.SeenBy}
	move := game.Event{Kind: game.Move, Actor: game.GM, Who: arrival.Who, Place: "a doorway", SeenBy: arrival.SeenBy}
	shown := func(s *Solo) (all []string) {
		for _, l := range through(s, "").catchUp() {
			if l.Stage != nil {
				all = append(all, l.Stage.Place)
			}
		}
		return all
	}
	s := open(t, "the-rot-beneath", arrival, speech, move, speech)
	if got := shown(s); !slices.Equal(got, []string{"The Back Booth", "a doorway"}) {
		t.Errorf("places are called %q", got)
	}
	s.look.gallery = art.Gallery{}
	if got := shown(s); !slices.Equal(got, []string{"", "a doorway"}) {
		t.Errorf("without a picture, places are called %q", got)
	}
}

func TestCaptionsStayShort(t *testing.T) {
	beat := game.Event{Kind: game.Beat, Actor: game.GM}
	s := open(t, "the-rot-beneath", game.Event{Kind: game.Session},
		game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"corwin-voss", "tilda-brannock"}, Place: "a yard", SeenBy: []string{"corwin-voss"}},
		game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"corwin-voss", "tilda-brannock", "gideon-harrowmoor", "seraphine-duskhollow", "cast/osmer-pell", "cast/lysara-vendrath"}, Place: "a yard", SeenBy: []string{"corwin-voss"}},
		beat, beat, game.Event{Kind: game.Session, Closed: true})
	lines := through(s, "").catchUp()
	if few := lines[1].FromName; few != "Corwin, Tilda" {
		t.Errorf("two people moving are called %q", few)
	}
	if many := lines[2].FromName; many != "Corwin, Tilda, Gideon, Seraphine and 2 others" {
		t.Errorf("a crowd moving is called %q", many)
	}
}

func TestTheLetteringComesWithThePage(t *testing.T) {
	style, err := files.ReadFile("page/page.css")
	if err != nil {
		t.Fatal(err)
	}
	s := open(t, "the-rot-beneath")
	fonts := regexp.MustCompile(`url\((fonts/[^)]+)\)`).FindAllStringSubmatch(string(style), -1)
	if len(fonts) == 0 {
		t.Fatal("the page brings no lettering of its own")
	}
	for _, f := range fonts {
		answer, err := http.Get(s.URL() + f[1])
		if err != nil {
			t.Fatal(err)
		}
		answer.Body.Close()
		if kind := answer.Header.Get("Content-Type"); answer.StatusCode != http.StatusOK || kind != "font/woff2" {
			t.Errorf("%s: %d, %q", f[1], answer.StatusCode, kind)
		}
	}
}

func TestAnAttemptSaysItsSkillApartFromItsWords(t *testing.T) {
	s := open(t, "the-rot-beneath", game.Event{Kind: game.Attempt, Actor: "corwin-voss", Text: "Listens at the door.", Skill: "perception", SeenBy: []string{"corwin-voss"}})
	line := through(s, "").catchUp()[0]
	if line.Skill != "perception" || strings.Contains(marked(line.Text), "perception") {
		t.Errorf("the attempt is shown as %+v", line)
	}
}
