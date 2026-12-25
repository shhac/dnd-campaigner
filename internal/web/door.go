package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// Tailscale names the person in this header, and takes out any that a
	// browser sends. Only what comes through it can be believed, so the server
	// listens to this computer alone.
	personHeader = "Tailscale-User-Login"
	passCookie   = "__Host-campaigner"

	guesses  = 5
	shutTime = time.Minute
)

// door is the way in from the owner's Tailscale network. The owner's own devices
// walk through it, and anybody else on the network needs the PIN.
type door struct {
	host  string
	owner string
	pin   string
	now   func() time.Time

	mu     sync.Mutex
	passes map[string]bool
	wrong  int
	opens  time.Time // when guessing may go on
}

// Share lets the page be opened at another address, by the owner or with the PIN
// it returns. Host is that address as a browser asks for it.
func (s *Site) Share(host, owner string) (pin string) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err) // this computer has no randomness, so nothing here is safe
	}
	d := &door{host: host, owner: owner, pin: fmt.Sprintf("%06d", n), now: time.Now, passes: map[string]bool{}}
	s.door.Store(d)
	return d.pin
}

func (d *door) isOwner(r *http.Request) bool {
	return d.owner != "" && strings.EqualFold(r.Header.Get(personHeader), d.owner)
}

// knows is whether somebody has shown the PIN.
func (d *door) knows(r *http.Request) bool {
	pass, err := r.Cookie(passCookie)
	if err != nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.passes[pass.Value]
}

// admit serves the page to those it knows, and to anybody else a page that asks
// for the PIN. The PIN is for the game that's on, and not for the owner's others.
func (d *door) admit(inside http.Handler) http.Handler {
	assets, _ := fs.Sub(files, "door") // the folder is built in
	outside := http.NewServeMux()
	outside.Handle("GET /{$}", http.FileServerFS(assets))
	outside.Handle("GET /door/", http.StripPrefix("/door/", http.FileServerFS(assets)))
	outside.HandleFunc("POST /door/pin", d.knock)
	outside.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "This needs the PIN.", http.StatusUnauthorized)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case d.isOwner(r):
			owned(inside).ServeHTTP(w, r)
		case !d.knows(r):
			outside.ServeHTTP(w, r)
		case d.owner == "": // the owner can't be told from anybody else, and has the PIN
			owned(inside).ServeHTTP(w, r)
		default:
			inside.ServeHTTP(w, r)
		}
	})
}

func (d *door) knock(w http.ResponseWriter, r *http.Request) {
	var a struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		http.Error(w, "That didn't make sense.", http.StatusBadRequest)
		return
	}
	pass, status := d.try(strings.TrimSpace(a.PIN))
	if status != http.StatusNoContent {
		http.Error(w, http.StatusText(status), status)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: passCookie, Value: pass, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(status)
}

// try swaps the PIN for a pass. After a few wrong guesses nobody can guess for a
// while, or a million PINs would not take long.
func (d *door) try(pin string) (pass string, status int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.now().Before(d.opens) {
		return "", http.StatusTooManyRequests
	}
	if subtle.ConstantTimeCompare([]byte(pin), []byte(d.pin)) == 1 {
		pass, d.wrong = rand.Text(), 0
		d.passes[pass] = true
		return pass, http.StatusNoContent
	}
	if d.wrong++; d.wrong >= guesses {
		d.wrong, d.opens = 0, d.now().Add(shutTime)
	}
	return "", http.StatusForbidden
}
