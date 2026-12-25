// Package web shows games in a browser: a menu to choose one from, and the game
// that's on, to somebody watching the whole table or looking through one
// character's eyes. It keeps the game from running ahead of them. It answers this
// computer, and the owner's Tailscale network if shared.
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
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed page door
var files embed.FS

// Site is the address everything is at. Games come and go in it, and there's a
// menu between them, if it has one.
type Site struct {
	token string
	host  string
	menu  *lobby // nil if one game is all there is to see
	on    atomic.Pointer[Server]
	door  atomic.Pointer[door]
	http  *http.Server
	// moving is held while one game makes way for another.
	moving sync.Mutex
}

// Open listens on this computer only, until Close or unless Share. Without a menu
// it has nothing to show until Show.
func Open(m Menu) (*Site, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("opening the page: %w", err)
	}
	s := &Site{token: rand.Text(), host: listener.Addr().String()}
	if m != nil {
		s.menu = &lobby{Menu: m}
	}
	s.http = &http.Server{Handler: s.guard(s.routes()), ReadHeaderTimeout: 10 * time.Second}
	go s.http.Serve(listener) // it ends when the site is closed
	return s, nil
}

// URL is where to open the page. Whoever has it can see the games, so it is
// different each time.
func (s *Site) URL() string { return "http://" + s.host + "/" + s.token + "/" }

// Address is where on this computer it listens.
func (s *Site) Address() string { return s.host }

func (s *Site) Close() { _ = s.http.Close() }

// Show puts a game on, or the menu if there is none, and ends the one before it.
func (s *Site) Show(g *Server) {
	if before := s.on.Swap(g); before != nil {
		before.End()
	}
}

// Solo is one game at an address of its own, with no menu.
type Solo struct {
	*Site
	*Server
}

// Start shows one game and nothing else.
func Start(c Config) (*Solo, error) {
	site, err := Open(nil)
	if err != nil {
		return nil, err
	}
	g := New(c)
	site.Show(g)
	return &Solo{site, g}, nil
}

func (s *Site) routes() http.Handler {
	assets, _ := fs.Sub(files, "page") // the folder is built in
	still := http.FileServerFS(assets)
	mux := http.NewServeMux()
	mux.Handle("GET /", still)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		page := "index.html"
		if s.on.Load() == nil {
			page = "menu.html"
		}
		http.ServeFileFS(w, r, assets, page)
	})
	mux.HandleFunc("GET /fonts/{file}", kept(assets, "fonts"))
	mux.HandleFunc("GET /splash/{file}", kept(assets, "splash"))
	mux.HandleFunc("GET /run", s.running)
	if s.menu != nil {
		s.serveMenu(mux)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g := s.on.Load(); g != nil {
			if _, theirs := g.mux.Handler(r); theirs != "" {
				if s.menu != nil {
					r = r.WithContext(context.WithValue(r.Context(), hasLobby{}, true))
				}
				g.ServeHTTP(w, r)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// run is which game is on, or nothing for the menu.
func (s *Site) run() string {
	if g := s.on.Load(); g != nil {
		return g.run
	}
	return ""
}

// running tells a page that lost the game what is here now.
func (s *Site) running(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, s.run()) }

type (
	asOwner  struct{}
	hasLobby struct{}
)

// canLeave is whether whoever is asking can go from a game to the menu.
func canLeave(r *http.Request) bool { return r.Context().Value(hasLobby{}) != nil && owns(r) }

// owns is whether the owner is asking, rather than a guest let in with the PIN.
func owns(r *http.Request) bool { return r.Context().Value(asOwner{}) != nil }

func owned(inside http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inside.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), asOwner{}, true)))
	})
}

// entrance is the way in at the address a browser asked for, and the origin a
// page there has. On this computer that is a token nobody could guess, and over
// Tailscale it is who they are.
func (s *Site) entrance(host string, inside http.Handler) (way http.Handler, origin string) {
	if host == s.host {
		return http.StripPrefix("/"+s.token, owned(inside)), "http://" + host
	}
	if d := s.door.Load(); d != nil && host == d.host {
		return d.admit(inside), "https://" + host
	}
	return nil, ""
}

// guard turns away anything but this page. A website open in the same browser can
// send requests here as the owner, so the address has to be exact, and anything
// but arriving has to come from the page itself.
func (s *Site) guard(inside http.Handler) http.Handler {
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

// kept is for files the browser may keep, because they never change while this runs.
func kept(assets fs.FS, folder string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=86400")
		if strings.HasSuffix(r.URL.Path, ".woff2") {
			w.Header().Set("Content-Type", "font/woff2")
		}
		http.ServeFileFS(w, r, assets, path.Join(folder, r.PathValue("file")))
	}
}
