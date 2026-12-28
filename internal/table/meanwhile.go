package table

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file holds back what the GM tells people who are somewhere else, until
// play gets to them. A GM sets every scene going at once, and somebody watching
// was carried back and forth between them, a line at a time.

// held is what has been told and not yet recorded.
type held struct {
	mu    sync.Mutex // the table's own is often held already
	waits []game.Event
}

// write records an event. Anything still held for somebody who witnesses it comes
// first, so that nobody ever learns things out of order.
func (t *Table) write(e game.Event) (game.Event, error) {
	e.Text = plainly(e.Text)
	t.held.mu.Lock()
	defer t.held.mu.Unlock()
	if err := t.release(func(h game.Event) bool { return overdue(e, h) }); err != nil {
		return e, err
	}
	e.Guises = t.passingFor(e)
	return t.Log.Record(e)
}

var (
	stageMark = regexp.MustCompile(`(?i)\s*</?(?:break|pause|beat|sigh|silence|laugh|whisper|em|i|b)\s*/?>\s*`)
	unescaper = strings.NewReplacer(`\"`, `"`, `\'`, `'`)
)

// plainly takes out what a model sometimes writes as if for a machine, which people
// would otherwise read, or hear said aloud.
func plainly(text string) string {
	return unescaper.Replace(strings.TrimSpace(stageMark.ReplaceAllString(text, " ")))
}

// overdue is whether something held back has to be told before this.
func overdue(e, h game.Event) bool {
	switch e.Kind {
	case game.Beat, game.Session, game.Prologue:
		return true
	case game.Time:
		if e.Crept() {
			return false
		}
	case game.Described, game.Altered, game.Introduced, game.Promised, game.Setting, game.Aimed, game.Face, game.Fitted, game.Sorted, game.Pictured, game.Passing, game.Ate, game.Noted, game.Counted, game.Aside, game.Weather, game.Soaked:
		return false // these only say how things stand, whenever they're shown
	}
	return slices.ContainsFunc(h.SeenBy, func(id string) bool { return id != game.GM && e.Witnessed(id) })
}

// later holds something back if everyone it's for is away from where play is, and
// says whether it did.
func (t *Table) later(e game.Event) bool {
	for _, id := range e.SeenBy {
		if id == game.GM {
			continue
		}
		if len(t.able(t.state().At(t.view.place))) == 0 { // a scene begins wherever the GM first describes
			t.cameTo(t.whereabouts(id))
		}
		if t.inView(id) {
			return false
		}
	}
	t.held.mu.Lock()
	defer t.held.mu.Unlock()
	t.held.waits = append(t.held.waits, e)
	return true
}

// letGo records whatever is held for somebody, or for anybody when nobody is
// named.
func (t *Table) letGo(who string) error {
	t.held.mu.Lock()
	defer t.held.mu.Unlock()
	return t.release(func(h game.Event) bool { return who == "" || h.Witnessed(who) })
}

// release records what's held and due. The caller holds the lock.
func (t *Table) release(due func(game.Event) bool) error {
	first := slices.Clone(t.held.waits)
	t.held.waits = slices.DeleteFunc(t.held.waits, due)
	for _, h := range first {
		if !due(h) {
			continue
		}
		if _, err := t.Log.Record(h); err != nil {
			return err
		}
	}
	return nil
}

// heldBack is whatever is held back still.
func (t *Table) heldBack() []game.Event {
	t.held.mu.Lock()
	defer t.held.mu.Unlock()
	return slices.Clone(t.held.waits)
}

// untold is whether some words are held back still.
func (t *Table) untold(words string) bool {
	t.held.mu.Lock()
	defer t.held.mu.Unlock()
	return slices.ContainsFunc(t.held.waits, func(h game.Event) bool { return seat.Quotes(h.Text, words) })
}

// yetToCome reminds the GM of what play hasn't got to.
func (t *Table) yetToCome() []string {
	t.held.mu.Lock()
	defer t.held.mu.Unlock()
	var lines []string
	for _, h := range t.held.waits {
		lines = append(lines, fmt.Sprintf("Told to %s, and they'll have it when play gets to them: %s", strings.Join(t.names(h.SeenBy[1:]), ", "), h.Text))
	}
	return lines
}
