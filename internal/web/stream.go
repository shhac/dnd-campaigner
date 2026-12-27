package web

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// hello is the first thing an open page is sent.
type hello struct {
	Run     string `json:"run"`
	Page    string `json:"page"`
	Title   string `json:"title"`
	Style   Style  `json:"style"`
	As      string `json:"as"`
	Private bool   `json:"private"`
	Cover   string `json:"cover"`
	At      int    `json:"at"` // how many lines come before the one to show
	Lines   []Line `json:"lines"`
	Live    live   `json:"live"`
	// Menu is whether this page can leave the game for the menu.
	Menu  bool    `json:"menu,omitempty"`
	Self  *self   `json:"self,omitempty"`  // for whoever is being looked through
	Began []sheet `json:"began,omitempty"` // how things stood as play began, for somebody watching everyone
}

// viewer is who a request looks as. A page that doesn't say is given the eyes the
// game was last read through, and never everybody's instead. Someone watching the
// whole table starts with or without the private parts as the owner asked, and can
// change it.
func (s *Server) viewer(r *http.Request) (Viewer, bool) {
	asked := r.URL.Query()
	if s.Left != nil && !asked.Has("as") && !asked.Has("private") {
		if slices.Contains(s.party(), s.Left.As) {
			return Viewer{As: s.Left.As}, true
		}
		return Viewer{Private: s.Left.Private || s.Private}, true
	}
	as := asked.Get("as")
	if as == "" {
		private, err := strconv.ParseBool(asked.Get("private"))
		return Viewer{Private: private || (err != nil && s.Private)}, true
	}
	id, ok := s.whose(as)
	return Viewer{As: id}, ok
}

// party is everybody whose eyes could be looked through. The dead are still
// among them, because whoever was playing one may go on watching or turn away.
func (s *Server) party() []string {
	now := game.Replay(s.Events())
	return append(slices.Clone(s.Campaign.Playing(now)), now.Dead...)
}

// eyes are who in the party the person watching can choose to be, as they'd be
// introduced to a stranger.
func (s *Server) eyes(p *page) []Person {
	var all []Person
	for _, id := range p.around() {
		c, _ := s.Campaign.Character(id)
		one := Person{ID: s.look.handle(id), Name: c.Name, Party: true, Colour: s.look.party[id], Line: s.Campaign.Cover.Lines[id]}
		if drawn, ok := s.Gallery.Of(id, art.Usual, art.Neutral); ok {
			one.Look, one.Head = art.Usual, &drawn.Head
		}
		all = append(all, one)
	}
	return all
}

// moment is the last event that someone changing whose eyes they look through is
// done with. They stay at the same moment, which the page they had open knows.
func (s *Server) moment(r *http.Request, before *page) int {
	n, err := strconv.Atoi(r.URL.Query().Get("line"))
	if err != nil || before == nil {
		return 0
	}
	lines := before.catchUp()
	if n < 1 || n > len(lines) {
		return 0
	}
	return lines[n-1].seq - 1
}

// events streams one viewer's lines as they come.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	viewer, ok := s.viewer(r)
	if !ok {
		http.Error(w, "Nobody here goes by that.", http.StatusNotFound)
		return
	}
	p := &page{id: rand.Text(), view: newView(viewer, s.Campaign, s.look), all: s.Events}
	before := s.pace.page(r.URL.Query().Get("was"))
	if p.hand = p.id; before != nil {
		p.hand = before.hand
	}
	moment := s.moment(r, before)
	if moment > 0 {
		s.keep(p, moment)
	}
	s.pace.join(p, before, moment)
	defer s.pace.leave(p)

	w.Header().Set("Content-Type", "text/event-stream")
	out := stream{w, http.NewResponseController(w)}
	// What to wait on is always fetched before the lines are, so that anything
	// happening in between is noticed.
	now, part, read, moved := s.pace.now()
	if moment == 0 {
		moment = read
	}
	lines := p.catchUp()
	now = s.seen(p, now, part)
	h := s.greeting(p, moment, lines, now)
	h.Menu = canLeave(r)
	if out.send("hello", h) != nil {
		return
	}
	s.follow(r.Context(), out, p, len(lines), now, moved)
	if s.life.Err() != nil {
		_ = out.send("gone", nil) // there's something else at this address now
	}
}

func (s *Server) greeting(p *page, moment int, lines []Line, now live) hello {
	h := hello{Run: s.run, Page: p.id, Title: s.Campaign.Title, Style: s.Theme.Style, Private: p.view.Secrets(),
		Cover: s.Campaign.Cover.Text, At: upTo(lines, moment), Lines: append([]Line{}, lines...), Live: now} // never null, even before anything has happened
	if !p.view.Everyone() {
		h.As, h.Self = s.look.handle(p.view.As), s.selfOf(p.view.As)
		return h
	}
	if now.Begun {
		for _, d := range s.Campaign.ForParty() {
			h.Began = append(h.Began, sheet{titled(d), body(d.Text)})
		}
	}
	return h
}

// follow sends whatever is new until the page closes.
func (s *Server) follow(ctx context.Context, out stream, p *page, sent int, now live, moved chan struct{}) {
	still := time.NewTicker(20 * time.Second)
	defer still.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-still.C:
			if out.beat() != nil {
				return
			}
			continue
		case <-moved:
		}
		var then live
		var part taking
		then, part, _, moved = s.pace.now()
		if lines := p.catchUp(); len(lines) > sent {
			if out.send("lines", lines[sent:]) != nil {
				return
			}
			sent = len(lines)
		}
		if again := p.again(sent); len(again) > 0 && out.send("again", again) != nil {
			return
		}
		then = s.seen(p, then, part)
		if reflect.DeepEqual(then, now) {
			continue
		}
		if out.send("live", then) != nil {
			return
		}
		now = then
	}
}

type stream struct {
	w     http.ResponseWriter
	flush *http.ResponseController
}

func (s stream) send(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, data); err != nil {
		return err
	}
	return s.flush.Flush()
}

func (s stream) beat() error {
	if _, err := s.w.Write([]byte(":\n\n")); err != nil {
		return err
	}
	return s.flush.Flush()
}

// seen is what's going on, as one page is told it.
func (s *Server) seen(p *page, now live, t taking) live {
	now.Thinking = p.thinker(now.Thinking)
	now.Open = t.seats != nil && !now.Over
	now.Eyes = s.eyes(p)
	now.Past, now.Begun = p.past()
	now.Level = p.level()
	now.Played = nil
	for _, id := range t.sat {
		now.Played = append(now.Played, s.look.handle(id))
	}
	now.Nudged = s.nudged(p, t)
	if now.Staying = nil; t.seats != nil && p.view.Everyone() {
		now.Staying = p.view.handles(t.seats.Staying())
	}
	if as := p.view.As; as != "" && as == t.asked && slices.Contains(t.sat, as) {
		now.Yours, now.Thinks = "turn", t.seats.Thinks()
		if t.only != "" {
			now.Yours = string(t.only)
		}
		switch t.only {
		case game.Offered:
			now.Offer = s.offer(as)
		case game.Struck:
			if now.Threat = s.threat(as); now.Threat == nil {
				now.Yours = "" // they've just answered it
			}
		}
	}
	return now
}

// threat is the attack somebody has been asked about.
func (s *Server) threat(id string) *Threat {
	blow := game.Replay(s.Events()).Blow
	if blow == nil || blow.Asked == nil || blow.Asked.Actor != id {
		return nil
	}
	return &Threat{Text: blow.Asked.For(id).Text, Options: blow.Asked.Options}
}

// nudged is what characters are still to be told, as one page may know it.
func (s *Server) nudged(p *page, t taking) map[string]string {
	if t.seats == nil {
		return nil
	}
	all := map[string]string{}
	for id, text := range t.seats.Nudged() {
		if !t.mayRead(p, id) {
			text = ""
		}
		all[s.look.handle(id)] = text
	}
	return all
}
