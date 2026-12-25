package web

import (
	"slices"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// page is one open copy of the page. The table and the browser both reach it, so
// its view is only touched with the lock held.
type page struct {
	id   string
	hand string // stays the same when somebody turns to look through other eyes
	all  func() []game.Event

	mu    sync.Mutex
	view  *view
	taken int // how many events the view has had
	done  int // the furthest event its reader has been done with
}

// gets notes that the reader is done with an event, and says which is the furthest.
func (p *page) gets(done int) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.done = max(p.done, done)
	return p.done
}

// catchUp takes in whatever has happened and returns every line so far.
func (p *page) catchUp() []Line {
	p.mu.Lock()
	defer p.mu.Unlock()
	events := p.all()
	for _, e := range events[p.taken:] {
		p.view.take(e)
	}
	p.taken = len(events)
	return p.view.lines
}

// again is every line that has changed since it was last asked for, among the
// first so many.
func (p *page) again(among int) []Line {
	p.mu.Lock()
	defer p.mu.Unlock()
	var all []Line
	for _, i := range p.view.remarked {
		if i < among {
			all = append(all, Line{N: p.view.lines[i].N, Text: p.view.lines[i].Text, Picture: p.view.lines[i].Picture})
		}
	}
	p.view.remarked = nil
	return all
}

// lastShown is the last event this page shows, among the first so many.
func (p *page) lastShown(among int) int {
	lines := p.catchUp()
	n := upTo(lines, among)
	if n == 0 {
		return 0
	}
	return lines[n-1].seq
}

func (p *page) around() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.view.around()
}

// level is how many times whoever it looks through has gone up one.
func (p *page) level() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.view.learnt.Grown[p.view.As])
}

// past is how much of the prologue this page has been told of, and whether the
// story itself has begun.
func (p *page) past() (game.Past, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.view.state.Past, p.view.state.Begun && p.view.state.Past != game.Telling
}

func (p *page) thinker(id string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.view.thinker(id)
}

func (p *page) met(handle, look string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.view.met(handle, look)
}

// backdrop is the picture of a place its viewer has been in.
func (p *page) backdrop(handle string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	file, ok := p.view.backdrops[handle]
	return file, ok
}

// plate is the picture of something its viewer saw happen.
func (p *page) plate(handle string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	file, ok := p.view.plates[handle]
	return file, ok
}

// upTo is how many lines come from the first so many events.
func upTo(lines []Line, seq int) int {
	i := slices.IndexFunc(lines, func(l Line) bool { return l.seq > seq })
	if i < 0 {
		return len(lines)
	}
	return i
}
