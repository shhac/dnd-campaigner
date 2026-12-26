package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// Menu is what can be done from the menu. Each puts a game on with Site.Show, or
// takes it off, before it returns. Only one is asked for at a time.
type Menu interface {
	Shelves() ([]Shelf, error)
	// Start plays a new game, and Resume goes on with one: the one that's on, if it
	// isn't named.
	Start(campaign string, how Choices) error
	Resume(id string, how *Choices) error
	// Back goes on with a copy of a game as it was at the end of one of its sessions.
	Back(id string, session int) error
	PutAway(id string, away bool) error
	// Leave saves the game that's on, and stops it.
	Leave() error
}

// Shelf is a campaign, and the games of it there are.
type Shelf struct {
	Campaign *campaign.Campaign
	Theme    Theme
	Gallery  art.Gallery
	Games    []Saved
}

// Choices are what somebody can choose for a game from the menu.
type Choices struct {
	Beats       int    `json:"beats"`
	FadeToBlack bool   `json:"fade_to_black"`
	Draw        bool   `json:"draw"`
	DrawOutfits bool   `json:"draw_outfits"`
	GM          string `json:"gm"`
	Players     string `json:"players"`
	NPCs        string `json:"npcs"`
	Act         int    `json:"act"` // 0 leaves it as it is
}

// Models are those that can be chosen from the menu. Any other has to be asked for
// in the terminal.
var Models = []string{"claude:opus", "claude:sonnet", "claude:haiku"}

const maxBeats = 12

// Over is a game's settings with these chosen, in a campaign with so many acts. A
// model that was already set can stay, whatever it is.
func (c Choices) Over(s game.Settings, acts int) (game.Settings, error) {
	if c.Beats < 1 || c.Beats > maxBeats {
		return s, seat.Refuse("A session has from 1 to %d scenes.", maxBeats)
	}
	if c.Act < 0 || c.Act > acts {
		return s, seat.Refuse("The story has %d acts.", acts)
	}
	if c.Act > 0 {
		s.Act = c.Act
	}
	s.Beats, s.FadeToBlack, s.Draw, s.DrawOutfits = c.Beats, c.FadeToBlack, c.Draw, c.DrawOutfits
	for _, m := range []struct {
		set  *string
		want string
	}{{&s.GM, c.GM}, {&s.Players, c.Players}, {&s.NPCs, c.NPCs}} {
		if m.want != *m.set && !slices.Contains(Models, m.want) {
			return s, seat.Refuse("That model can’t be chosen here.")
		}
		*m.set = m.want
	}
	return s, nil
}

// lobby serves the menu.
type lobby struct {
	Menu
	mu sync.Mutex
	// pictures are the files that the menu, as it was last sent, shows.
	pictures map[string]string
}

type shelf struct {
	ID    string       `json:"id"`
	Title string       `json:"title"`
	Pitch string       `json:"pitch"`
	Text  string       `json:"text"`
	Style Style        `json:"style"`
	Cover bool         `json:"cover"` // it has been drawn
	Acts  int          `json:"acts"`
	Party []introduced `json:"party"`
	Games []card       `json:"games"`
}

func (s *Site) serveMenu(mux *http.ServeMux) {
	mine := func(do http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !owns(r) {
				http.Error(w, "The menu is for whoever this computer belongs to. You can join a game once it’s on.", http.StatusForbidden)
				return
			}
			do(w, r)
		}
	}
	mux.HandleFunc("GET /menu", mine(s.menu.list))
	mux.HandleFunc("GET /menu/picture/{name...}", mine(s.menu.picture))
	mux.HandleFunc("POST /menu", mine(s.choosing))
}

func (l *lobby) list(w http.ResponseWriter, _ *http.Request) {
	all, err := l.Shelves()
	if err != nil {
		http.Error(w, "The campaigns couldn’t be read. The terminal says why.", http.StatusInternalServerError)
		return
	}
	pictures := map[string]string{}
	var shelves []shelf
	for _, one := range all {
		shelves = append(shelves, one.told(pictures))
	}
	l.mu.Lock()
	l.pictures = pictures
	l.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Shelves []shelf       `json:"shelves"`
		Usual   game.Settings `json:"usual"`
		Models  []string      `json:"models"`
	}{shelves, game.DefaultSettings(), Models})
}

// told is a campaign as the menu is told of it, and the pictures it may then ask
// for.
func (s Shelf) told(pictures map[string]string) shelf {
	c, l := s.Campaign, newLook(s.Campaign, s.Theme, s.Gallery)
	t := shelf{ID: c.ID, Title: c.Title, Pitch: c.Cover.Pitch, Text: c.Cover.Text, Style: s.Theme.Style, Party: introduce(c, l), Acts: c.Acts()}
	for shape, file := range s.Gallery.Cover {
		t.Cover = true
		pictures["cover/"+c.ID+"/"+shape] = file
	}
	for i, one := range t.Party {
		if one.picture != "" {
			pictures[fmt.Sprintf("face/%s/%d", c.ID, i)] = one.picture
		}
	}
	for _, g := range s.Games {
		k := glimpse(g, c, l)
		if k.Drawn {
			pictures["place/"+k.ID] = k.picture
		}
		t.Games = append(t.Games, k)
	}
	return t
}

func (l *lobby) picture(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	file, ok := l.pictures[r.PathValue("name")]
	l.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, file) // never kept, because a saved game's changes
}

// choice is what was pressed, and what the page showed was on when it was.
type choice struct {
	Run      string   `json:"run"`
	Do       string   `json:"do"`
	Campaign string   `json:"campaign"`
	Game     string   `json:"game"`
	Session  int      `json:"session"`
	How      *Choices `json:"how"`
}

func (s *Site) choosing(w http.ResponseWriter, r *http.Request) {
	var a choice
	if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
		http.Error(w, "That didn’t make sense.", http.StatusBadRequest)
		return
	}
	s.moving.Lock()
	defer s.moving.Unlock()
	if a.Run != s.run() {
		http.Error(w, "Something else is on now.", http.StatusGone)
		return
	}
	err := s.menu.does(a)
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if refusal, ok := errors.AsType[seat.Refusal](err); ok {
		http.Error(w, string(refusal), http.StatusConflict)
		return
	}
	http.Error(w, "That didn’t work. The terminal says why.", http.StatusInternalServerError)
}

func (l *lobby) does(a choice) error {
	switch a.Do {
	case "start":
		if a.How == nil {
			return seat.Refuse("Say how it should be played.")
		}
		return l.Start(a.Campaign, *a.How)
	case "resume":
		return l.Resume(a.Game, a.How)
	case "back":
		return l.Back(a.Game, a.Session)
	case "away", "return":
		return l.PutAway(a.Game, a.Do == "away")
	case "leave":
		return l.Leave()
	}
	return seat.Refuse("That didn’t make sense.")
}
