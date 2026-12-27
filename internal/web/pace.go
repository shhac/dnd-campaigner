package web

import (
	"context"
	"slices"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// pace keeps the game from running ahead of whoever is reading it. One turn is
// prepared while they read another, and the next waits.
type pace struct {
	mu    sync.Mutex
	moved chan struct{} // closed and replaced whenever something here changes
	pages []*page       // open pages, the one in charge last
	live
	taking

	read     int // the last event the reader is done with
	last     int // how much had happened when the latest turn began
	previous int // and the one before
}

// live is what is going on just now, as pages are told it.
type live struct {
	Thinking string `json:"thinking"`
	Paused   bool   `json:"paused"`
	Free     bool   `json:"free"` // the game doesn't wait for a reader
	Held     bool   `json:"held"` // the table is waiting for the reader
	Over     bool   `json:"over"`
	Broke    bool   `json:"broke,omitempty"` // it's over because something went wrong
	Open     bool   `json:"open"`            // people can sit down
	Choosing bool   `json:"choosing"`        // the game waits to be told how somebody wants to play
	// Eyes are who in the party this page could look through or play.
	Eyes []Person `json:"eyes"`
	// Past changes when the prologue ends, and with it what a player's own pages say.
	Past game.Past `json:"past"`
	// Begun is whether the story has opened, when how things stood can be told.
	Begun bool `json:"begun"`
	// Level goes up with whoever this page looks through, and their own pages with it.
	Level int `json:"level,omitempty"`
	// Played are the characters that people are playing, and Yours is what the
	// one this page looks through has to do now: a turn, their journal, something
	// about the attack in Threat, or choosing how they've grown, from what's in
	// Offer.
	Played []string `json:"played,omitempty"`
	Yours  string   `json:"yours,omitempty"`
	Offer  *Offer   `json:"offer,omitempty"`
	Threat *Threat  `json:"threat,omitempty"`
	// Nudged is what characters are still to be told. The words are left out for
	// a page that has no business reading them.
	Nudged map[string]string `json:"nudged,omitempty"`
	// Staying are who play has been told to stay with, for somebody watching everyone.
	Staying []string `json:"staying,omitempty"`
	// Thinks is whether whoever plays somebody can call things to mind, and get ready.
	Thinks bool `json:"thinks,omitempty"`
}

// newPace starts with the reader done with this many events. If there are more, one
// turn is prepared while they catch up.
func newPace(read int) *pace {
	return &pace{moved: make(chan struct{}), read: read, last: read, previous: read}
}

// change alters the pace and tells everyone waiting on it.
func (p *pace) change(do func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	do()
	close(p.moved)
	p.moved = make(chan struct{})
}

// now is what is going on and who takes part, how far the reader has got, and
// what to wait on for any of it to change.
func (p *pace) now() (live, taking, int, chan struct{}) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.live, p.taking, p.read, p.moved
}

// hold waits until the reader is ready for another turn. happened is how many
// events there are so far.
func (p *pace) hold(ctx context.Context, happened int) error {
	p.change(func() { p.previous, p.last, p.Held = p.last, happened, true })
	defer p.change(func() { p.Held = false })
	return p.until(ctx, p.ready)
}

// choose waits until somebody has said how they want to play.
func (p *pace) choose(ctx context.Context) error {
	p.change(func() { p.Choosing = true })
	defer p.change(func() { p.Choosing = false })
	return p.until(ctx, func() bool { return !p.Choosing })
}

// until waits for something about the pace, which it asks with the lock held.
func (p *pace) until(ctx context.Context, is func() bool) error {
	for {
		p.mu.Lock()
		ready, moved := is(), p.moved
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
	if p.Paused || len(p.pages) == 0 {
		return false
	}
	return p.Free || p.read >= p.pages[len(p.pages)-1].lastShown(p.previous)
}

// join adds a page that has been opened. It isn't in charge until somebody uses
// it, unless it takes over from the page that was.
func (p *pace) join(who, after *page, read int) {
	p.change(func() {
		p.pages = slices.Insert(p.pages, slices.Index(p.pages, after)+1, who)
		p.read = max(p.read, read)
	})
}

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

// page is an open page by its number, or nil.
func (p *pace) page(id string) *page {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.pages, func(o *page) bool { return o.id == id })
	if i < 0 {
		return nil
	}
	return p.pages[i]
}
