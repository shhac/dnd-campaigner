package table

import (
	"context"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// call uses a tool as a model would, and returns what the model would see.
type call func(tool string, arguments any) string

// script plays one seat: who it is, which of its turns this is, and what it was
// just told.
type script func(who string, turn int, told string, use call) error

// fakeOpener stands in for the models. It keeps every byte each seat is given.
type fakeOpener struct {
	t    *testing.T
	play script
	// careful is a GM that is left to describe places without help.
	careful bool

	mu     sync.Mutex
	given  map[string]*strings.Builder
	turns  map[string]int
	opened map[string]int
}

func newFake(t *testing.T, play script) *fakeOpener {
	return &fakeOpener{t: t, play: play, given: map[string]*strings.Builder{}, turns: map[string]int{}, opened: map[string]int{}}
}

var openingLine = regexp.MustCompile(`^You are ([^,]+), (?:a character|someone living)`)

func (f *fakeOpener) Open(life context.Context, spec seat.Spec) (seat.Seat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	who := game.GM
	if m := openingLine.FindStringSubmatch(spec.Instructions); m != nil {
		who = m[1]
	}
	f.opened[who]++
	if f.given[who] == nil {
		f.given[who] = &strings.Builder{}
	}
	s := &fakeSeat{f: f, who: who, spec: spec, life: life}
	s.give(spec.Instructions)
	for _, tool := range spec.Tools {
		schema, _ := json.Marshal(tool.Schema)
		s.give(tool.Name + tool.Description + string(schema))
	}
	return s, nil
}

type fakeSeat struct {
	f    *fakeOpener
	who  string
	spec seat.Spec
	life context.Context
}

func (s *fakeSeat) give(text string) { s.f.given[s.who].WriteString(text + "\n") }

// Turn behaves as if the conversation had just been compacted every time, so the
// context is given again at every possible point. Like a real session, it is gone
// once the context it was opened with ends.
func (s *fakeSeat) Turn(ctx context.Context, text string) (string, error) {
	if err := s.life.Err(); err != nil {
		return "", err
	}
	background, err := s.spec.Context()
	if err != nil {
		return "", err
	}
	s.give(background)
	s.give(text)
	s.f.turns[s.who]++
	return "", s.f.play(s.who, s.f.turns[s.who], text, func(name string, arguments any) string {
		answer := s.use(ctx, name, arguments)
		if s.f.careful || !strings.Contains(answer, undescribed) {
			return answer
		}
		for _, place := range quoted.FindAllStringSubmatch(answer, -1) {
			s.use(ctx, "describe", m{"place": place[1], "what": "It's a plain sort of place."})
		}
		return s.use(ctx, name, arguments)
	})
}

const undescribed = "Nobody has been told what it's like at"

var quoted = regexp.MustCompile(`"([^"]+)"`)

func (s *fakeSeat) use(ctx context.Context, name string, arguments any) string {
	raw, _ := json.Marshal(arguments)
	for _, tool := range s.spec.Tools {
		if tool.Name == name {
			answer, _ := tool.Answer(ctx, raw)
			s.give(answer)
			return answer
		}
	}
	s.f.t.Errorf("%s has no tool called %s", s.who, name)
	return ""
}

func (s *fakeSeat) Close() {}

type m = map[string]any

func hand(who string, decision bool) m {
	return m{"who": who, "prompt": "What do you do?", "decision": decision}
}

func handTo(names ...string) m {
	var turns []m
	for _, n := range names {
		turns = append(turns, hand(n, false))
	}
	return m{"turns": turns}
}

func load(t *testing.T, dir string) *campaign.Campaign {
	t.Helper()
	c, err := campaign.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// straightIn is a campaign that starts at its opening, for tests of everything
// but prologues.
func straightIn(t *testing.T) *campaign.Campaign {
	t.Helper()
	c := load(t, "../../campaigns/the-ember-tithe")
	c.Prologue = nil
	return c
}

func openLog(t *testing.T) *game.Log {
	t.Helper()
	log, err := game.OpenLog(filepath.Join(t.TempDir(), "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	return log
}

func ember(t *testing.T, log *game.Log, beats int, f *fakeOpener) *Table {
	return New(Config{
		Campaign: straightIn(t), Log: log, Opener: f,
		Settings: game.Settings{FadeToBlack: true, Beats: beats, Act: 1},
		Roll:     dice.Fair, TurnLimit: time.Minute,
	})
}

// play is a session that should come to its end without trouble.
func play(t *testing.T, table *Table) {
	t.Helper()
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func count(log *game.Log, kind game.Kind) int {
	n := 0
	for _, e := range log.Events() {
		if e.Kind == kind {
			n++
		}
	}
	return n
}
