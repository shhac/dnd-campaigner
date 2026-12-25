// Package web shows a game in a browser, to somebody watching the whole table or
// looking through one character's eyes, and keeps the game from running ahead of
// them. It answers this computer, and the owner's Tailscale network if shared.
package web

import (
	"context"
	"crypto/rand"
	"embed"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

//go:embed page door
var files embed.FS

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
}

// Server is the page and everything it can ask for.
type Server struct {
	Config
	look  *look
	pace  *pace
	token string
	host  string
	run   string // tells an open page that this isn't the game it was showing
	door  atomic.Pointer[door]
	http  *http.Server
}

// Start serves the page on this computer only, until Close or unless Share.
func Start(c Config) (*Server, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("opening the page: %w", err)
	}
	already := len(c.Events())
	if c.Finished {
		already = 0
	}
	s := &Server{Config: c, look: newLook(c.Campaign, c.Theme, c.Gallery), pace: newPace(already), token: rand.Text(), run: rand.Text(), host: listener.Addr().String()}
	s.pace.Over = c.Finished
	s.http = &http.Server{Handler: s.handler(), ReadHeaderTimeout: 10 * time.Second}
	go s.http.Serve(listener) // it ends when the server is closed
	return s, nil
}

// URL is where to open the page. Whoever has it can see the game, so it is
// different each time.
func (s *Server) URL() string { return "http://" + s.host + "/" + s.token + "/" }

// Address is where on this computer it listens.
func (s *Server) Address() string { return s.host }

func (s *Server) Close() { _ = s.http.Close() }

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

// Over says that no more is coming. The page stays, so it can be read to the end.
func (s *Server) Over() {
	s.pace.change(func() { s.pace.Over, s.pace.Thinking, s.pace.taking = true, "", taking{} })
}

func (s *Server) handler() http.Handler {
	assets, _ := fs.Sub(files, "page") // the folder is built in
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(assets))
	mux.HandleFunc("GET /fonts/{file}", lettering(assets))
	mux.HandleFunc("GET /run", s.running)
	mux.HandleFunc("GET /events", s.events)
	mux.HandleFunc("GET /art/{page}/{person}/{look}/{mood}", s.picture)
	mux.HandleFunc("GET /place/{page}/{picture}", s.backdrop)
	mux.HandleFunc("GET /moment/{page}/{picture}", s.plate)
	mux.HandleFunc("POST /read", s.reading)
	mux.HandleFunc("POST /pace", s.pacing)
	mux.HandleFunc("POST /begin", s.beginning)
	mux.HandleFunc("POST /seat", s.seating)
	mux.HandleFunc("POST /move", s.moving)
	mux.HandleFunc("POST /question", s.questioning)
	return s.guard(mux)
}

// entrance is the way in at the address a browser asked for, and the origin a
// page there has. On this computer that is a token nobody could guess, and over
// Tailscale it is who they are.
func (s *Server) entrance(host string, inside http.Handler) (way http.Handler, origin string) {
	if host == s.host {
		return http.StripPrefix("/"+s.token, inside), "http://" + host
	}
	if d := s.door.Load(); d != nil && host == d.host {
		return d.admit(inside), "https://" + host
	}
	return nil, ""
}

// guard turns away anything but this page. A website open in the same browser can
// send requests here as the owner, so the address has to be exact, and anything
// but arriving has to come from the page itself.
func (s *Server) guard(inside http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		way, origin := s.entrance(r.Host, inside)
		if way == nil {
			http.Error(w, "This page isn't at that address.", http.StatusForbidden)
			return
		}
		if elsewhere(r) {
			http.Error(w, "Only the page itself can ask for that.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost {
			kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if r.Header.Get("Origin") != origin || kind != "application/json" {
				http.Error(w, "Only the page itself can do that.", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		}
		way.ServeHTTP(w, r)
	})
}

// elsewhere is whether a browser says another website's page is asking, other
// than by a link to here.
func elsewhere(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	return site != "" && site != "same-origin" && site != "none" && r.Header.Get("Sec-Fetch-Mode") != "navigate"
}

// lettering is kept by the browser, because it never changes while a game is on.
func lettering(assets fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=86400")
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			w.Header().Set("Content-Type", "font/woff2")
		}
		http.ServeFileFS(w, r, assets, path.Join("fonts", r.PathValue("file")))
	}
}

// running tells a page that lost the game whether the same one is back.
func (s *Server) running(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, s.run) }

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
	s.pace.change(func() {
		s.pace.lead(p)
		s.pace.read = max(s.pace.read, lines[a.N-1].seq)
	})
	w.WriteHeader(http.StatusNoContent)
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
