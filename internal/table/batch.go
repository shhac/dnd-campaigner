package table

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file is about tools that are used together. A model often sends several at
// once, and thinks of the later ones as though the earlier ones had worked.

var (
	// tellingSteps are the GM's tools that move the story on. Once one is refused,
	// everything sent after it waits, apart from what changes nothing for anybody.
	tellingSteps = []string{"narrate", "move", "enter", "exit", "arrive", "cue", "check", "no_roll", "strike", "attack", "hurt", "pass_time", "rest", "end_beat", "hand_over"}
	tellingApart = []string{"read", "note", "answer_player", "go_on"}
	// playerSteps is the same for everybody else. What they think and write down goes ahead.
	playerSteps = []string{"say", "act", "try", "go", "give", "take", "wear", "ready", "wait", "pass"}
	// noWays are refusals that there's nothing to put right about.
	noWays = []error{handedOver, allOver, coming, waiting, plenty, saidPlenty, notYourTurn, noTime, sessionOver}
)

// batches is one conversation's tools, used one at a time in the order they were
// asked for. Reading something first can take a while, and what came after it mustn't
// overtake it.
type batches struct {
	table    *Table
	steps    []string
	waits    func(tool string) bool
	resumes  bool // whether what's held up can be gone on with, by go_on
	line     sync.Mutex
	during   *turn
	answered time.Time
	message  int // which of the model's messages the last call was in
	refused  string
	stale    bool // whether what's held up was sent before the latest refusal
	held     []heldCall
}

type heldCall struct {
	tool      seat.Tool
	arguments json.RawMessage
}

func (t *Table) inOrder(tools []seat.Tool) []seat.Tool {
	g := &batches{table: t, steps: tellingSteps, resumes: true, waits: func(tool string) bool { return !slices.Contains(tellingApart, tool) }}
	tools = append(tools, seat.NewTool("go_on", "Once you've put right what was refused, have everything that was held up behind it done, in order, just as you sent it.",
		seat.Object(), func(ctx context.Context, _ struct{}) (string, error) { return g.goOn(ctx) }))
	return g.wrap(tools)
}

// inStep does the same for somebody who isn't the GM.
func (t *Table) inStep(tools []seat.Tool) []seat.Tool {
	g := &batches{table: t, steps: playerSteps, waits: func(tool string) bool { return slices.Contains(playerSteps, tool) }}
	return g.wrap(tools)
}

func (g *batches) wrap(tools []seat.Tool) []seat.Tool {
	wrapped := slices.Clone(tools)
	for i, tool := range tools {
		wrapped[i].Run = func(ctx context.Context, arguments json.RawMessage) (string, error) {
			sent := time.Now()
			g.line.Lock()
			defer g.line.Unlock()
			defer func() { g.answered = time.Now() }()
			g.begin(sent, seat.Message(ctx))
			if g.refused != "" && tool.Name == "go_on" {
				return "", seat.Refuse("%s was refused, so put that right first.", g.refused)
			}
			if g.refused != "" && g.waits(tool.Name) {
				return "", g.hold(tool, arguments)
			}
			g.held = slices.DeleteFunc(g.held, func(h heldCall) bool { // it's being sent again
				return h.tool.Name == tool.Name && bytes.Equal(h.arguments, arguments)
			})
			return g.run(ctx, tool, arguments)
		}
	}
	return wrapped
}

// begin forgets a refusal once somebody has read it, and what was held up once
// another turn has come.
func (g *batches) begin(sent time.Time, message int) {
	g.table.mu.Lock()
	now := g.table.turn
	g.table.mu.Unlock()
	if now != g.during {
		g.during, g.held, g.refused = now, nil, ""
	}
	if g.hasRead(sent, message) {
		g.heard(now)
		g.refused, g.stale = "", true
	}
	g.message = message
}

// hasRead is whether whoever sent this had read the last answer. What's in the same
// message as the call before was written without it. Where an engine doesn't number
// messages, a call that comes sooner after an answer than anybody could have read it
// was sent along with the one before.
func (g *batches) hasRead(sent time.Time, message int) bool {
	if message > 0 {
		return message != g.message
	}
	return sent.Sub(g.answered) >= g.table.Reflex
}

// heard notes that they've read the last answer. If that was to something they tried,
// they've nothing more to say, unless they're putting right what they said with it.
func (g *batches) heard(now *turn) {
	if now == nil {
		return
	}
	g.table.mu.Lock()
	defer g.table.mu.Unlock()
	now.breath = !now.tried || now.breath && g.refused == "say"
}

func (g *batches) run(ctx context.Context, tool seat.Tool, arguments json.RawMessage) (string, error) {
	answer, err := tool.Run(ctx, arguments)
	if err != nil && slices.Contains(g.steps, tool.Name) && !slices.ContainsFunc(noWays, func(no error) bool { return errors.Is(err, no) }) {
		g.refused = tool.Name
	}
	return answer, err
}

// hold keeps a call for later, in place of any held up before the latest refusal,
// since those have been sent again in some other way.
func (g *batches) hold(tool seat.Tool, arguments json.RawMessage) error {
	if tool.Name == "narrate" {
		g.table.unsaidNow()
	}
	if !g.resumes {
		return seat.Refuse("Not done, because you sent this before hearing that %s was refused. Settle that first. Then do this again, if you still would.", g.refused)
	}
	if g.stale {
		g.held, g.stale = nil, false
	}
	g.held = append(g.held, heldCall{tool, slices.Clone(arguments)})
	return seat.Refuse("Not done yet, because you sent this before hearing that %s was refused. Put that right first. Then use go_on, which does this and whatever else you sent after it, in order. If it doesn't hold any more, send something else instead.", g.refused)
}

// goOn does what was held up, as far as the next thing that's refused.
func (g *batches) goOn(ctx context.Context) (string, error) {
	if len(g.held) == 0 {
		return "", seat.Refuse("Nothing is held up.")
	}
	var done []string
	for len(g.held) > 0 {
		next := g.held[0]
		g.held = g.held[1:]
		answer, err := g.run(ctx, next.tool, next.arguments)
		if err != nil && !seat.Refused(err) {
			return "", err
		}
		if err != nil {
			answer = err.Error()
		}
		done = append(done, fmt.Sprintf("%s: %s", next.tool.Name, answer))
		if err != nil && g.refused != "" {
			g.stale = false
			if len(g.held) > 0 {
				done = append(done, "What came after that is still held up. Put it right, then use go_on again.")
			}
			break
		}
	}
	return strings.Join(done, "\n"), nil
}

// unsaidNow notes that the GM's words didn't get through.
func (t *Table) unsaidNow() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.turn != nil && t.turn.who == game.GM {
		t.turn.unsaid = true
	}
}
