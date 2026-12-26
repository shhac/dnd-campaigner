package table

import "context"

// maxDrawing is how many people and places are drawn at a time.
const maxDrawing = 2

// studio is where pictures are drawn while play goes on without them.
type studio struct {
	desks chan struct{}
	done  chan func() error // what to do about each one that's finished
}

func newStudio() studio {
	return studio{desks: make(chan struct{}, maxDrawing), done: make(chan func() error, maxDrawn+maxPlaces+maxMoments+maxTried)}
}

// atADesk draws something once there's room to, and does what that comes back
// with between turns.
func (t *Table) atADesk(draw func(context.Context) func() error) {
	ctx := t.life
	t.work.Go(func() {
		select {
		case t.studio.desks <- struct{}{}:
		case <-ctx.Done():
			return
		}
		defer func() { <-t.studio.desks }()
		t.studio.done <- draw(ctx)
	})
}

// undrawn tells the owner why there won't be a picture. Play goes on without.
func (t *Table) undrawn(err error) error {
	if t.life.Err() == nil {
		t.Status("a picture couldn't be drawn: " + err.Error())
	}
	return nil
}

// hang shows the pictures finished since the last turn, and records what has been
// counted. It happens between
// turns, so that nothing changes while somebody is speaking.
func (t *Table) hang() error {
	for {
		select {
		case show := <-t.studio.done:
			if err := show(); err != nil {
				return err
			}
		case enter := <-t.tallying.done:
			if err := enter(); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}

// pack waits for the background work, which has been told to stop, so that nothing
// is still using the game once it's put down. A picture that was finished in time
// is kept.
func (t *Table) pack() {
	t.work.Wait()
	for t.state().Open && len(t.studio.done) > 0 {
		if err := (<-t.studio.done)(); err != nil {
			t.Status("a finished picture couldn't be kept: " + err.Error())
			return
		}
	}
}
