package web

import (
	"context"
	"crypto/rand"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// Config is a game to show.
type Config struct {
	Campaign *campaign.Campaign
	Theme    Theme
	Gallery  art.Gallery
	// Events is everything so far.
	Events func() []game.Event
	// Moments is the folder of pictures of what happened in it.
	Moments string
	// Finished is a game nobody is playing, to be read from its beginning.
	Finished bool
	// Private starts the page with journals, private rolls and the GM's side.
	Private bool
	// Left is where it was left last time, if that's known, and Keep notes where it
	// is now.
	Left *game.Bookmark
	Keep func(game.Bookmark)
}

// Server is one game's page, and everything it can ask for.
type Server struct {
	Config
	look *look
	pace *pace
	run  string // tells an open page that this isn't the game it was showing
	mux  *http.ServeMux

	life context.Context // over when the game is put away
	end  context.CancelFunc
	mu   sync.Mutex // guards ended, so that no request starts once it's set
	// ended is whether the game has been put away, and asking the requests still
	// being answered.
	ended   bool
	asking  sync.WaitGroup
	keeping sync.Mutex // held while a bookmark is written
}

// New is a game to show at an address.
func New(c Config) *Server {
	s := &Server{Config: c, look: newLook(c.Campaign, c.Theme, c.Gallery), run: rand.Text()}
	s.pace = newPace(s.readAlready())
	s.pace.Over = c.Finished
	s.mux = s.routes()
	s.life, s.end = context.WithCancel(context.Background())
	return s
}

// readAlready is the last event that whoever opens the page is done with.
func (s *Server) readAlready() int {
	switch all := len(s.Events()); {
	case s.Finished:
		return 0
	case s.Left != nil:
		return min(s.Left.Read, all)
	default:
		return all
	}
}

// End tells open pages that the game has been put away, and waits until none of
// them is being answered.
func (s *Server) End() {
	s.mu.Lock()
	s.ended = true
	s.mu.Unlock()
	s.end()
	done := make(chan struct{})
	go func() { s.asking.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(maxEnding): // a phone that has gone out of range can hold on for minutes
	}
}

const maxEnding = 3 * time.Second

// ServeHTTP implements http.Handler. Nothing a page asked for outlives the game.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		http.Error(w, "That game has been put away.", http.StatusGone)
		return
	}
	s.asking.Add(1)
	s.mu.Unlock()
	defer s.asking.Done()
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	defer context.AfterFunc(s.life, stop)()
	s.mux.ServeHTTP(w, r.WithContext(ctx))
}

// Recorded tells open pages that something has happened. It never waits, since
// the table calls it in the middle of a turn.
func (s *Server) Recorded(game.Event) { s.pace.change(func() {}) }

// Thinking says whose turn is being taken.
func (s *Server) Thinking(who string) { s.pace.change(func() { s.pace.Thinking = who }) }

// Hold waits until whoever is reading is ready for another turn.
func (s *Server) Hold(ctx context.Context) error { return s.pace.hold(ctx, len(s.Events())) }

// Choose waits until somebody has said how they want to play a new game, and has
// the seat they asked for.
func (s *Server) Choose(ctx context.Context) error { return s.pace.choose(ctx) }

// Unplaced is whether whoever was being looked through when it was left isn't in the
// game any more, as when it went back to before they came. Nobody else's eyes will do
// instead until somebody says so.
func (s *Server) Unplaced() bool {
	return s.Left != nil && s.Left.As != "" && !slices.Contains(s.party(), s.Left.As)
}

// Over says that no more is coming. The page stays, so it can be read to the end.
func (s *Server) Over() {
	s.pace.change(func() { s.pace.Over, s.pace.Thinking, s.pace.taking = true, "", taking{} })
}

// Broke says that something went wrong and stopped the game.
func (s *Server) Broke() { s.pace.change(func() { s.pace.Broke = true }) }

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", s.events)
	mux.HandleFunc("GET /art/{page}/{person}/{look}/{mood}", s.picture)
	mux.HandleFunc("GET /place/{page}/{picture}", s.backdrop)
	mux.HandleFunc("GET /moment/{page}/{picture}", s.plate)
	mux.HandleFunc("POST /read", s.reading)
	mux.HandleFunc("POST /pace", s.pacing)
	mux.HandleFunc("POST /begin", s.beginning)
	mux.HandleFunc("POST /seat", s.seating)
	mux.HandleFunc("POST /stay", s.staying)
	mux.HandleFunc("POST /move", s.moving)
	mux.HandleFunc("POST /question", s.questioning)
	return mux
}

// picture gives a page a picture of somebody its viewer has met, in
// clothes its viewer has seen.
func (s *Server) picture(w http.ResponseWriter, r *http.Request) {
	p := s.pace.page(r.PathValue("page"))
	if p == nil {
		http.NotFound(w, r)
		return
	}
	look := r.PathValue("look")
	face, ok := p.met(r.PathValue("person"), look)
	drawn, found := s.Gallery.Of(face, look, r.PathValue("mood"))
	if !ok || !found {
		http.NotFound(w, r)
		return
	}
	send(w, r, drawn.File)
}

// backdrop gives a page a picture of somewhere its viewer has been.
func (s *Server) backdrop(w http.ResponseWriter, r *http.Request) {
	p := s.pace.page(r.PathValue("page"))
	if p == nil {
		http.NotFound(w, r)
		return
	}
	file, ok := p.backdrop(r.PathValue("picture"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	send(w, r, file)
}

// plate gives a page a picture of something its viewer saw happen.
func (s *Server) plate(w http.ResponseWriter, r *http.Request) {
	p := s.pace.page(r.PathValue("page"))
	if p == nil {
		http.NotFound(w, r)
		return
	}
	file, ok := p.plate(r.PathValue("picture"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	send(w, r, filepath.Join(s.Moments, filepath.Base(file)))
}

func send(w http.ResponseWriter, r *http.Request, picture string) {
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeFile(w, r, picture)
}

// request is anything the page can ask for.
type request struct {
	Page   string `json:"page"`
	N      int    `json:"n"`
	Paused *bool  `json:"paused"`
	Free   *bool  `json:"free"`
}

// asked reads a request, and finds the open page it comes from.
func (s *Server) asked(w http.ResponseWriter, r *http.Request) (request, *page) {
	var a request
	if !s.asks(w, r, &a) {
		return a, nil
	}
	p := s.pace.page(a.Page)
	if p == nil {
		http.Error(w, "That page isn't open any more.", http.StatusGone)
	}
	return a, p
}

// reading is told that the reader is done with a line.
func (s *Server) reading(w http.ResponseWriter, r *http.Request) {
	a, p := s.asked(w, r)
	if p == nil {
		return
	}
	lines := p.catchUp()
	if a.N < 1 || a.N > len(lines) {
		http.Error(w, "There is no such line.", http.StatusBadRequest)
		return
	}
	done := lines[a.N-1].seq
	s.pace.change(func() {
		s.pace.lead(p)
		s.pace.read = max(s.pace.read, done)
	})
	s.keep(p, done)
	w.WriteHeader(http.StatusNoContent)
}

// keep notes how far a page has got, with whose eyes it was read through, so that
// nobody is later shown more than they had been.
func (s *Server) keep(p *page, done int) {
	if s.Keep == nil {
		return
	}
	s.keeping.Lock()
	defer s.keeping.Unlock()
	s.Keep(game.Bookmark{Read: p.gets(done), As: p.view.As, Playing: slices.Contains(s.sitting(), p.view.As), Private: p.view.Private, At: time.Now()})
}

// pacing pauses the game, or lets it run without waiting to be read.
func (s *Server) pacing(w http.ResponseWriter, r *http.Request) {
	a, p := s.asked(w, r)
	if p == nil {
		return
	}
	s.pace.change(func() {
		s.pace.lead(p)
		if a.Paused != nil {
			s.pace.Paused = *a.Paused
		}
		if a.Free != nil {
			s.pace.Free = *a.Free
		}
	})
	w.WriteHeader(http.StatusNoContent)
}
