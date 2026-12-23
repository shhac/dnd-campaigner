package seat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shhac/lib-agent-harness/session"
)

// planted is written into every instruction file an engine might pick up from
// around a seat. It must never be sent.
const planted = "THIS-FILE-WAS-NOT-GIVEN-TO-THE-SEAT"

var instructionFiles = []string{"CLAUDE.md", "CLAUDE.local.md", "AGENTS.md"}

// Prove checks, without using a model or a login, that the installed engine
// sends a seat only what it was given. The library proves the tools are gone.
// For Claude Code, this also reads a real request from a session pointed at a
// server on this machine, because the library doesn't check there for
// instructions the engine adds by itself.
func (o Sealed) Prove(ctx context.Context, spec Spec) error {
	options, folder, err := o.options(spec)
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	if err := session.VerifyRestriction(ctx, options); err != nil {
		return err
	}
	if spec.Model.Engine != "claude" {
		return nil
	}
	return inspect(ctx, options, folder, spec)
}

func inspect(ctx context.Context, options session.Options, folder string, spec Spec) error {
	for _, dir := range []string{folder, options.WorkDir} {
		for _, name := range instructionFiles {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(planted), 0o600); err != nil {
				return err
			}
		}
	}
	server, err := listen()
	if err != nil {
		return err
	}
	defer server.Close()
	if options.Provider.CLI.Binary, err = redirected(folder, server.URL()); err != nil {
		return err
	}
	s, _, err := session.Open(ctx, options, nil)
	if err != nil {
		return err
	}
	defer s.Release(context.WithoutCancel(ctx))
	t, err := s.StartTurn(ctx, session.Input{Text: "Checking only."})
	if err != nil {
		return err
	}
	go func() {
		for range t.Events() {
		}
	}()
	waiting, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	_, _ = t.Wait(waiting) // the server refuses every request, so this always fails
	return server.judge(spec)
}

// redirected writes a stand-in for the engine that runs the real one against
// url, with a key that belongs to nobody. It leaves alone a run that the
// library has already pointed at a server of its own.
func redirected(folder, url string) (string, error) {
	real, err := exec.LookPath("claude")
	if err != nil {
		return "", errors.New("claude isn't installed")
	}
	file := filepath.Join(folder, "claude")
	script := fmt.Sprintf("#!/bin/sh\nif [ -z \"$ANTHROPIC_BASE_URL\" ]; then export ANTHROPIC_BASE_URL='%s' ANTHROPIC_API_KEY=nobody MAX_RETRIES=0; fi\nexec '%s' \"$@\"\n",
		url, strings.ReplaceAll(real, "'", `'\''`))
	return file, os.WriteFile(file, []byte(script), 0o700)
}

// refusing is a local server that keeps what it is sent and refuses it.
type refusing struct {
	listener net.Listener
	mu       sync.Mutex
	requests [][]byte
}

func listen() (*refusing, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &refusing{listener: l}
	go func() { _ = http.Serve(l, r) }()
	return r, nil
}

func (r *refusing) URL() string  { return "http://" + r.listener.Addr().String() }
func (r *refusing) Close() error { return r.listener.Close() }

func (r *refusing) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
	if strings.Contains(request.URL.Path, "messages") {
		r.mu.Lock()
		r.requests = append(r.requests, body)
		r.mu.Unlock()
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"checking only"}}`)
}

func (r *refusing) judge(spec Spec) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.requests) == 0 {
		return errors.New("claude never sent a request to check")
	}
	var given []string
	for _, t := range spec.Tools {
		given = append(given, "mcp__"+toolServer+"__"+t.Name)
	}
	for _, body := range r.requests {
		if err := judge(body, given); err != nil {
			return err
		}
	}
	return nil
}

func judge(body []byte, given []string) error {
	var request struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return fmt.Errorf("claude's request couldn't be read: %w", err)
	}
	for _, t := range request.Tools {
		if !slices.Contains(given, t.Name) {
			return fmt.Errorf("claude offered a tool the seat wasn't given: %s", t.Name)
		}
	}
	for what, sign := range map[string]string{
		"an instruction file from the folders around it": planted,
		"its own memory notes":                           "MEMORY.md",
		"the state of a git repository":                  "gitStatus",
		"your email address":                             "userEmail",
	} {
		if strings.Contains(string(body), sign) {
			return fmt.Errorf("claude sent the seat %s", what)
		}
	}
	return nil
}
