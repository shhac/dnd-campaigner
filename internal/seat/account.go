package seat

import (
	"context"
	"time"

	harness "github.com/shhac/lib-agent-harness"
	"github.com/shhac/lib-agent-harness/account"
)

// asking is how long an engine may take to say who is signed in.
const asking = 30 * time.Second

// Blind is why the email address of whoever is signed in couldn't be kept out of
// a game, or nothing if it could. A game goes on either way. Only Claude Code tells
// its models the address, and asking it for that uses no model.
func Blind(ctx context.Context) string {
	ctx, done := context.WithTimeout(ctx, asking)
	defer done()
	found, err := account.Inspect(ctx, harness.Provider{Engine: harness.Claude})
	return blind(found.Account, err)
}

func blind(found harness.AccountSnapshot, err error) string {
	hidden := &owner{}
	hidden.known(found.Email)
	switch {
	case hidden.address.Load() != nil:
		return ""
	case err != nil:
		return err.Error()
	}
	return "it isn't in what Claude Code says about the account"
}
