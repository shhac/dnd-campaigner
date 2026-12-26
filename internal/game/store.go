package game

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Settings are the owner's choices for a game. Each session may change them, and
// the next one starts from what the last one used.
type Settings struct {
	// FadeToBlack cuts away from an intimate scene at its threshold.
	FadeToBlack bool `json:"fade_to_black"`
	// Beats is how many scenes a session runs before the table closes it.
	Beats int `json:"beats"`
	// Act is the furthest act the GM may read.
	Act int `json:"act"`
	// Draw has people made up during play drawn, when no picture suits them.
	Draw bool `json:"draw,omitempty"`
	// DrawOutfits has people drawn in clothes that nobody has drawn them in.
	DrawOutfits bool `json:"draw_outfits,omitempty"`
	// Debrief has every model asked what it was like to play, once a session ends.
	Debrief bool `json:"debrief,omitempty"`
	// GM, Players and NPCs say which model plays each, as engine:model.
	GM      string `json:"gm"`
	Players string `json:"players"`
	NPCs    string `json:"npcs"`
	// Names says which model tells people from places among names the campaign
	// doesn't explain, or that none does.
	Names string `json:"names,omitempty"`
	// Reader says which model reads what the GM is about to tell people, for
	// things they couldn't know, and writes the reminder that a session opens
	// with, or that none does.
	Reader string `json:"reader,omitempty"`
	// Models are exceptions for one person, by the name the log gives them.
	Models map[string]string `json:"models,omitempty"`
}

// DefaultSettings are a new game's.
func DefaultSettings() Settings {
	return Settings{FadeToBlack: true, Beats: 4, Act: 1, GM: "claude:opus", Players: "claude:opus", NPCs: "claude:sonnet", Names: "claude:haiku", Reader: "claude:sonnet"}
}

// Game is a saved game: which campaign, and how the owner wants it played.
type Game struct {
	ID       string    `json:"-"`
	Campaign string    `json:"campaign"`
	Created  time.Time `json:"created"`
	Settings Settings  `json:"settings"`
	// Away is a game the owner has put out of sight.
	Away bool `json:"away,omitempty"`
	// From is the game this one was copied from, at the end of an earlier session.
	From string `json:"from,omitempty"`
	// Acts is the furthest act the GM could read in each session. A copy that goes
	// back to one can't read further than it did then.
	Acts []int `json:"acts,omitempty"`
}

// Opens notes how a session is about to be played, counting from 1.
func (g *Game) Opens(session int) {
	acts := slices.Clone(g.Acts)
	for len(acts) < session {
		acts = append(acts, g.Settings.Act)
	}
	acts[session-1] = g.Settings.Act
	g.Acts = acts
}

// Store is the private folder saved games live in. It is outside this repository
// because the repository is public and played games aren't.
type Store struct{ Dir string }

// Create starts a new saved game.
func (s Store) Create(campaign string, settings Settings, now time.Time) (Game, error) {
	for n := 1; ; n++ {
		id := fmt.Sprintf("%s-%s-%d", campaign, now.Format("2006-01-02"), n)
		if err := os.MkdirAll(s.Dir, 0o700); err != nil {
			return Game{}, err
		}
		err := os.Mkdir(filepath.Join(s.Dir, id), 0o700)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return Game{}, err
		}
		g := Game{ID: id, Campaign: campaign, Created: now.UTC(), Settings: settings}
		return g, s.Save(g)
	}
}

// Save writes a game's settings.
func (s Store) Save(g Game) error { return swapIn(filepath.Join(s.Dir, g.ID, "game.json"), g) }

// Get finds a saved game.
func (s Store) Get(id string) (Game, error) {
	if !filepath.IsLocal(id) || strings.ContainsRune(id, filepath.Separator) {
		return Game{}, fmt.Errorf("%q isn't a saved game", id)
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, id, "game.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Game{}, fmt.Errorf("there is no saved game called %q. List them with: campaigner games", id)
	}
	if err != nil {
		return Game{}, err
	}
	g := Game{ID: id, Settings: DefaultSettings()} // for what an older game didn't save
	return g, json.Unmarshal(data, &g)
}

// List is every saved game, newest first. An error names any that couldn't be
// read, and the rest are still returned.
func (s Store) List() ([]Game, error) {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var games []Game
	var unread error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		g, err := s.Get(e.Name())
		if err != nil {
			unread = errors.Join(unread, fmt.Errorf("%s: %w", e.Name(), err))
			continue
		}
		games = append(games, g)
	}
	slices.SortFunc(games, func(a, b Game) int { return b.Created.Compare(a.Created) })
	return games, unread
}

// Moments is where the pictures of what happened in a game are.
func (s Store) Moments(id string) string { return filepath.Join(s.Dir, id, "moments") }

// Outfits is where the pictures of people in clothes of their own choosing are.
func (s Store) Outfits(id string) string { return filepath.Join(s.Dir, id, "outfits") }

// LogFile is where a game's events are kept.
func (s Store) LogFile(id string) string { return filepath.Join(s.Dir, id, "log.jsonl") }

// KeepDebrief adds what one model said it was like to play. It has secrets in it.
func (s Store) KeepDebrief(id string, session int, who, said string) error {
	f, err := os.OpenFile(filepath.Join(s.Dir, id, "debrief.md"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "## Session %d: %s\n\n%s\n\n", session, who, said)
	return errors.Join(err, f.Close())
}
