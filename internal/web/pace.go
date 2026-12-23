package web

import (
	"context"
	"slices"
	"sync"
)

// pace keeps the game from running ahead of whoever is reading it. One turn is
// prepared while they read another, and the next waits.
type pace struct {
	mu     sync.Mutex
	moved  chan struct{} // closed and replaced whenever something here changes
	pages  []*page       // open pages, the one in charge last
	paused bool
	free   bool // the game doesn't wait for a reader

	read     int // the last event the reader is done with
	last     int // how much had happened when the latest turn began
	previous int // and the one before
	held     bool
	thinking string
	over     bool
}

func newPace(already int) *pace {
	return &pace{moved: make(chan struct{}), read: already, last: already, previous: already}
}

// change alters the pace and tells everyone waiting on it.
func (p *pace) change(do func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	do()
	close(p.moved)
	p.moved = make(chan struct{})
}

// hold waits until the reader is ready for another turn. happened is how many
// events there are so far.
func (p *pace) hold(ctx context.Context, happened int) error {
	p.change(func() { p.previous, p.last, p.held = p.last, happened, true })
	defer p.change(func() { p.held = false })
	for {
		p.mu.Lock()
		ready, moved := p.ready(), p.moved
		p.mu.Unlock()
		if ready {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-moved:
		}
	}
}

// ready is whether the reader is done with everything before the turn just
// played. Only what their page shows counts, or a turn played where they can't
// see would keep the game waiting for ever.
func (p *pace) ready() bool {
	if p.paused {
		return false
	}
	if p.free {
		return true
	}
	if len(p.pages) == 0 {
		return false
	}
	return p.read >= p.pages[len(p.pages)-1].lastShown(p.previous)
}

func (p *pace) join(who *page) { p.change(func() { p.pages = append(p.pages, who) }) }

func (p *pace) leave(who *page) {
	p.change(func() { p.pages = slices.DeleteFunc(p.pages, func(o *page) bool { return o == who }) })
}

// lead puts a page in charge, because someone has just used it.
func (p *pace) lead(who *page) {
	i := slices.Index(p.pages, who)
	if i < 0 || i == len(p.pages)-1 {
		return
	}
	p.pages = append(slices.Delete(p.pages, i, i+1), who)
}
