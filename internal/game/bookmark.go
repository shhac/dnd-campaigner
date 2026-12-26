package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Bookmark is how far somebody has read a game, and through whose eyes. It's kept
// beside the log rather than in it, because it's about the reader.
type Bookmark struct {
	// Read is the last event they were done with.
	Read int `json:"read"`
	// As is whoever they looked through, or nobody for the whole table. Playing is
	// whether they were playing them.
	As      string `json:"as,omitempty"`
	Playing bool   `json:"playing,omitempty"`
	// Private is whether they had asked for everybody's secrets.
	Private bool      `json:"private,omitempty"`
	At      time.Time `json:"at"`
}

func (s Store) bookmark(id string) string { return filepath.Join(s.Dir, id, "bookmark.json") }

// Bookmark is where a game was left, if anybody has read it in a browser.
func (s Store) Bookmark(id string) (Bookmark, bool) {
	data, err := os.ReadFile(s.bookmark(id))
	var b Bookmark
	return b, err == nil && json.Unmarshal(data, &b) == nil
}

// Leave notes where a game was left.
func (s Store) Leave(id string, b Bookmark) error { return swapIn(s.bookmark(id), b) }

// swapIn writes a file beside the old one and swaps it in, so a crash can't leave
// half a file.
func swapIn(file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(file+".new", append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

// Ends is the last event of each session that another has followed, in order. What
// is found out after a session closes still belongs to it.
func Ends(events []Event) []int {
	var ends []int
	open := false
	for _, e := range events {
		if e.Kind != Session || e.Closed {
			continue
		}
		if open {
			ends = append(ends, e.Seq-1)
		}
		open = true
	}
	return ends
}

// Back copies a game as it was at the end of one of its sessions, counting from 1,
// so it can go another way from there. The game itself isn't touched.
func (s Store) Back(id string, session int, now time.Time) (Game, error) {
	g, err := s.Get(id)
	if err != nil {
		return Game{}, err
	}
	events, err := ReadLog(s.LogFile(id))
	if err != nil {
		return Game{}, err
	}
	ends := Ends(events)
	if session < 1 || session > len(ends) {
		return Game{}, errors.New("that game has no such session to go back to")
	}
	settings := g.Settings
	if session <= len(g.Acts) {
		settings.Act = g.Acts[session-1]
	}
	again, err := s.Create(g.Campaign, settings, now)
	if err != nil {
		return Game{}, err
	}
	again.From, again.Acts = g.ID, g.Acts[:min(session, len(g.Acts))]
	if err := errors.Join(s.fill(again, g, events[:ends[session-1]]), s.Save(again)); err != nil {
		return Game{}, errors.Join(err, os.RemoveAll(filepath.Join(s.Dir, again.ID)))
	}
	return again, nil
}

// fill gives a new game what another had so far. The log is copied as it was
// written, so that nothing in it can change on the way.
func (s Store) fill(to, from Game, events []Event) error {
	log, err := os.ReadFile(s.LogFile(from.ID))
	if err != nil {
		return err
	}
	lines := bytes.SplitAfterN(log, []byte("\n"), len(events)+1)[:len(events)]
	if err := os.WriteFile(s.LogFile(to.ID), bytes.Join(lines, nil), 0o600); err != nil {
		return err
	}
	if b, marked := s.Bookmark(from.ID); marked {
		b.Read = min(b.Read, len(events)) // they may not have got that far
		if err := s.Leave(to.ID, b); err != nil {
			return err
		}
	}
	return errors.Join(s.pictures(to, from, events), s.clothes(to, from, events))
}

// clothes copies those of people in clothes of their own choosing.
func (s Store) clothes(to, from Game, events []Event) error {
	for _, e := range events {
		if e.Kind != Fitted {
			continue
		}
		drawn, err := filepath.Glob(filepath.Join(s.Outfits(from.ID), "*", "*", filepath.Base(e.Look)))
		if err != nil {
			return err
		}
		for _, dir := range drawn {
			kept, err := filepath.Rel(s.Outfits(from.ID), dir)
			if err != nil {
				return err
			}
			if err := os.CopyFS(filepath.Join(s.Outfits(to.ID), kept), os.DirFS(dir)); err != nil {
				return err
			}
		}
	}
	return nil
}

// pictures copies those of moments that the copied events show.
func (s Store) pictures(to, from Game, events []Event) error {
	for _, e := range events {
		if e.Kind != Pictured {
			continue
		}
		name := filepath.Base(e.Look)
		data, err := os.ReadFile(filepath.Join(s.Moments(from.ID), name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if err := os.MkdirAll(s.Moments(to.ID), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(s.Moments(to.ID), name), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}
