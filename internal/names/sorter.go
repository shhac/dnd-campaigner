package names

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// Asks says what each name in a passage is the name of.
type Asks func(ctx context.Context, passage string, names []string) ([]game.Name, error)

// Sorter listens to a game and records what the names in it are, while play goes
// on without waiting.
type Sorter struct {
	campaign *campaign.Campaign
	log      *game.Log
	asks     Asks
	// told is who already has each name sorted, by name.
	told    map[string][]string
	heard   chan game.Event
	stop    context.CancelFunc
	stopped sync.WaitGroup
}

// maxWaiting is how many passages may wait to be read. A name in one beyond that
// is caught the next time it's said.
const maxWaiting = 64

// Listen starts sorting the names in a game. Hear must be told of its events.
func Listen(ctx context.Context, c *campaign.Campaign, log *game.Log, asks Asks) *Sorter {
	ctx, stop := context.WithCancel(ctx)
	s := &Sorter{campaign: c, log: log, asks: asks, told: map[string][]string{}, heard: make(chan game.Event, maxWaiting), stop: stop}
	for _, e := range log.Events() {
		s.note(e)
	}
	s.stopped.Go(func() { s.work(ctx) })
	return s
}

// Close stops it, and waits, so that nothing is recorded once a game is closed.
func (s *Sorter) Close() {
	s.stop()
	s.stopped.Wait()
}

// Hear takes in an event. It never waits.
func (s *Sorter) Hear(e game.Event) {
	switch e.Kind {
	case game.Speech, game.Narration, game.Action, game.Attempt:
	default:
		return
	}
	select {
	case s.heard <- e:
	default:
	}
}

func (s *Sorter) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-s.heard:
			s.sort(ctx, e)
		}
	}
}

func (s *Sorter) sort(ctx context.Context, e game.Event) {
	unsure := slices.DeleteFunc(Unsure(e.Text), func(name string) bool { return s.sure(name, e.SeenBy) })
	if len(unsure) == 0 {
		return
	}
	sorted, err := s.asks(ctx, e.Text, unsure)
	if err != nil || ctx.Err() != nil {
		return // it only changes how a name looks, and it will be said again
	}
	answer := game.Event{Kind: game.Sorted, Names: sorted, SeenBy: e.SeenBy}
	if _, err := s.log.Record(answer); err == nil {
		s.note(answer)
	}
}

// sure is whether nobody needs to ask: it's one of the party, or everyone who
// heard the name has it sorted already.
func (s *Sorter) sure(name string, heard []string) bool {
	if s.campaign.Answers(name) || s.campaign.Knows(name) {
		return true
	}
	told := s.told[strings.ToLower(name)]
	return !slices.ContainsFunc(heard, func(id string) bool { return !slices.Contains(told, id) })
}

func (s *Sorter) note(e game.Event) {
	for _, n := range e.Names {
		key := strings.ToLower(n.Name)
		s.told[key] = append(slices.Clone(s.told[key]), e.SeenBy...)
	}
}
