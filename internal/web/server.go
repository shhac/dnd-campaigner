// Package web shows a game in a browser on this computer, to somebody watching
// the whole table or looking through one character's eyes, and keeps the game
// from running ahead of them.
package web

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

//go:embed page
var files embed.FS

// Config is a game to show.
type Config struct {
	Campaign *campaign.Campaign
	Theme    Theme
	Gallery  art.Gallery
	Scenes   int
	// Events is everything so far.
	Events func() []game.Event
	// Finished is a game nobody is playing, to be read from its beginning.
	Finished bool
	// Private starts the page with journals, private rolls and the GM's side.
	Private bool
}

// Server is the page and everything it can ask for.
type Server struct {
	Config
	look  *look
	pace  *pace
	token string
	host  string
	http  *http.Server
	next  sync.Mutex // guards pages' numbers
	pages map[string]*page
}

// Start serves the page on this computer only, until Close.
func Start(c Config) (*Server, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("opening the page: %w", err)
	}
	already := len(c.Events())
	if c.Finished {
		already = 0
	}
	s := &Server{Config: c, look: newLook(c.Campaign, c.Theme, c.Gallery), pace: newPace(already), token: rand.Text(), host: listener.Addr().String(), pages: map[string]*page{}}
	s.pace.over = c.Finished
	s.http = &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	go s.http.Serve(listener) // it ends when the server is closed
	return s, nil
}

// URL is where to open the page. Whoever has it can see the game, so it is
// different each time.
func (s *Server) URL() string { return "http://" + s.host + "/" + s.token + "/" }

func (s *Server) Close() { _ = s.http.Close() }

// Recorded tells open pages that something has happened. It never waits, since
// the table calls it in the middle of a turn.
func (s *Server) Recorded(game.Event) { s.pace.change(func() {}) }

// Thinking says whose turn is being taken.
func (s *Server) Thinking(who string) { s.pace.change(func() { s.pace.thinking = who }) }

// Hold waits until whoever is reading is ready for another turn.
func (s *Server) Hold(ctx context.Context) error { return s.pace.hold(ctx, len(s.Events())) }

// Over says that no more is coming. The page stays, so it can be read to the end.
func (s *Server) Over() { s.pace.change(func() { s.pace.over, s.pace.thinking = true, "" }) }

func (s *Server) handler() http.Handler {
	assets, _ := fs.Sub(files, "page") // the folder is built in
	mux := http.NewServeMux()
	root := "/" + s.token + "/"
	mux.Handle("GET "+root, http.StripPrefix(root, http.FileServerFS(assets)))
	mux.HandleFunc("GET "+root+"events", s.events)
	mux.HandleFunc("GET "+root+"art/{page}/{person}/{mood}", s.picture)
	mux.HandleFunc("POST "+root+"read", s.reading)
	mux.HandleFunc("POST "+root+"pace", s.pacing)
	return s.guard(mux)
}

// guard turns away anything but this page. A website open in the same browser can
// send requests to this computer, so the address has to be exact, the token in
// it unguessable, and anything that changes the game sent by the page itself.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if r.Host != s.host {
			http.Error(w, "This page is only for this computer.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if r.Header.Get("Origin") != "http://"+s.host || kind != "application/json" {
				http.Error(w, "Only the page itself can do that.", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		}
		next.ServeHTTP(w, r)
	})
}

// page is one open copy of the page.
type page struct {
	id string

	mu    sync.Mutex
	view  *view
	taken int // how many events the view has had
	all   func() []game.Event
}

// catchUp takes in whatever has happened and returns every line so far.
func (p *page) catchUp() []Line {
	p.mu.Lock()
	defer p.mu.Unlock()
	events := p.all()
	for _, e := range events[p.taken:] {
		p.view.take(e)
	}
	p.taken = len(events)
	return p.view.lines
}

// lastShown is the last event this page shows, among the first so many.
func (p *page) lastShown(among int) int {
	last := 0
	for _, l := range p.catchUp() {
		if l.seq > among {
			break
		}
		last = l.seq
	}
	return last
}

// upTo is how many lines come from the first so many events.
func upTo(lines []Line, seq int) int {
	i := slices.IndexFunc(lines, func(l Line) bool { return l.seq > seq })
	if i < 0 {
		return len(lines)
	}
	return i
}

// thinker is who this viewer can tell is thinking. Anyone out of their sight is
// the Game Master's business, so it reads as that.
func (p *page) thinker(id string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if id == "" || id == game.GM {
		return id
	}
	_, member := p.view.campaign.Character(id)
	if slices.Contains(p.view.stage.People, id) || (member && p.view.everyone()) {
		return p.view.look.handle(id)
	}
	return game.GM
}

type (
	hello struct {
		Page    string   `json:"page"`
		Title   string   `json:"title"`
		Scenes  int      `json:"scenes"`
		Theme   Theme    `json:"theme"`
		As      string   `json:"as"`
		Private bool     `json:"private"`
		Eyes    []Person `json:"eyes"` // whose eyes can be looked through
		At      int      `json:"at"`   // how many lines come before the one to show
		Lines   []Line   `json:"lines"`
		Live    live     `json:"live"`
	}
	// live is what is going on just now.
	live struct {
		Thinking string `json:"thinking"`
		Paused   bool   `json:"paused"`
		Free     bool   `json:"free"`
		Held     bool   `json:"held"` // the table is waiting for the reader
		Over     bool   `json:"over"`
	}
)

func (s *Server) viewer(r *http.Request) (Viewer, bool) {
	as, private := r.URL.Query().Get("as"), r.URL.Query().Has("private")
	if as == "" {
		return Viewer{Private: private}, true
	}
	for _, id := range s.present() {
		if s.look.handle(id) == as {
			return Viewer{As: id, Private: true}, true
		}
	}
	return Viewer{}, false
}

func (s *Server) present() []string {
	present := game.Replay(s.Events()).Present()
	if len(present) == 0 {
		return s.Campaign.Starting
	}
	return present
}

// eyes are the party's names and colours, for the person watching to choose
// from. It is them who knows these, not whoever they're looking through.
func (s *Server) eyes() []Person {
	var all []Person
	for _, id := range s.present() {
		c, _ := s.Campaign.Character(id)
		all = append(all, Person{ID: s.look.handle(id), Name: c.Name, Party: true, Colour: s.look.party[id]})
	}
	return all
}

// from is the last event not to show again. Someone changing whose eyes they
// look through stays at the same moment, which the page they had open knows.
func (s *Server) from(r *http.Request, read int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("line"))
	s.next.Lock()
	before := s.pages[r.URL.Query().Get("was")]
	s.next.Unlock()
	if err != nil || before == nil {
		return read
	}
	lines := before.catchUp()
	if n < 1 || n > len(lines) {
		return read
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
	s.next.Lock()
	s.pages[p.id] = p
	s.next.Unlock()
	defer func() {
		s.next.Lock()
		delete(s.pages, p.id)
		s.next.Unlock()
		s.pace.leave(p)
	}()
	s.pace.join(p)
	w.Header().Set("Content-Type", "text/event-stream")
	out := stream{w, http.NewResponseController(w)}

	now, read, moved := s.live()
	lines := p.catchUp()
	sent := len(lines)
	now.Thinking = p.thinker(now.Thinking)
	theme := s.Theme
	theme.People = nil // by folder name, which the page has no use for
	if out.send("hello", hello{Page: p.id, Title: s.Campaign.Title, Scenes: s.Scenes, Theme: theme, As: r.URL.Query().Get("as"), Private: viewer.Private,
		Eyes: s.eyes(), At: upTo(lines, s.from(r, read)), Lines: lines, Live: now}) != nil {
		return
	}
	still := time.NewTicker(20 * time.Second)
	defer still.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-still.C:
			if out.beat() != nil {
				return
			}
			continue
		case <-moved:
		}
		var then live
		then, _, moved = s.live()
		if lines := p.catchUp(); len(lines) > sent {
			if out.send("lines", lines[sent:]) != nil {
				return
			}
			sent = len(lines)
		}
		if then.Thinking = p.thinker(then.Thinking); then != now {
			if out.send("live", then) != nil {
				return
			}
			now = then
		}
	}
}

func (s *Server) live() (now live, read int, moved chan struct{}) {
	s.pace.mu.Lock()
	defer s.pace.mu.Unlock()
	return live{Thinking: s.pace.thinking, Paused: s.pace.paused, Free: s.pace.free, Held: s.pace.held, Over: s.pace.over}, s.pace.read, s.pace.moved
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

// picture gives a page a picture of somebody its viewer has met.
func (s *Server) picture(w http.ResponseWriter, r *http.Request) {
	s.next.Lock()
	p := s.pages[r.PathValue("page")]
	s.next.Unlock()
	if p == nil {
		http.NotFound(w, r)
		return
	}
	id, ok := p.met(r.PathValue("person"))
	drawn, found := s.Gallery.Of(id, art.Usual, r.PathValue("mood"))
	if !ok || !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeFile(w, r, drawn.File)
}

// met is who a handle means, if this viewer has met them.
func (p *page) met(handle string) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, k := range p.view.people {
		if p.view.look.handle(k.id) == handle {
			return k.id, true
		}
	}
	return "", false
}

// asked reads a request from a page that is open, and puts that page in charge.
func (s *Server) asked(w http.ResponseWriter, r *http.Request, into any, id func() string) *page {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		http.Error(w, "That didn't make sense.", http.StatusBadRequest)
		return nil
	}
	s.next.Lock()
	defer s.next.Unlock()
	p := s.pages[id()]
	if p == nil {
		http.Error(w, "That page isn't open any more.", http.StatusGone)
	}
	return p
}

// reading is told that the reader is done with a line.
func (s *Server) reading(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Page string `json:"page"`
		N    int    `json:"n"`
	}
	p := s.asked(w, r, &a, func() string { return a.Page })
	if p == nil {
		return
	}
	lines := p.catchUp()
	if a.N < 1 || a.N > len(lines) {
		http.Error(w, "There is no such line.", http.StatusBadRequest)
		return
	}
	s.pace.change(func() {
		s.pace.lead(p)
		s.pace.read = max(s.pace.read, lines[a.N-1].seq)
	})
	w.WriteHeader(http.StatusNoContent)
}

// pacing pauses the game, or lets it run without waiting to be read.
func (s *Server) pacing(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Page   string `json:"page"`
		Paused *bool  `json:"paused"`
		Free   *bool  `json:"free"`
	}
	p := s.asked(w, r, &a, func() string { return a.Page })
	if p == nil {
		return
	}
	s.pace.change(func() {
		s.pace.lead(p)
		if a.Paused != nil {
			s.pace.paused = *a.Paused
		}
		if a.Free != nil {
			s.pace.free = *a.Free
		}
	})
	w.WriteHeader(http.StatusNoContent)
}
