package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/campaign"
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
	Ask(id string) error
	// Use does something in a person's turn, with one of the tools a model has.
	Use(ctx context.Context, id, tool string, arguments json.RawMessage) (string, error)
}

// taking is who takes part, by the log's names.
type taking struct {
	seats   Seats
	sat     []string
	asked   string // whose turn is waiting for a person
	journal bool   // all that turn is for
}

// Seat lets people reading the page take part from now on.
func (s *Server) Seat(t Seats) { s.pace.change(func() { s.pace.seats = t }) }

// Asking says whose turn is waiting for a person, or nobody's.
func (s *Server) Asking(who string, journal bool) {
	s.pace.change(func() { s.pace.asked, s.pace.journal = who, journal })
}

// self is what somebody has in front of them to play a character. It is theirs
// alone, so only a page that looks through their eyes is sent it.
type self struct {
	Checks    []check  `json:"checks"`
	Conflicts []string `json:"conflicts"`
	Outfits   []outfit `json:"outfits,omitempty"` // their usual one first, if they have more than that
	Pages     []sheet  `json:"pages"`
}

type check struct {
	Name  string `json:"name"`
	Bonus int    `json:"bonus"`
}

type outfit struct {
	Look    string `json:"look"`
	For     string `json:"for"`
	Clothes string `json:"clothes"`
}

type sheet struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func (s *Server) selfOf(id string) *self {
	c, ok := s.Campaign.Character(id)
	if !ok {
		return nil
	}
	mine := &self{}
	for _, name := range c.Sheet.Everything() {
		bonus, _ := c.Sheet.Modifier(name) // every one of these is on the sheet
		mine.Checks = append(mine.Checks, check{name, bonus})
	}
	for _, conflict := range c.Sheet.Conflicts {
		mine.Conflicts = append(mine.Conflicts, conflict.When)
	}
	if owned := s.Gallery.Wardrobe(id); len(owned) > 1 {
		for _, o := range owned {
			mine.Outfits = append(mine.Outfits, outfit(o))
		}
	}
	docs := s.Campaign.ForPlayer(id, game.Replay(s.Events()).Past)
	slices.Reverse(docs) // who they are matters before what everyone knows
	for _, d := range docs {
		mine.Pages = append(mine.Pages, sheet{titled(d), body(d.Text)})
	}
	return mine
}

// titled is a page's own heading.
func titled(d campaign.Doc) string {
	heading, _, _ := strings.Cut(strings.TrimPrefix(d.Text, "# "), "\n")
	return strings.TrimSpace(heading)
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
		"sit":   func() error { return seats.Sit(id) },
		"rise":  func() error { return seats.Rise(id) },
		"nudge": func() error { return seats.Nudge(id, a.Text) },
		"ask":   func() error { return seats.Ask(id) },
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
	s.pace.mu.Lock()
	seats := s.pace.seats
	s.pace.mu.Unlock()
	if seats == nil {
		http.Error(w, "Nobody is playing this game just now.", http.StatusConflict)
		return nil, nil, false
	}
	return seats, p, true
}

func (s *Server) sitting() []string {
	s.pace.mu.Lock()
	defer s.pace.mu.Unlock()
	return s.pace.sat
}

// whose is the party member a handle means.
func (s *Server) whose(handle string) (string, bool) {
	present := s.present()
	i := slices.IndexFunc(present, func(id string) bool { return s.look.handle(id) == handle })
	if i < 0 {
		return "", false
	}
	return present[i], true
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

// seen is what's going on, as one page is told it.
func (s *Server) seen(p *page, now live, t taking) live {
	now.Thinking = p.thinker(now.Thinking)
	now.Open = t.seats != nil && !now.Over
	now.Eyes, now.Past = s.eyes(p), p.past()
	now.Played = nil
	for _, id := range t.sat {
		now.Played = append(now.Played, s.look.handle(id))
	}
	if as := p.view.As; as != "" && as == t.asked && slices.Contains(t.sat, as) {
		now.Yours = "turn"
		if t.journal {
			now.Yours = string(game.Journal)
		}
	}
	return now
}
