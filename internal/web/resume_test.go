package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func withGM(ids ...string) []string { return append([]string{game.GM}, ids...) }

// visit opens the page as a browser does, and returns its first message and a
// way to close it.
func visit(t *testing.T, s *Solo, query string) (hello, func()) {
	t.Helper()
	ctx, done := context.WithCancel(t.Context())
	t.Cleanup(done)
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.URL()+"events?"+query, nil)
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(answer.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			var h hello
			if err := json.Unmarshal([]byte(data), &h); err != nil {
				t.Fatal(err)
			}
			return h, func() { done(); answer.Body.Close() }
		}
	}
	t.Fatalf("%s said nothing", query)
	return hello{}, nil
}

func post(t *testing.T, s *Solo, what, body string) {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, s.URL()+what, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://"+s.host)
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	if answer.StatusCode != http.StatusNoContent {
		t.Fatalf("%s %s: %s", what, body, answer.Status)
	}
}

// split is a game in which Verdakho and Ossara are apart, and it's Ossara's turn.
func split(t *testing.T) *Solo {
	t.Helper()
	all := []string{"verdakho", "ossara"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		game.Event{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM("ossara")},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Mud.", SeenBy: withGM("verdakho")},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Wind.", SeenBy: withGM("ossara")},
		game.Event{Kind: game.Prompt, Actor: game.GM, Who: all[1:], Text: "Well?", SeenBy: withGM("ossara")},
		game.Event{Kind: game.Journal, Actor: "ossara", Text: "Cold.", SeenBy: []string{"ossara"}},
	)
	s.pace.change(func() { s.pace.read, s.pace.previous, s.pace.last = 0, 6, 7 })
	return s
}

func released(s *Solo) bool {
	s.pace.mu.Lock()
	defer s.pace.mu.Unlock()
	return s.pace.ready()
}

func TestChangingWhoseEyesDoesNotStopTheGame(t *testing.T) {
	s := split(t)
	first, closed := visit(t, s, "as="+s.look.handle("ossara"))
	post(t, s, "read", fmt.Sprintf(`{"page":%q,"n":2}`, first.Page)) // Rain.
	if released(s) {
		t.Fatal("the game went on with Ossara's last lines unread")
	}
	// On "Wind.", she looks through Verdakho instead, who has nothing to come.
	second, _ := visit(t, s, fmt.Sprintf("as=%s&was=%s&line=3", s.look.handle("verdakho"), first.Page))
	closed()
	if second.At != len(second.Lines) {
		t.Fatalf("Verdakho's page starts at %d of %d", second.At, len(second.Lines))
	}
	if !released(s) {
		t.Error("the page has nothing left to read, and the game still waits for it")
	}
}

func TestShowingSecretsStaysAtTheSameMoment(t *testing.T) {
	s := split(t)
	open, _ := visit(t, s, "private=false")
	wind := slices.IndexFunc(open.Lines, func(l Line) bool { return len(l.Text) > 0 && l.Text[0].Text == "Wind." })
	secrets, _ := visit(t, s, fmt.Sprintf("private=true&was=%s&line=%d", open.Page, open.Lines[wind].N))
	if len(secrets.Lines) <= len(open.Lines) {
		t.Fatal("no secrets were shown")
	}
	if at := secrets.Lines[secrets.At]; at.Text[0].Text != "Wind." {
		t.Errorf("the page went to %+v", at)
	}
}

func TestAPageStartsWithSecretsOnlyIfAsked(t *testing.T) {
	s := split(t)
	for private, want := range map[bool]bool{false: false, true: true} {
		s.Private = private
		if h, _ := visit(t, s, ""); h.Private != want {
			t.Errorf("asked for %v, the page starts with secrets %v", private, h.Private)
		}
	}
	s.Private = true
	if h, _ := visit(t, s, "private=false"); h.Private {
		t.Error("secrets couldn't be put away")
	}
}

func TestOnlyAPageInUseIsWaitedFor(t *testing.T) {
	s := split(t)
	first, _ := visit(t, s, "as="+s.look.handle("verdakho"))
	post(t, s, "read", fmt.Sprintf(`{"page":%q,"n":2}`, first.Page))
	if !released(s) {
		t.Fatal("Verdakho has read everything, and the game waits")
	}
	other, closeOther := visit(t, s, "as="+s.look.handle("ossara"))
	if !released(s) {
		t.Error("a page nobody has touched is holding up the game")
	}
	post(t, s, "pace", fmt.Sprintf(`{"page":%q,"paused":false}`, other.Page))
	if released(s) {
		t.Error("the page now in use hasn't been waited for")
	}
	closeOther()
	for range 200 {
		if released(s) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("a closed page is still holding up the game")
}

func TestNothingIsPlayedToAnEmptyRoom(t *testing.T) {
	s := split(t)
	h, closed := visit(t, s, "")
	post(t, s, "pace", fmt.Sprintf(`{"page":%q,"free":true}`, h.Page))
	if !released(s) {
		t.Fatal("told not to wait, the game waits")
	}
	closed()
	for range 200 {
		if !released(s) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Error("the game goes on with the page closed")
}

// A character's player isn't told when someone slips back in, whoever they are.
func TestSomeoneAlreadyMetCanStillHide(t *testing.T) {
	all := []string{"verdakho", "ossara"}
	const cook = "cast/currodze"
	quietly := withGM(cook)
	events := []game.Event{
		{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		{Kind: game.Enter, Actor: game.GM, Who: []string{cook}, Name: "Currodze", Voice: "a cook", Place: "the inn", SeenBy: quietly},
		{Kind: game.Speech, Actor: cook, Voice: "a cook", Text: "Eat.", SeenBy: withGM("verdakho", "ossara", cook)},
		{Kind: game.Narration, Actor: game.GM, Text: "Stew.", SeenBy: withGM("verdakho", "ossara", cook)},
		{Kind: game.Move, Actor: game.GM, Who: []string{cook}, Place: "the yard", SeenBy: quietly},
		{Kind: game.Narration, Actor: game.GM, Text: "She goes out.", SeenBy: withGM(all...)},
		{Kind: game.Move, Actor: game.GM, Who: []string{cook}, Place: "the inn", SeenBy: quietly},
		{Kind: game.Narration, Actor: game.GM, Text: "The fire crackles.", SeenBy: withGM("verdakho", "ossara", cook)},
		{Kind: game.Speech, Actor: cook, Voice: "a cook", Text: "Boo.", SeenBy: withGM("verdakho", "ossara", cook)},
		{Kind: game.Narration, Actor: game.GM, Text: "Laughter.", SeenBy: withGM("verdakho", "ossara", cook)},
	}
	s := open(t, "the-ember-tithe", events...)
	for _, as := range []string{"ossara", ""} {
		p, around := through(s, as), map[string]bool{}
		here := false
		for _, l := range p.catchUp() {
			if l.Stage != nil {
				here = slices.Contains(l.Stage.People, s.look.handle(cook))
			}
			if len(l.Text) > 0 {
				around[l.Text[0].Text] = here
			}
			if l.Kind == game.Move {
				t.Errorf("with %q looking, a move nobody noticed was shown", as)
			}
		}
		want := map[string]bool{"Eat.": true, "Stew.": true, "She goes out.": false, "The fire crackles.": false, "Boo.": true, "Laughter.": true}
		if fmt.Sprint(around) != fmt.Sprint(want) {
			t.Errorf("with %q looking, the cook is seen\n%v\nwant\n%v", as, around, want)
		}
	}
	// Someone who goes along with the party is seen to.
	along := append(slices.Clone(events[:5]),
		game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"ossara", cook}, Place: "the yard", SeenBy: withGM("ossara", cook)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Cold.", SeenBy: withGM("ossara", cook)})
	s = open(t, "the-ember-tithe", along...)
	p := through(s, "ossara")
	p.catchUp()
	if !slices.Contains(p.view.stage.People, cook) {
		t.Error("the cook came along, and vanished")
	}
}

// Only somebody who has asked for the secrets is told who the GM is speaking to.
func TestAStrangerIsNamedOnlyAmongSecrets(t *testing.T) {
	const cook = "cast/currodze"
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: []string{"ossara"}, SeenBy: withGM("ossara")},
		game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{cook}, Name: "Currodze", Voice: "a cook", Place: "the inn", SeenBy: withGM(cook)},
		game.Event{Kind: game.Prompt, Actor: game.GM, Who: []string{cook}, Text: "Well?", SeenBy: withGM(cook)})
	secrets := &page{view: newView(Viewer{Private: true}, s.Campaign, s.look), all: s.Events}
	lines := secrets.catchUp()
	if how := lines[len(lines)-1].How; how != "asks a cook" {
		t.Errorf("among secrets, the GM %s", how)
	}
	for _, as := range []string{"", "ossara"} {
		if all, _ := json.Marshal(through(s, as).catchUp()); strings.Contains(string(all), "cook") {
			t.Errorf("with %q looking, the cook is given away: %s", as, all)
		}
	}
}

func TestTheGMAsksOnlyWhenThereIsAQuestion(t *testing.T) {
	for said, want := range map[string]string{"Do you go in?": "asks Ossara", "He's waiting for an answer.": "to Ossara"} {
		lines := through(open(t, "the-ember-tithe",
			game.Event{Kind: game.Session, Who: []string{"ossara"}, SeenBy: withGM("ossara")},
			game.Event{Kind: game.Prompt, Actor: game.GM, Who: []string{"ossara"}, Text: said, SeenBy: withGM("ossara")}), "ossara").catchUp()
		if how := lines[len(lines)-1].How; how != want {
			t.Errorf("%q: the GM %s, want %s", said, how, want)
		}
	}
}

func TestSomebodyCanChangeTheirClothesInAPrologue(t *testing.T) {
	const jory = "jory-tallack"
	p := through(open(t, "banked-fires",
		game.Event{Kind: game.Prologue, Who: []string{jory}, Place: "the forge", SeenBy: withGM(jory)},
		game.Event{Kind: game.Speech, Actor: jory, Text: "Cold.", SeenBy: withGM(jory)},
		game.Event{Kind: game.Dress, Who: []string{jory}, Look: "home", SeenBy: withGM(jory)}), jory)
	p.catchUp()
	if got := p.view.outfit(known{id: jory, face: p.view.face(jory)}); got != "home" {
		t.Errorf("shown in %q", got)
	}
}

func TestAPictureCannotBeAskedForByAnotherName(t *testing.T) {
	s := split(t)
	h, _ := visit(t, s, "as="+s.look.handle("ossara"))
	answer, err := http.Get(fmt.Sprintf("%sart/%s/%s/..%%2F..%%2F..%%2Fcast%%2Fcurrodze%%2Fusual%%2Fneutral", s.URL(), h.Page, s.look.handle("ossara")))
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	if answer.StatusCode != http.StatusNotFound {
		t.Errorf("a stranger's picture was given out: %s", answer.Status)
	}
}

func TestAPartyOfAnySizeHasColours(t *testing.T) {
	s := open(t, "the-dimming")
	theme := s.Theme
	theme.People = map[string]string{}
	for i, c := range palette {
		theme.People[fmt.Sprint("someone-", i)] = c
	}
	for id, c := range newLook(s.Campaign, theme, s.Gallery).party {
		if c == "" {
			t.Errorf("%s has no colour", id)
		}
	}
}

func TestAnArrivalIsNotGivenAwayBeforeItIsDescribed(t *testing.T) {
	all := withGM("ossara", "tsveri")
	arrived := []game.Event{
		{Kind: game.Session, Who: []string{"ossara"}, SeenBy: withGM("ossara")},
		{Kind: game.Arrival, Who: []string{"ossara"}, Place: "the inn", SeenBy: withGM("ossara")},
		{Kind: game.Arrival, Actor: game.GM, Who: []string{"tsveri"}, Place: "the inn", SeenBy: all},
	}
	for why, c := range map[string]struct {
		as   string
		then game.Event
		here bool
	}{
		"nothing more":        {"ossara", game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain."}, false},
		"described":           {"ossara", game.Event{Kind: game.Narration, Actor: game.GM, Text: "Tsveri shakes off the rain."}, true},
		"they speak":          {"ossara", game.Event{Kind: game.Speech, Actor: "tsveri", Text: "Evening."}, true},
		"somebody names them": {"ossara", game.Event{Kind: game.Speech, Actor: "ossara", Text: "Where's Tsveri?"}, false},
		"it's them":           {"tsveri", game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain."}, true},
		"the whole table":     {"", game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain."}, true},
	} {
		c.then.SeenBy = all
		s := open(t, "the-ember-tithe", append(slices.Clone(arrived), c.then, game.Event{Kind: game.Narration, Actor: game.GM, Text: "Night falls.", SeenBy: all})...)
		p := through(s, c.as)
		p.catchUp()
		if here := slices.Contains(p.view.stage.People, "tsveri"); here != c.here || p.view.knows("tsveri") != c.here {
			t.Errorf("%s: Tsveri on stage is %v, and known is %v", why, here, p.view.knows("tsveri"))
		}
	}
}

func TestSomebodySeenToGoLeavesTheStage(t *testing.T) {
	both := []string{"verdakho", "ossara"}
	events := []game.Event{
		{Kind: game.Session, Who: both, SeenBy: withGM(both...)},
		{Kind: game.Arrival, Who: both, Place: "the inn", SeenBy: withGM(both...)},
		{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(both...)},
		{Kind: game.Move, Actor: game.GM, Who: both[1:], Place: "the yard", SeenBy: withGM("ossara")},
		{Kind: game.Passing, Actor: game.GM, Who: both[1:], Closed: true, SeenBy: withGM("verdakho")},
		{Kind: game.Action, Actor: "verdakho", Text: "Verdakho sits.", SeenBy: withGM("verdakho")},
		{Kind: game.Move, Actor: game.GM, Who: both[1:], Place: "the inn", SeenBy: withGM("ossara")},
		{Kind: game.Passing, Actor: game.GM, Who: both[1:], SeenBy: withGM("verdakho")},
		{Kind: game.Action, Actor: "verdakho", Text: "Verdakho stands.", SeenBy: withGM("verdakho")},
	}
	for upTo, want := range map[int]int{3: 2, 6: 1, 9: 2} {
		p := through(open(t, "the-ember-tithe", events[:upTo]...), "verdakho")
		p.catchUp()
		if got := p.view.stage.People; len(got) != want {
			t.Errorf("after %d events Verdakho sees %v", upTo, got)
		}
	}
}

// table is a table that answers questions, and does nothing else.
type table struct {
	who  string
	upTo int
	with []string // who play stays with
}

func (*table) Sit(string) error           { return nil }
func (*table) Rise(string) error          { return nil }
func (*table) Nudge(string, string) error { return nil }
func (*table) Nudged() map[string]string  { return nil }
func (*table) Relent(string) error        { return nil }
func (*table) Thinks() bool               { return true }
func (*table) Ask(string) error           { return nil }
func (t *table) Staying() []string        { return t.with }
func (t *table) StayWith(id string) error { t.with = []string{id}; return nil }
func (*table) Use(context.Context, string, string, json.RawMessage) (string, error) {
	return "", nil
}

func (t *table) AskGM(_ context.Context, who, _ string, upTo int) (string, error) {
	t.who, t.upTo = who, upTo
	return "Because.", nil
}

// Their page has been sent the wind, and they have only read of the rain.
func TestAQuestionIsAnsweredFromWhatHasBeenRead(t *testing.T) {
	s := split(t)
	asks := func(opened string, n int) int {
		r, _ := http.NewRequest(http.MethodPost, s.URL()+"question", strings.NewReader(fmt.Sprintf(`{"page":%q,"text":"Why?","n":%d}`, opened, n)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://"+s.host)
		answer, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		return answer.StatusCode
	}
	h, done := visit(t, s, "as="+s.look.handle("ossara"))
	defer done()
	if got := asks(h.Page, 1); got != http.StatusConflict {
		t.Errorf("a question with nobody to answer it got %d", got)
	}
	seats := &table{}
	s.Seat(seats)
	rain := 1 + slices.IndexFunc(h.Lines, func(l Line) bool { return l.Kind == game.Narration })
	if got := asks(h.Page, rain); got != http.StatusOK || seats.who != "ossara" || seats.upTo != 3 {
		t.Errorf("got %d, answered for %q from the first %d events", got, seats.who, seats.upTo)
	}
	for n, want := range map[int]int{0: http.StatusBadRequest, len(h.Lines) + 1: http.StatusBadRequest} {
		if got := asks(h.Page, n); got != want {
			t.Errorf("line %d got %d", n, got)
		}
	}
	if got := asks("no such page", 1); got != http.StatusGone {
		t.Errorf("a page that isn't open got %d", got)
	}
}

func TestWhereSomebodyGotToIsKept(t *testing.T) {
	s := split(t)
	var kept []game.Bookmark
	s.Keep = func(b game.Bookmark) { kept = append(kept, b) }
	s.pace.change(func() { s.pace.sat = []string{"ossara"} })
	h, done := visit(t, s, "as="+s.look.handle("ossara"))
	defer done()
	for _, n := range []int{3, 2} { // looking back isn't going back
		post(t, s, "read", fmt.Sprintf(`{"page":%q,"n":%d}`, h.Page, n))
	}
	if len(kept) != 2 {
		t.Fatalf("%+v", kept)
	}
	last := kept[1]
	if last.Read != kept[0].Read || last.Read < 3 || last.As != "ossara" || !last.Playing || last.Private || last.At.IsZero() {
		t.Errorf("%+v, and then %+v", kept[0], last)
	}
}
