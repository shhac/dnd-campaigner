package game

import (
	"os"
	"path/filepath"
	"reflect"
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
	record(t, l, Event{Kind: Ruling, Settle: first.Seq, SeenBy: []string{GM}})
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
