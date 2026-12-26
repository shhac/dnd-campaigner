package table

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// These tests are here, not beside the page, because they need a game to look at.

func theme(t *testing.T) web.Theme {
	t.Helper()
	look, err := web.ReadTheme("../../campaigns/the-ember-tithe")
	if err != nil {
		t.Fatal(err)
	}
	return look
}

type pageLine struct {
	N                   int
	Kind, FromName, How string
	Text                []struct{ T string }
	From, Mood          string
	Met                 []struct{ ID, Name, Look string }
	Stage               *struct {
		Place   string
		People  []string
		Picture string
		Ways    []string
	}
	Picture     *struct{ ID string }
	Deaf, Aimed []string
}

type openPage struct {
	Page string
	Live struct {
		Eyes   []struct{ ID, Name string }
		Played []string
		Nudged map[string]string
	}
	Lines []pageLine
}

// serve puts a game on a page until the test is over.
func serve(t *testing.T, config web.Config) *web.Solo {
	t.Helper()
	page, err := web.Start(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { page.Close() })
	return page
}

// look opens the page through someone's eyes, and returns every byte of what it
// was first sent.
func look(t *testing.T, address string) (string, openPage) {
	t.Helper()
	ctx, done := context.WithCancel(t.Context())
	t.Cleanup(done)
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	if answer.StatusCode != http.StatusOK {
		t.Fatalf("%s for %s", answer.Status, address)
	}
	lines := bufio.NewReader(answer.Body)
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			var p openPage
			if err := json.Unmarshal([]byte(data), &p); err != nil {
				t.Fatal(err)
			}
			return strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(data), p
		}
	}
}

func withoutNotes(t *testing.T, given, notes string) string {
	t.Helper()
	var all map[string]json.RawMessage
	if err := json.Unmarshal([]byte(given), &all); err != nil {
		t.Fatal(err)
	}
	if len(all[notes]) == 0 {
		t.Errorf("a page has no %s to go by", notes)
	}
	delete(all, notes)
	rest, _ := json.Marshal(all)
	return string(rest)
}

func fetch(t *testing.T, address string) string {
	t.Helper()
	answer, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(answer.Body)
	if err != nil || answer.StatusCode != http.StatusOK {
		t.Fatalf("%s for %s, %v", answer.Status, address, err)
	}
	return string(body)
}

func TestThePageShowsACharacterOnlyWhatTheyKnow(t *testing.T) {
	shown, _ := plantedGame(t)
	shown.Finished = true
	page := serve(t, shown)
	public, table := look(t, page.URL()+"events")
	public = withoutNotes(t, public, "began")
	_, revealed := look(t, page.URL()+"events?private=true")
	seen := map[string]bool{}
	pages, pictures, plate := map[string]string{}, map[string]map[string]string{}, ""
	for _, eyes := range table.Live.Eyes {
		given, through := look(t, page.URL()+"events?as="+eyes.ID)
		for _, found := range marker.FindAllStringSubmatch(given, -1) {
			seen[eyes.Name+" "+found[1]] = true
			if !allowed(eyes.Name, found[1]) {
				t.Errorf("%s's page has %s", eyes.Name, found[1])
			}
		}
		pages[eyes.Name], pictures[eyes.Name] = through.Page, map[string]string{}
		for i, l := range through.Lines {
			if l.N != i+1 {
				t.Fatalf("%s's line %d is numbered %d, which says something was left out", eyes.Name, i+1, l.N)
			}
		}
		for _, l := range through.Lines {
			if l.Mood == "hurt" && l.From != eyes.ID {
				t.Errorf("%s's page shows how somebody looked doing something unseen", eyes.Name)
			}
			if l.Picture != nil {
				plate = l.Picture.ID
				for _, found := range marker.FindAllStringSubmatch(fetch(t, page.URL()+"moment/"+through.Page+"/"+plate), -1) {
					seen[eyes.Name+" "+found[1]] = true
					if !allowed(eyes.Name, found[1]) {
						t.Errorf("%s's page has the picture %s", eyes.Name, found[1])
					}
				}
			}
			if l.Stage == nil || l.Stage.Picture == "" {
				continue
			}
			for _, found := range marker.FindAllStringSubmatch(fetch(t, page.URL()+"place/"+through.Page+"/"+l.Stage.Picture), -1) {
				pictures[eyes.Name][found[1]] = l.Stage.Picture
				seen[eyes.Name+" "+found[1]] = true
				if !allowed(eyes.Name, found[1]) {
					t.Errorf("%s's page has the picture %s", eyes.Name, found[1])
				}
			}
		}
		// What they were given to play from can name people they haven't met.
		for _, given := range []string{withoutNotes(t, given, "self"), public} {
			for _, secret := range []string{"cast/", "Mardvex", "mardvex", "Currodze", "currodze", " DC ", "seen_by", `"at":"`, "planted-"} {
				if strings.Contains(given, secret) {
					t.Errorf("a page has %q in it", secret)
				}
			}
		}
	}
	// A page that showed nothing would pass everything above.
	for _, want := range []string{
		"Ossara noticed1=GO", "Lasinne O-whisper1=GLO", "Verdakho V-journal1=V", "Ossara O-regard1=O", "Lasinne deed=GDLOC", "Verdakho V-hidden1=GV", "Verdakho sent2=GV", "Ossara ask-o1=GO", "Lasinne nudge-V1=L", "Ossara power=GO", "Ossara reply=GO", "Ossara loose-stone=GO", "Lasinne square-later=GDLOC", "Drakkenne fury=GD", "Drakkenne due=GD", "Ossara due-below=GDLOC", "Drakkenne trinket-notes=GD", "Lasinne jewel=GDLOC", "Ossara jewel-notes=GO", "Drakkenne theft=GD",
		"Lasinne far=GDL", "Ossara clad2=GDLOC", "Lasinne clad2=GDLOC", "Lasinne trigger=GL", "Lasinne plan=GL", "Ossara milestone=GVDLOT", "Ossara way-O=O", "Ossara gain-O=GO", "Verdakho gain-V=GV",
		"Lasinne woman-known=GVDLO", "Ossara woman-more=GO", "Verdakho watchman-here=GV", "Verdakho aim-above=GV", "Drakkenne aim-d=GD", "Ossara aim-below=GDLO",
		"Drakkenne C-aloud1=" + everyoneHere, "Verdakho M-aloud1=GVM", "Ossara file:party/lasinne/appearance.md",
		"Ossara planted-square-day=" + everyoneHere, "Verdakho planted-belfry-night=GVTM", "Verdakho plate=GV", "Tsveri planted-belfry-night=GVTM",
	} {
		if !seen[want] {
			t.Errorf("never shown: %s", want)
		}
	}
	for sort, picture := range map[string]string{"place": pictures["Verdakho"]["planted-belfry-night=GVTM"], "moment": plate} {
		answer, err := http.Get(page.URL() + sort + "/" + pages["Ossara"] + "/" + picture)
		if err != nil {
			t.Fatal(err)
		}
		answer.Body.Close()
		if picture == "" || answer.StatusCode != http.StatusNotFound {
			t.Errorf("Ossara's page answered %s for the picture of a %s she hasn't seen", answer.Status, sort)
		}
	}
	for _, private := range []string{"journal", "regard", "record", "nudge", "note", "deed=GC", "deed=GM", "ask-", "brief-", "cue-", "why-", "sent2", "way-", "other-", "gain-", "learnt", "summary", "power=", "salve=", "reply=", "asked=", "look=", "fury=", "-notes", "theft", "due-gm", "aim-d", "file:party/ossara/sheet.md"} {
		if strings.Contains(public, private) {
			t.Errorf("the whole table's page has %s without being asked for it", private)
		}
	}
	if !slices.ContainsFunc(revealed.Lines, func(l pageLine) bool { return l.Kind == "journal" }) {
		t.Error("asking for the private parts didn't show them")
	}
}

// During play lines arrive one at a time, by another way than the first ones.
func TestThePageShowsNoMoreDuringPlay(t *testing.T) {
	shown, _ := plantedGame(t)
	all := shown.Events()
	var happened atomic.Int32
	shown.Events = func() []game.Event { return all[:happened.Load()] }
	page := serve(t, shown)
	type watcher struct {
		name  string
		lines int
		given strings.Builder
		from  *bufio.Reader
	}
	happened.Store(2)
	_, table := look(t, page.URL()+"events")
	var watchers []*watcher
	for _, eyes := range table.Live.Eyes {
		answer, err := http.Get(page.URL() + "events?as=" + eyes.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		watchers = append(watchers, &watcher{name: eyes.Name, from: bufio.NewReader(answer.Body)})
	}
	for int(happened.Load()) < len(all) {
		page.Recorded(all[happened.Add(1)-1])
	}
	for i, w := range watchers {
		_, whole := look(t, page.URL()+"events?as="+table.Live.Eyes[i].ID)
		for w.lines < len(whole.Lines) {
			line, err := w.from.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			data, ok := strings.CutPrefix(line, "data: ")
			if !ok {
				continue
			}
			var first openPage
			var more []pageLine
			if json.Unmarshal([]byte(data), &more) == nil {
				w.lines += len(more)
			} else if json.Unmarshal([]byte(data), &first) == nil {
				w.lines += len(first.Lines)
			}
			w.given.WriteString(strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(data))
		}
		found := marker.FindAllStringSubmatch(w.given.String(), -1)
		if len(found) == 0 {
			t.Errorf("%s was shown nothing", w.name)
		}
		for _, f := range found {
			if !allowed(w.name, f[1]) {
				t.Errorf("%s's page was sent %s", w.name, f[1])
			}
		}
	}
}

func TestStoppingWhileTheGameWaits(t *testing.T) {
	log := openLog(t)
	design := straightIn(t)
	page := serve(t, web.Config{Campaign: design, Theme: theme(t), Events: log.Events})
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan error, 1)
	go func() {
		over <- New(Config{Campaign: design, Log: log, Roll: dice.Fair, TurnLimit: time.Minute, Settings: game.Settings{Beats: 1, Act: 1}, Hold: page.Hold,
			Opener: newFake(t, func(string, int, string, call) error { return nil })}).Play(ctx)
	}()
	time.Sleep(50 * time.Millisecond)
	stop()
	select {
	case err := <-over:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("the game ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the game can't be stopped while it waits for a reader")
	}
}

// Someone brought in quietly must not turn up on the page before they do
// anything, and nobody finds out that a companion has slipped away until the GM
// says something.
func TestThePageDoesNotGiveAwayWhoIsAround(t *testing.T) {
	log := openLog(t)
	all := []string{"verdakho", "ossara"}
	const lurker = "cast/currodze"
	for _, e := range []game.Event{
		{Kind: game.Session, Who: all, SeenBy: withGM(all)},
		{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all)},
		{Kind: game.Enter, Actor: game.GM, Who: []string{lurker}, Name: "Currodze", Voice: "a shadow", Place: "the inn", SeenBy: []string{game.GM, lurker}},
		{Kind: game.Speech, Actor: "ossara", Text: "Quiet tonight.", SeenBy: withGM(append(all, lurker))},
		{Kind: game.Move, Actor: game.GM, Who: []string{"verdakho"}, Place: "the yard", SeenBy: []string{game.GM, "verdakho"}},
		{Kind: game.Speech, Actor: "ossara", Text: "Too quiet.", To: []string{"Verdakho"}, SeenBy: []string{game.GM, "ossara"}},
		{Kind: game.Narration, Actor: game.GM, Text: "The back door is open.", SeenBy: []string{game.GM, "ossara", lurker}},
		{Kind: game.Speech, Actor: lurker, Voice: "a shadow", Text: "He left.", SeenBy: []string{game.GM, "ossara", lurker}},
	} {
		if _, err := log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events, Finished: true})
	_, table := look(t, page.URL()+"events")
	ids := map[string]string{}
	for _, eyes := range table.Live.Eyes {
		ids[eyes.Name] = eyes.ID
	}
	_, ossara := look(t, page.URL()+"events?as="+ids["Ossara"])
	var story []string
	around := 0
	for _, l := range ossara.Lines {
		if l.Stage != nil {
			around = len(l.Stage.People)
		}
		text := ""
		if len(l.Text) > 0 {
			text = l.Text[0].T
		}
		story = append(story, fmt.Sprintf("%s: %d around, %d didn't hear", text, around, len(l.Deaf)))
		if text == "Too quiet." && len(l.Aimed) != 1 {
			t.Error("the page told Ossara that nobody was there to hear a whisper")
		}
	}
	want := []string{
		": 0 around, 0 didn't hear", "Quiet tonight.: 2 around, 0 didn't hear", "Too quiet.: 2 around, 0 didn't hear",
		"The back door is open.: 1 around, 0 didn't hear", "He left.: 2 around, 0 didn't hear",
	}
	if !slices.Equal(story, want) {
		t.Errorf("Ossara's page went\n%s\nwant\n%s", strings.Join(story, "\n"), strings.Join(want, "\n"))
	}
}

func tell(t *testing.T, page *web.Solo, what, body string) int {
	t.Helper()
	r, _ := http.NewRequest(http.MethodPost, page.URL()+what, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://"+r.URL.Host)
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	return answer.StatusCode
}

func TestTheGameWaitsToBeRead(t *testing.T) {
	log := openLog(t)
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events})
	log.Recorded = page.Recorded
	var turns atomic.Int32
	table := New(Config{Campaign: straightIn(t), Log: log, Roll: dice.Fair, TurnLimit: time.Minute,
		Settings: game.Settings{Beats: 1, Act: 1}, Hold: page.Hold, Thinking: page.Thinking,
		Opener: newFake(t, func(who string, _ int, told string, use call) error {
			turns.Add(1)
			switch {
			case strings.Contains(told, "The session is over"):
			case who != game.GM:
				use("act", m{"text": "Waits."})
			case strings.Contains(told, "last scene of the session and it has run"), strings.Contains(told, "Bring it to a close"):
				use("end_beat", m{"summary": "Done."})
			default:
				use("narrate", m{"text": "Rain.", "to": []string{"everyone"}})
				use("hand_over", handTo("Verdakho", "Ossara"))
			}
			return nil
		})})
	over := make(chan error, 1)
	go func() { over <- table.Play(t.Context()) }()
	settle := func(want int32, why string) {
		t.Helper()
		for range 200 {
			if turns.Load() == want {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(60 * time.Millisecond) // long enough for one too many
		if got := turns.Load(); got != want {
			t.Fatalf("%s: %d turns, want %d", why, got, want)
		}
	}
	settle(0, "with no page open")
	_, open := look(t, page.URL()+"events")
	read := func(n int) {
		t.Helper()
		if code := tell(t, page, "read", fmt.Sprintf(`{"page":%q,"n":%d}`, open.Page, n)); code != http.StatusNoContent {
			t.Fatalf("reading line %d: %d", n, code)
		}
	}
	settle(1, "with nothing read")
	read(1) // the session begins
	settle(2, "while the GM's turn is read")
	read(2) // Rain.
	read(3) // what they're trying to do
	settle(3, "while Verdakho's turn is read")
	tell(t, page, "pace", fmt.Sprintf(`{"page":%q,"paused":true}`, open.Page))
	read(4)
	settle(3, "while paused")
	tell(t, page, "pace", fmt.Sprintf(`{"page":%q,"paused":false}`, open.Page))
	settle(4, "once it goes on")
	tell(t, page, "pace", fmt.Sprintf(`{"page":%q,"free":true}`, open.Page))
	select {
	case err := <-over:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the game never ended, though it was told not to wait")
	}
}

func TestAPictureShowsAsSoonAsAnyoneSpeaks(t *testing.T) {
	dir := planted(t)
	gallery, err := art.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	log := openLog(t)
	both := []string{"verdakho", "ossara"}
	for _, e := range []game.Event{
		{Kind: game.Session, Who: both, SeenBy: withGM(both)},
		{Kind: game.Arrival, Who: both, Place: "the inn", SeenBy: withGM(both)},
		{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(both)},
		{Kind: game.Setting, Actor: game.GM, Place: "the inn", Look: "planted-square", Light: "night", SeenBy: withGM(both)},
		{Kind: game.Speech, Actor: "ossara", Text: "Quiet tonight.", SeenBy: withGM(both)},
	} {
		if _, err := log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	page := serve(t, web.Config{Campaign: load(t, dir), Gallery: gallery, Theme: theme(t), Events: log.Events, Finished: true})
	_, table := look(t, page.URL()+"events")
	_, through := look(t, page.URL()+"events?as="+table.Live.Eyes[0].ID)
	last := through.Lines[len(through.Lines)-1]
	if last.Stage == nil || last.Stage.Picture == "" {
		t.Error("the picture waited for the next narration")
	}
}

func TestThePageFollowsWhoeverWalksAway(t *testing.T) {
	log := openLog(t)
	all := []string{"verdakho", "ossara", "lasinne"}
	left := []string{"verdakho", "ossara"}
	aim := func(what string) game.Event {
		return game.Event{Kind: game.Aimed, Actor: game.GM, Who: all, Text: what, SeenBy: withGM(all)}
	}
	for _, e := range []game.Event{
		{Kind: game.Session, Who: all, SeenBy: withGM(all)},
		{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all)},
		{Kind: game.Move, Actor: game.GM, Who: []string{"lasinne"}, Place: "the yard", SeenBy: []string{game.GM, "lasinne"}},
		{Kind: game.Described, Actor: game.GM, Place: "the inn", Text: "Smoke.", Ways: []string{"the yard"}, SeenBy: withGM(left)},
		{Kind: game.Narration, Actor: game.GM, Text: "Lasinne has gone out.", SeenBy: withGM(left)},
		aim("Pay the bill."),
		{Kind: game.Speech, Actor: "ossara", Text: "Late again.", SeenBy: withGM(left)},
		aim("Pay the bill by noon."),
		{Kind: game.Move, Actor: "ossara", Who: []string{"ossara"}, Place: "the yard", Text: "Ossara pushes out through the back.", SeenBy: withGM(all)},
		{Kind: game.Speech, Actor: "verdakho", Text: "And stay out.", SeenBy: []string{game.GM, "verdakho"}},
	} {
		if _, err := log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events, Finished: true})
	_, table := look(t, page.URL()+"events")
	told := func(through string) (lines []string, around map[string]int, place string, ways int) {
		address := page.URL() + "events"
		for _, eyes := range table.Live.Eyes {
			if eyes.Name == through {
				address += "?as=" + eyes.ID
			}
		}
		_, p := look(t, address)
		around = map[string]int{}
		people := 0
		for _, l := range p.Lines {
			if l.Stage != nil {
				people, place, ways = len(l.Stage.People), l.Stage.Place, len(l.Stage.Ways)
			}
			text := ""
			for _, part := range l.Text {
				text += part.T
			}
			around[text] = people
			lines = append(lines, l.Kind+": "+text)
		}
		return lines, around, place, ways
	}
	lines, around, place, ways := told("Verdakho")
	const goes = "Ossara pushes out through the back."
	if !slices.Contains(lines, "action: "+goes) || slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "move") }) {
		t.Errorf("Verdakho's page tells it as %q", lines)
	}
	if around[goes] != 2 || around["And stay out."] != 1 || place != "the inn" || ways != 1 {
		t.Errorf("Verdakho's page has %v around, at %s, with %d ways out", around, place, ways)
	}
	if !slices.Contains(lines, "aim: Pay the bill.") || slices.Contains(lines, "aim: Pay the bill by noon.") {
		t.Errorf("only what a scene opens with is announced: %q", lines)
	}
	if _, around, place, _ := told("Lasinne"); around[goes] != 2 || place != "the yard" {
		t.Errorf("Lasinne's page has %v around at %s", around, place)
	}
	if _, _, place, _ := told("Ossara"); place != "the yard" {
		t.Errorf("Ossara's page is still at %s", place)
	}
	if _, _, _, ways := told(""); ways != 0 {
		t.Error("somebody watching everyone was offered somewhere to go")
	}
}
