package seat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	harness "github.com/shhac/lib-agent-harness"
	"github.com/shhac/lib-agent-harness/session"
)

// BridgeCommand is the hidden command an engine runs to reach a seat's tools.
const BridgeCommand = "__tool_bridge"

// Bridge relays between an engine and the tools held by the program that
// started it.
func Bridge(ctx context.Context) error { return session.RunBridge(ctx, os.Stdin, os.Stdout) }

const (
	// toolServer is the name the engine lists the tools under, which the model
	// can see.
	toolServer = "table"
	// settling is how long a stopped turn or a closing session may take.
	settling = 15 * time.Second
)

// Sealed opens real sessions. Each has a folder of its own, a name that says
// nothing about whose it is, the tools it was given and no others.
type Sealed struct {
	// Dir holds a folder for each open session, and must be private.
	Dir string
}

// Open implements Opener. The session lives until it is closed or ctx ends.
func (o Sealed) Open(ctx context.Context, spec Spec) (Seat, error) {
	hidden, wrote := &owner{}, &messages{}
	options, folder, err := o.options(spec, hidden, wrote)
	if err != nil {
		return nil, err
	}
	s, _, err := session.Open(ctx, options, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("opening a %s session: %w", spec.Model, err), os.RemoveAll(folder))
	}
	hidden.known(s.Telemetry().Account.Email)
	return &sealed{life: ctx, session: s, folder: folder, owner: hidden, wrote: wrote}, nil
}

func (o Sealed) options(spec Spec, hidden *owner, wrote *messages) (session.Options, string, error) {
	// Claude Code keeps notes between conversations, and every seat signs in as
	// the same person, so one character could read what another wrote. A session
	// can't set this for itself, but it inherits it from this program.
	if err := os.Setenv("CLAUDE_CODE_DISABLE_AUTO_MEMORY", "1"); err != nil {
		return session.Options{}, "", err
	}
	bridge, err := ownCommand()
	if err != nil {
		return session.Options{}, "", err
	}
	// The working folder's path is told to the model, so its name is random.
	folder, err := os.MkdirTemp(o.Dir, "")
	if err != nil {
		return session.Options{}, "", err
	}
	places := map[string]string{}
	for _, name := range []string{"home", "tools", "work"} {
		places[name] = filepath.Join(folder, name)
		if err := os.Mkdir(places[name], 0o700); err != nil {
			return session.Options{}, "", errors.Join(err, os.RemoveAll(folder))
		}
	}
	return session.Options{
		Provider:     harness.Provider{Engine: harness.Engine(spec.Model.Engine)},
		Model:        spec.Model.Name,
		WorkDir:      places["work"],
		RuntimeHome:  places["home"],
		Instructions: session.Instructions{Mode: session.Append, Text: spec.Instructions},
		Context:      func(context.Context, session.ContextReason) (string, error) { return spec.Context() },
		// The restriction is what seals the session: the engine's own file,
		// shell and network tools are removed, and the library checks that they
		// are gone before anything signed in is started.
		Restriction: &session.Restriction{Tools: session.ToolHost{
			Server: toolServer, Dir: places["tools"], Bridge: bridge,
			Tools: definitions(spec.Tools), Handler: answering(spec.Tools, hidden, wrote),
		}},
	}, folder, nil
}

func ownCommand() (session.Bridge, error) {
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return session.Bridge{}, fmt.Errorf("finding this program, which carries the tools: %w", err)
	}
	return session.Bridge{Path: self, Args: []string{BridgeCommand}}, nil
}

func definitions(tools []Tool) []session.ToolDefinition {
	all := make([]session.ToolDefinition, 0, len(tools))
	for _, t := range tools {
		all = append(all, session.ToolDefinition{Name: t.Name, Description: t.Description, Schema: t.Schema})
	}
	return all
}

func answering(tools []Tool, hidden *owner, wrote *messages) session.ToolHandler {
	byName := map[string]Tool{}
	for _, t := range tools {
		byName[t.Name] = t
	}
	return session.ToolHandlerFunc(func(ctx context.Context, c session.ToolCall) (session.ToolResult, error) {
		tool, ok := byName[c.Name]
		if !ok {
			return session.ToolResult{Content: "There is no such tool.", IsError: true}, nil
		}
		if hidden.named(c.Arguments) {
			return session.ToolResult{Content: unmentionable.Error(), IsError: true}, nil
		}
		text, failed := tool.Answer(InMessage(ctx, wrote.latest()), c.Arguments)
		return session.ToolResult{Content: text, IsError: failed}, nil
	})
}

type sealed struct {
	life    context.Context
	session *session.Session
	folder  string
	owner   *owner
	wrote   *messages
}

// Turn implements Seat. The turn belongs to the session's life rather than to
// ctx, because ending the context a turn started with ends the whole session.
func (s *sealed) Turn(ctx context.Context, text string) (string, error) {
	t, err := s.session.StartTurn(s.life, session.Input{Text: text})
	if err != nil {
		return "", err
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for e := range t.Events() { // unread events would stall the session
			s.wrote.heard(e)
		}
	}()
	result, err := t.Wait(ctx)
	if ctx.Err() != nil {
		s.interrupt(t)
		err = ctx.Err()
	}
	<-drained
	if err != nil {
		return "", err
	}
	if result.Status != "completed" {
		return "", fmt.Errorf("the turn ended as %q", result.Status)
	}
	return s.owner.without(result.Text), nil
}

// interrupt stops a turn and waits until none of its tool calls can still land.
func (s *sealed) interrupt(t *session.Turn) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.life), settling)
	defer cancel()
	_ = s.session.Interrupt(ctx, t.ID())
	_, _ = t.Wait(ctx)
	_ = s.session.AwaitToolsSettled(ctx)
}

// Close implements Seat. The folder goes too: a conversation is never resumed,
// since everything worth keeping is in the game's log.
func (s *sealed) Close() {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.life), settling)
	defer cancel()
	_, _ = s.session.Release(ctx)
	_ = os.RemoveAll(s.folder)
}
