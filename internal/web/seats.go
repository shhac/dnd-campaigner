package web

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// Seats is the table, as far as the people reading the page can take part in it.
type Seats interface {
	// Sit gives a character to a person, and Rise gives them back.
	Sit(id string) error
	Rise(id string) error
	// Nudge tells a character's model which way to lean, and Ask has a
	// character's turn come soon.
	Nudge(id, text string) error
	// Nudged is what characters are still to be told, by the log's names, and
	// Relent takes that back, if it isn't too late.
	Nudged() map[string]string
	Relent(id string) error
	Ask(id string) error
	// StayWith has play go to wherever somebody is and stay with them, or with nobody
	// named go where it likes again. Staying is who it has been told to stay with.
	StayWith(id string) error
	Staying() []string
	// AskGM answers a question about the game, for somebody looking through a
	// character or through nobody, who has been shown this many of its events.
	AskGM(ctx context.Context, who, question string, upTo int) (string, error)
	// Thinks is whether people can call things to mind, and get ready for something.
	Thinks() bool
	// Use does something in a person's turn, with one of the tools a model has.
	Use(ctx context.Context, id, tool string, arguments json.RawMessage) (string, error)
}

// taking is who takes part, by the log's names.
type taking struct {
	seats Seats
	sat   []string
	asked string            // whose turn is waiting for a person
	only  game.Kind         // all that turn is for, if it isn't one like any other
	wrote map[string]author // who last nudged each character
}

// author is the page that a nudge was written on, and who it looked through.
type author struct{ hand, as string }

// mayRead is whether a page is shown the words of a nudge that's waiting. That's
// whoever wrote it, and anyone who'd be shown it once it was heard.
func (t taking) mayRead(p *page, id string) bool {
	by := t.wrote[id]
	return (p.view.Everyone() && p.view.Private) || p.view.As == id || p.hand == by.hand || p.view.As == by.as
}

// Seat lets people reading the page take part from now on. Whoever was playing
// somebody when they left has their seat back.
func (s *Server) Seat(t Seats) {
	var sat []string
	if s.Left != nil && s.Left.Playing && t.Sit(s.Left.As) == nil {
		sat = []string{s.Left.As}
	}
	s.pace.change(func() { s.pace.seats, s.pace.sat = t, sat })
}

// Asking says whose turn is waiting for a person, or nobody's.
func (s *Server) Asking(who string, only game.Kind) {
	s.pace.change(func() { s.pace.asked, s.pace.only = who, only })
}

type beginRequest struct {
	Page string `json:"page"`
	Who  string `json:"who"` // nobody, to watch
}

// beginning is somebody saying how they want to play a new game.
func (s *Server) beginning(w http.ResponseWriter, r *http.Request) {
	var a beginRequest
	if !s.asks(w, r, &a) {
		return
	}
	seats, p, ok := s.playable(w, a.Page)
	if !ok {
		return
	}
	if now, _, _, _ := s.pace.now(); !now.Choosing {
		http.Error(w, "The game has begun. You can still play somebody from here.", http.StatusConflict)
		return
	}
	id, ok := s.whose(a.Who)
	if a.Who != "" && !ok {
		http.Error(w, "Nobody here goes by that.", http.StatusNotFound)
		return
	}
	if ok {
		if err := seats.Sit(id); err != nil {
			refuse(w, err)
			return
		}
	}
	s.pace.change(func() {
		s.pace.lead(p)
		if ok {
			s.pace.sat = with(s.pace.sat, id)
		}
		s.pace.Choosing = false
	})
	w.WriteHeader(http.StatusNoContent)
}

type seatRequest struct {
	Page string `json:"page"`
	Who  string `json:"who"`
	Do   string `json:"do"`
	Text string `json:"text"`
}

type stayRequest struct {
	Page string `json:"page"`
	Who  string `json:"who"` // nobody, to let play go where it likes
}

// staying is somebody who's watching everyone choosing where play is. A page that looks
// through a character can't, because it would learn that something's going on elsewhere.
func (s *Server) staying(w http.ResponseWriter, r *http.Request) {
	var a stayRequest
	if !s.asks(w, r, &a) {
		return
	}
	seats, p, ok := s.playable(w, a.Page)
	if !ok {
		return
	}
	if !p.view.Everyone() {
		http.Error(w, "Only somebody watching everyone can do that.", http.StatusForbidden)
		return
	}
	id, ok := s.whose(a.Who)
	if a.Who != "" && !ok {
		http.Error(w, "Nobody here goes by that.", http.StatusNotFound)
		return
	}
	if err := seats.StayWith(id); err != nil {
		refuse(w, err)
		return
	}
	s.pace.change(func() { s.pace.lead(p) })
	w.WriteHeader(http.StatusNoContent)
}

// seating is somebody sitting down, standing up, or having a word with the model
// that plays a character.
func (s *Server) seating(w http.ResponseWriter, r *http.Request) {
	var a seatRequest
	if !s.asks(w, r, &a) {
		return
	}
	seats, p, ok := s.playable(w, a.Page)
	if !ok {
		return
	}
	id, ok := s.whose(a.Who)
	if !ok {
		http.Error(w, "Nobody here goes by that.", http.StatusNotFound)
		return
	}
	do := map[string]func() error{
		"sit":    func() error { return seats.Sit(id) },
		"rise":   func() error { return seats.Rise(id) },
		"nudge":  func() error { return seats.Nudge(id, a.Text) },
		"relent": func() error { return seats.Relent(id) },
		"ask":    func() error { return seats.Ask(id) },
	}[a.Do]
	if do == nil {
		http.Error(w, "That didn't make sense.", http.StatusBadRequest)
		return
	}
	if err := do(); err != nil {
		refuse(w, err)
		return
	}
	s.pace.change(func() {
		s.pace.lead(p)
		switch a.Do {
		case "nudge":
			wrote := maps.Clone(s.pace.wrote) // pages may be reading the old one
			if wrote == nil {
				wrote = map[string]author{}
			}
			wrote[id] = author{p.hand, p.view.As}
			s.pace.wrote = wrote
		case "sit":
			s.pace.sat = with(s.pace.sat, id)
		case "rise":
			s.pace.sat = slices.DeleteFunc(slices.Clone(s.pace.sat), func(o string) bool { return o == id })
		}
	})
	w.WriteHeader(http.StatusNoContent)
}

func with(sat []string, id string) []string {
	if slices.Contains(sat, id) {
		return sat
	}
	return append(slices.Clone(sat), id)
}

type questionRequest struct {
	Page string `json:"page"`
	Text string `json:"text"`
	N    int    `json:"n"` // the line they had got to
}

// questioning is somebody asking about the game. They're answered from what they
// have read, however much further their page has been sent.
func (s *Server) questioning(w http.ResponseWriter, r *http.Request) {
	var a questionRequest
	if !s.asks(w, r, &a) {
		return
	}
	seats, p, ok := s.playable(w, a.Page)
	if !ok {
		return
	}
	lines := p.catchUp()
	if a.N < 1 || a.N > len(lines) {
		http.Error(w, "There is no such line.", http.StatusBadRequest)
		return
	}
	answer, err := seats.AskGM(r.Context(), p.view.As, a.Text, lines[a.N-1].seq)
	if err != nil {
		refuse(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(answer))
}

type moveRequest struct {
	Page string          `json:"page"`
	Tool string          `json:"tool"`
	With json.RawMessage `json:"with"`
}

// moving is a person's turn being taken. The page has to be looking through the
// eyes of the character it moves, so that nobody plays someone on what they've
// seen of the others.
func (s *Server) moving(w http.ResponseWriter, r *http.Request) {
	var a moveRequest
	if !s.asks(w, r, &a) {
		return
	}
	seats, p, ok := s.playable(w, a.Page)
	if !ok {
		return
	}
	who := p.view.As // set when the page opened, and never changed
	if who == "" || !slices.Contains(s.sitting(), who) {
		http.Error(w, "You aren't playing them.", http.StatusForbidden)
		return
	}
	answer, err := seats.Use(r.Context(), who, a.Tool, a.With)
	if err != nil {
		refuse(w, err)
		return
	}
	s.pace.change(func() { s.pace.lead(p) })
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(answer))
}

func (s *Server) asks(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		http.Error(w, "That didn't make sense.", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Server) playable(w http.ResponseWriter, opened string) (Seats, *page, bool) {
	p := s.pace.page(opened)
	if p == nil {
		http.Error(w, "That page isn't open any more.", http.StatusGone)
		return nil, nil, false
	}
	_, part, _, _ := s.pace.now()
	if part.seats == nil {
		http.Error(w, "Nobody is playing this game just now.", http.StatusConflict)
		return nil, nil, false
	}
	return part.seats, p, true
}

func (s *Server) sitting() []string {
	_, part, _, _ := s.pace.now()
	return part.sat
}

// whose is the party member a handle means.
func (s *Server) whose(handle string) (string, bool) {
	party := s.party()
	i := slices.IndexFunc(party, func(id string) bool { return s.look.handle(id) == handle })
	if i < 0 {
		return "", false
	}
	return party[i], true
}

// refuse passes on what the table says to a player. Any other fault is the
// owner's to read in the terminal, and stops the game there.
func refuse(w http.ResponseWriter, err error) {
	if refusal, ok := errors.AsType[seat.Refusal](err); ok {
		http.Error(w, string(refusal), http.StatusConflict)
		return
	}
	http.Error(w, "That didn't work. The terminal says why.", http.StatusInternalServerError)
}
