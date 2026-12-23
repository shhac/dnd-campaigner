// Package tailnet opens a page on this computer to the owner's other devices,
// over their private Tailscale network and never the public internet.
package tailnet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const patience = 20 * time.Second

// Route is a way in that lasts until Close, or until this program ends.
type Route struct {
	Host string // as a browser's Host header has it
	// Owner is who this computer is signed in to Tailscale as, or empty when it
	// belongs to the network and not to a person.
	Owner string

	cmd  *exec.Cmd
	done chan struct{}
}

func (r *Route) URL() string { return "https://" + r.Host + "/" }

func (r *Route) Close() {
	_ = r.stop()
	<-r.done
}

// stop reaches everything tailscale started. On a Mac the command is a script
// that runs the real one, which would otherwise outlive it and keep the port.
func (r *Route) stop() error { return syscall.Kill(-r.cmd.Process.Pid, syscall.SIGTERM) }

// Open sends the network's requests for an HTTPS port to an address on this
// computer. It runs tailscale in the foreground, which takes its route away
// again when it stops and refuses a port that something else is using.
func Open(ctx context.Context, port int, local string) (*Route, error) {
	me, err := self(ctx)
	if err != nil {
		return nil, err
	}
	r := &Route{Host: me.host(port), Owner: me.owner, done: make(chan struct{})}
	said := &output{wanted: strings.TrimSuffix(r.URL(), "/"), found: make(chan struct{})}
	r.cmd = exec.CommandContext(ctx, "tailscale", "serve", "--yes", "--https="+strconv.Itoa(port), "http://"+local)
	r.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r.cmd.Cancel = r.stop
	r.cmd.Stdout, r.cmd.Stderr = said, said
	if err := r.cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting tailscale: %w", err)
	}
	go func() {
		_ = r.cmd.Wait() // what went wrong is in what it said
		close(r.done)
	}()
	select {
	case <-said.found:
		return r, nil
	case <-r.done:
	case <-time.After(patience):
		r.Close()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, fmt.Errorf("tailscale wouldn't open port %d, so try another with --tailscale-port. It said:\n%s", port, said)
}

type node struct{ name, owner string }

func (n node) host(port int) string {
	if port == 443 {
		return n.name
	}
	return n.name + ":" + strconv.Itoa(port)
}

func self(ctx context.Context) (node, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return node{}, errors.New("--tailscale needs Tailscale's `tailscale` command, which isn't installed")
	}
	if err != nil {
		return node{}, fmt.Errorf("asking tailscale about this computer: %w", err)
	}
	return read(raw)
}

func read(status []byte) (node, error) {
	var s struct {
		BackendState string
		Self         struct {
			DNSName string
			UserID  int64
			Tags    []string
		}
		User map[string]struct{ LoginName string }
	}
	if err := json.Unmarshal(status, &s); err != nil {
		return node{}, fmt.Errorf("reading what tailscale said about this computer: %w", err)
	}
	if s.BackendState != "Running" {
		return node{}, errors.New("Tailscale isn't connected on this computer")
	}
	n := node{name: strings.ToLower(strings.TrimSuffix(s.Self.DNSName, "."))}
	if n.name == "" {
		return node{}, errors.New("this computer has no name on its Tailscale network, which needs MagicDNS turned on")
	}
	if len(s.Self.Tags) == 0 {
		n.owner = s.User[strconv.FormatInt(s.Self.UserID, 10)].LoginName
	}
	return n, nil
}

// output keeps what a program says, and tells when it has said something.
type output struct {
	wanted string
	found  chan struct{}

	mu   sync.Mutex
	text strings.Builder
	told bool
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.text.Write(p)
	if !o.told && strings.Contains(o.text.String(), o.wanted) {
		o.told = true
		close(o.found)
	}
	return len(p), nil
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return strings.TrimSpace(o.text.String())
}
