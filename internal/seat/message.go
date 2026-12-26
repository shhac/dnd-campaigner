package seat

import (
	"context"
	"sync"

	"github.com/shhac/lib-agent-harness/session"
)

// messages numbers what a model writes, one message at a time. An engine uses each
// tool as soon as it has been written, so the first of several can be answered long
// before the last is sent, and the time between them says nothing about whether the
// answer had been read.
type messages struct {
	mu     sync.Mutex
	number int
	size   int64 // how much the model had read when it began the latest
}

// heard notes when an event shows that another message has begun: only then does
// how much the model has read change.
func (m *messages) heard(e session.Event) {
	if e.Context == nil || e.Context.UsedTokens == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if *e.Context.UsedTokens != m.size {
		m.number, m.size = m.number+1, *e.Context.UsedTokens
	}
}

func (m *messages) latest() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.number
}

type messageKey struct{}

// InMessage says which of a model's messages a tool is being used in.
func InMessage(ctx context.Context, number int) context.Context {
	return context.WithValue(ctx, messageKey{}, number)
}

// Message is which of its messages a model is using a tool in, or 0 if its engine
// doesn't say.
func Message(ctx context.Context) int {
	number, _ := ctx.Value(messageKey{}).(int)
	return number
}
