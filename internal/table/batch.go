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
	// tellingElsewhere are those that go ahead all the same if they're only for people
	// somewhere else, whom what was refused has nothing to do with.
	tellingElsewhere = []string{"narrate", "cue", "check", "no_roll", "change_hands", "introduce", "hurt", "condition", "eat_drink"}
	// playerSteps is the same for everybody else. What they think and write down goes ahead.
	playerSteps = []string{"say", "act", "try", "go", "give", "take", "wear", "ready", "wait", "pass"}
	// noWays are refusals that there's nothing to put right about.
	noWays = []error{handedOver, allOver, coming, waiting, plenty, saidPlenty, notYourTurn, noTime, notWaiting, sessionOver}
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
	broken   *heldCall // what was refused last, until it's done or sent again some other way
	insists  bool      // and whether it goes through if it's just what they mean
}

type heldCall struct {
	tool      seat.Tool
	arguments json.RawMessage
}

type goOnArgs struct {
	Anyway bool `json:"anyway"`
}

func (t *Table) inOrder(tools []seat.Tool) []seat.Tool {
	g := &batches{table: t, steps: tellingSteps, resumes: true, waits: func(tool string) bool { return !slices.Contains(tellingApart, tool) }}
	tools = append(tools, seat.NewTool("go_on", "Once you've put right what was refused, have everything that was held up behind it done, in order, just as you sent it.",
		seat.Object(seat.Maybe(seat.Flag("anyway", "true if you were told that you could do what was refused again just as it was, and you mean it. That's done first, so you needn't write it out again."))),
		func(ctx context.Context, a goOnArgs) (string, error) { return g.goOn(ctx, a.Anyway) }))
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
				if g.elsewhere(heldCall{tool, arguments}) {
					return g.aside(ctx, tool, arguments)
				}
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
		g.during, g.held, g.refused, g.broken = now, nil, "", nil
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
	before := g.cautions()
	answer, err := tool.Run(ctx, arguments)
	if again := (heldCall{tool, arguments}); err == nil && g.broken != nil && g.broken.tool.Name == tool.Name && !g.apart(*g.broken, again) {
		g.broken = nil
	}
	if err == nil || !slices.Contains(g.steps, tool.Name) || slices.ContainsFunc(noWays, func(no error) bool { return errors.Is(err, no) }) {
		return answer, err
	}
	g.refused, g.broken = tool.Name, &heldCall{tool, slices.Clone(arguments)}
	g.insists = g.cautions() > before
	if g.resumes && g.insists && seat.Refused(err) {
		return "", seat.Refuse("%s (Or go_on with anyway does it just as it was, and then whatever you sent after it.)", err)
	}
	return answer, err
}

// cautions is how often whoever's turn it is has been stopped for something that goes
// through the second time.
func (g *batches) cautions() int {
	g.table.mu.Lock()
	defer g.table.mu.Unlock()
	if now := g.table.turn; now != nil {
		return len(now.warned) + len(now.stopped)
	}
	return 0
}

// elsewhere is whether something is only for people whom what was refused, and what's
// held up behind it, have nothing to do with, because they're somewhere else.
func (g *batches) elsewhere(next heldCall) bool {
	if !g.resumes || g.broken == nil || !slices.Contains(tellingElsewhere, next.tool.Name) {
		return false
	}
	if next.tool.Name == "cue" && g.speechless() { // nobody is cued while words are still to be heard
		return false
	}
	return g.apart(*g.broken, next) && !slices.ContainsFunc(g.held, func(h heldCall) bool { return !g.apart(h, next) })
}

// apart is whether two calls are plainly about different people in different places.
func (g *batches) apart(one, other heldCall) bool {
	these, those := g.about(one.tool.Name, one.arguments), g.about(other.tool.Name, other.arguments)
	return len(these) > 0 && len(those) > 0 && !slices.ContainsFunc(these, func(id string) bool { return slices.Contains(those, id) })
}

// speechless is whether the GM's words are among what was refused or is held up.
func (g *batches) speechless() bool {
	return slices.ContainsFunc(slices.Concat(g.held, []heldCall{*g.broken}), func(h heldCall) bool { return h.tool.Name == "narrate" })
}

// aside does something for people elsewhere. What was refused is still to be put right,
// and if it was words then nobody has heard them, whoever has heard these.
func (g *batches) aside(ctx context.Context, tool seat.Tool, arguments json.RawMessage) (string, error) {
	answer, err := tool.Run(ctx, arguments)
	if tool.Name == "narrate" && g.speechless() {
		g.table.unsaidNow()
	}
	return answer, err
}

// about is whom a call has to do with: whoever it names, everybody with them, and
// everybody where it would put them. It's nobody if that can't be told, or if it's
// something that goes for everybody, such as time going by.
func (g *batches) about(tool string, arguments json.RawMessage) []string {
	if tool != "move" && !slices.Contains(tellingElsewhere, tool) {
		return nil
	}
	named := g.named(arguments)
	ids, err := g.table.people(named.who)
	if err != nil {
		return nil
	}
	s, all := g.table.state(), []string{}
	for _, id := range ids {
		all = append(all, s.Beside(id)...)
	}
	if len(all) > 0 && named.place != "" {
		all = append(all, s.Company(g.table.samePlace(named.place))...)
	}
	return all
}

type namedIn struct {
	who   []string
	place string
}

// named is whoever a call names, in whichever field, and the place.
func (g *batches) named(arguments json.RawMessage) namedIn {
	var fields map[string]json.RawMessage
	var in namedIn
	if json.Unmarshal(arguments, &fields) != nil {
		return in
	}
	_ = json.Unmarshal(fields["place"], &in.place)
	for _, field := range []string{"who", "to", "from", "into", "seen_by"} {
		var one string
		var several []string
		switch {
		case json.Unmarshal(fields[field], &one) == nil && strings.TrimSpace(one) != "":
			in.who = append(in.who, one)
		case json.Unmarshal(fields[field], &several) == nil:
			in.who = append(in.who, several...)
		}
	}
	return in
}

// called is a call in a few words, so that several of the same kind can be told apart.
func (g *batches) called(h heldCall) string {
	if who := g.named(h.arguments).who; len(who) > 0 {
		return h.tool.Name + " (" + strings.Join(who, ", ") + ")"
	}
	return h.tool.Name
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

// goOn does what was held up, as far as the next thing that's refused. If they insist
// on what was refused before it, that goes first.
func (g *batches) goOn(ctx context.Context, anyway bool) (string, error) {
	var done []string
	switch {
	case anyway && g.broken != nil && !g.insists:
		return "", seat.Refuse("%s can't be done as it was. Put it right and send it again.", g.called(*g.broken))
	case anyway && g.broken != nil:
		g.held = append([]heldCall{*g.broken}, g.held...)
	case len(g.held) == 0:
		return "", seat.Refuse("Nothing is held up.")
	case g.broken != nil:
		done = append(done, g.called(*g.broken)+": still not done. It was refused, and you haven't sent it again.")
	}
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
		done = append(done, fmt.Sprintf("%s: %s", g.called(next), answer))
		if err != nil && g.refused != "" {
			g.stale = false
			if len(g.held) > 0 {
				var waiting []string
				for _, h := range g.held {
					waiting = append(waiting, g.called(h))
				}
				done = append(done, "What came after that is still held up: "+strings.Join(waiting, ", ")+". Put it right, then use go_on again.")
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
