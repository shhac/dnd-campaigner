package game

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T, file string) *Log {
	t.Helper()
	l, err := OpenLog(file)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func record(t *testing.T, l *Log, e Event) Event {
	t.Helper()
	saved, err := l.Record(e)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestStateSurvivesReopening(t *testing.T) {
	file := filepath.Join(t.TempDir(), "log.jsonl")
	l := open(t, file)
	all := []string{GM, "ann", "bo"}
	record(t, l, Event{Kind: Session, Who: []string{"ann", "bo"}, SeenBy: all})
	record(t, l, Event{Kind: Arrival, Who: []string{"ann", "bo"}, Place: "the inn", SeenBy: all})
	record(t, l, Event{Kind: Move, Who: []string{"bo"}, Place: "the cellar", SeenBy: all})
	first := record(t, l, Event{Kind: Attempt, Actor: "bo", Text: "picks the lock", SeenBy: []string{GM, "bo"}})
	record(t, l, Event{Kind: Attempt, Actor: "ann", Text: "listens", SeenBy: []string{GM, "ann"}})
	record(t, l, Event{Kind: Ruling, Of: first.Seq, SeenBy: []string{GM}})
	record(t, l, Event{Kind: Beat, SeenBy: []string{GM}})
	before := Replay(l.Events())
	if _, err := OpenLog(file); err == nil {
		t.Error("two processes opened one game")
	}
	l.Close()

	reopened := open(t, file)
	defer reopened.Close()
	after := Replay(reopened.Events())
	if !reflect.DeepEqual(before, after) {
		t.Errorf("before %+v\nafter %+v", before, after)
	}
	if after.Together() || after.Beats != 1 || len(after.Pending) != 1 || after.Pending[0].Actor != "ann" {
		t.Errorf("%+v", after)
	}
}

func TestACrashMidWriteLosesOnlyThatEvent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "log.jsonl")
	l := open(t, file)
	record(t, l, Event{Kind: Note, Text: "kept", SeenBy: []string{GM}})
	l.Close()
	f, _ := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"seq":2,"kind":"no`)
	f.Close()

	l = open(t, file)
	record(t, l, Event{Kind: Note, Text: "next", SeenBy: []string{GM}})
	l.Close()
	events, err := ReadLog(file)
	if err != nil || len(events) != 2 || events[1].Text != "next" {
		t.Errorf("%+v, %v", events, err)
	}
}

func TestADamagedLogIsRefusedAndLeftAlone(t *testing.T) {
	const one, two, three = `{"seq":1,"kind":"note","seen_by":["gm"]}`, `{"seq":2,"kind":"note","seen_by":["gm"]}`, `{"seq":3,"kind":"note","seen_by":["gm"]}`
	for why, lines := range map[string][]string{"garbled": {one, two[:20], three}, "missing": {one, three}} {
		file := filepath.Join(t.TempDir(), "log.jsonl")
		was := strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(file, []byte(was), 0o600); err != nil {
			t.Fatal(err)
		}
		_, opening := OpenLog(file)
		_, reading := ReadLog(file)
		for _, err := range []error{opening, reading} {
			if err == nil || !strings.Contains(err.Error(), "event 2") {
				t.Errorf("%s: %v", why, err)
			}
		}
		if now, _ := os.ReadFile(file); string(now) != was {
			t.Errorf("%s: the file was changed to %q", why, now)
		}
	}
}

func TestAnEventNeedsAnAudience(t *testing.T) {
	l := open(t, filepath.Join(t.TempDir(), "log.jsonl"))
	defer l.Close()
	if _, err := l.Record(Event{Kind: Note, Text: "?"}); err == nil {
		t.Error("recorded an event nobody saw")
	}
}

func TestStore(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "games")}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	first, err := s.Create("the-inn", DefaultSettings(), now)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := s.Create("the-inn", DefaultSettings(), now.Add(time.Minute))
	second.Settings.FadeToBlack = false
	if err := s.Save(second); err != nil {
		t.Fatal(err)
	}
	games, err := s.List()
	if err != nil || len(games) != 2 || games[0].ID != second.ID || games[0].Settings.FadeToBlack || games[1].ID != first.ID {
		t.Errorf("%+v, %v", games, err)
	}
	for _, id := range []string{"..", "../games", "nope", ""} {
		if _, err := s.Get(id); err == nil {
			t.Errorf("%q is not a game", id)
		}
	}
}

func TestWhatAnOlderGameDidNotSaveIsAsUsual(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	os.MkdirAll(filepath.Join(s.Dir, "old"), 0o700)
	os.WriteFile(filepath.Join(s.Dir, "old", "game.json"), []byte(`{"campaign":"x","settings":{"beats":2}}`), 0o600)
	want := DefaultSettings()
	want.Beats = 2
	if g, err := s.Get("old"); err != nil || !reflect.DeepEqual(g.Settings, want) {
		t.Errorf("%+v, %v, want %+v", g.Settings, err, want)
	}
}

// fragile is a file whose next write stops half-way, like a full disk's.
type fragile struct {
	*os.File
	failing bool
}

func (f *fragile) Write(b []byte) (int, error) {
	if !f.failing {
		return f.File.Write(b)
	}
	f.failing = false
	n, _ := f.File.Write(b[:len(b)/2])
	return n, errors.New("no space left on device")
}

func TestAFailedWriteDoesNotSpoilTheNext(t *testing.T) {
	file := filepath.Join(t.TempDir(), "log.jsonl")
	l := open(t, file)
	record(t, l, Event{Kind: Note, Text: "one", SeenBy: []string{GM}})
	l.file = &fragile{File: l.file.(*os.File), failing: true}
	if _, err := l.Record(Event{Kind: Note, Text: "lost", SeenBy: []string{GM}}); err == nil {
		t.Fatal("the write should have failed")
	}
	record(t, l, Event{Kind: Note, Text: "two", SeenBy: []string{GM}})
	l.Close()
	events, err := ReadLog(file)
	if err != nil || len(events) != 2 || events[1].Text != "two" {
		t.Errorf("%+v, %v", events, err)
	}
}

func TestOneBadGameDoesNotHideTheRest(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	good, err := s.Create("the-inn", DefaultSettings(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(s.Dir, ".DS_Store"), []byte("x"), 0o600)
	if games, err := s.List(); err != nil || len(games) != 1 {
		t.Errorf("a stray file: %+v, %v", games, err)
	}
	os.MkdirAll(filepath.Join(s.Dir, "broken"), 0o700)
	os.WriteFile(filepath.Join(s.Dir, "broken", "game.json"), []byte("{"), 0o600)
	games, err := s.List()
	if err == nil || !strings.Contains(err.Error(), "broken") || len(games) != 1 || games[0].ID != good.ID {
		t.Errorf("%+v, %v", games, err)
	}
}

func TestAnOldAttemptGivesUpItsSkill(t *testing.T) {
	old := Event{Kind: Attempt, Text: "Listens (hard) at the door. (insight)"}.upgraded()
	if old.Text != "Listens (hard) at the door." || old.Skill != "insight" {
		t.Errorf("an attempt from before skills had a field became %+v", old)
	}
	for _, e := range []Event{
		{Kind: Attempt, Text: "Waits (as asked)", Skill: "stealth"},
		{Kind: Action, Text: "Waits (as asked)"},
	} {
		if got := e.upgraded(); got.Text != e.Text || got.Skill != e.Skill {
			t.Errorf("%+v was changed to %+v", e, got)
		}
	}
}

// Whoever has what a log gave them can go on using it, whatever is recorded since.
func TestWhatALogGaveStaysAsItWas(t *testing.T) {
	log := open(t, filepath.Join(t.TempDir(), "log.jsonl"))
	move := func(place string) {
		t.Helper()
		record(t, log, Event{Kind: Move, Who: []string{"ana"}, Place: place, SeenBy: []string{GM}})
	}
	for range 5 { // enough that the log has room for more
		move("the gate")
	}
	events, state := log.Events(), log.State()
	mine := append(events, Event{Place: "nowhere"})
	move("the yard")
	if at, _ := state.Where("ana"); at != "the gate" || len(events) != 5 || mine[5].Place != "nowhere" || log.Events()[5].Place != "the yard" {
		t.Errorf("what was given out changed: %q, %d events, %q, %q", at, len(events), mine[5].Place, log.Events()[5].Place)
	}
	if at, _ := log.State().Where("ana"); at != "the yard" {
		t.Errorf("the state is out of date: %q", at)
	}
}
