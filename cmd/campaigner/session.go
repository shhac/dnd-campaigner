package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/artist"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/continuity"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/explain"
	"github.com/shhac/dnd-campaigner/internal/fitting"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/names"
	"github.com/shhac/dnd-campaigner/internal/overhear"
	"github.com/shhac/dnd-campaigner/internal/recap"
	"github.com/shhac/dnd-campaigner/internal/remember"
	"github.com/shhac/dnd-campaigner/internal/screen"
	"github.com/shhac/dnd-campaigner/internal/seat"
	"github.com/shhac/dnd-campaigner/internal/table"
	"github.com/shhac/dnd-campaigner/internal/tutor"
)

// session is a saved game, opened to be played. Nobody else can play it until
// it's closed.
type session struct {
	table.Config
	id     string
	names  *seat.Model // nil if names aren't to be sorted
	screen *screen.Screen
	folder string
}

// openSession opens a game, and then saves how it's to be played.
func openSession(design *campaign.Campaign, g game.Game, reveal bool) (*session, error) {
	who, err := playedBy(g.Settings)
	if err != nil {
		return nil, err
	}
	log, err := game.OpenLog(store().LogFile(g.ID))
	if err != nil {
		return nil, err
	}
	now := game.Replay(log.Events())
	if !now.Open {
		now.Sessions++
	}
	g.Opens(now.Sessions)
	if err := store().Save(g); err != nil {
		return nil, errors.Join(err, log.Close())
	}
	folder, err := sessionsFolder()
	if err != nil {
		return nil, errors.Join(err, log.Close())
	}
	play := screen.New(os.Stdout, design, screen.For(os.Stdout, reveal))
	for _, e := range log.Events() {
		play.Meet(e)
	}
	fmt.Printf("%s\nSaved as %s\n\n", design.Title, g.ID)
	s := &session{id: g.ID, names: who.names, screen: play, folder: folder, Config: table.Config{
		Campaign: design, Log: log, Settings: g.Settings,
		Opener: seat.Sealed{Dir: folder}, Roll: dice.Fair, Lots: dice.Fair,
		GM: who.gm, Player: who.players, NPC: who.npcs, Own: who.own, TurnLimit: turnLimit, Reflex: reflex,
		Status: status(play),
	}}
	if who.reader != nil {
		s.helped(*who.reader)
	}
	if g.Settings.Debrief {
		s.Debrief = func(who, said string) error { return store().KeepDebrief(g.ID, now.Sessions, who, said) }
	}
	return s, nil
}

// reflex is well over how long the engines take between two calls that a model sent
// together, which is a few hundredths of a second, and well under how long any model
// takes to read an answer and use a tool because of it.
const reflex = 300 * time.Millisecond

// helped has a model do what's asked beside the game itself.
func (s *session) helped(by seat.Model) {
	listener := overhear.Reader{Opener: s.Opener, Model: by}
	s.Overhear, s.Had = listener.Read, listener.Had
	s.Compare = continuity.Reader{Opener: s.Opener, Model: by}.Read
	s.Answer = explain.Helper{Opener: s.Opener, Model: by}.Answer
	writer := recap.Writer{Opener: s.Opener, Model: by}
	s.Recap, s.Weigh = writer.Write, writer.Changes
	reader := remember.Reader{Opener: s.Opener, Model: by}
	s.Tallies, s.Search = reader.Deeds, reader.Search
	s.Suits = fitting.Reader{Opener: s.Opener, Model: by}.Pick
	s.Tutor = tutor.Tutor{Opener: s.Opener, Model: by}.Ways
}

func (s *session) close() {
	_ = s.Log.Close()
	_ = os.RemoveAll(s.folder)
}

// allRead notes that everything has been shown, so that a browser goes on from
// here. Whoever was being looked through there still is.
func (s *session) allRead() error {
	b, _ := store().Bookmark(s.id)
	b.Read = len(s.Log.Events())
	return store().Leave(s.id, b)
}

// status passes by on a terminal. Anywhere else it's kept apart from the story.
func status(play *screen.Screen) func(string) {
	if play.Live {
		return play.Status
	}
	return func(s string) { fmt.Fprintf(os.Stderr, "· %s\n", s) }
}

// draws has whatever the owner wants drawn during play: whoever and wherever
// nobody has drawn yet and the biggest moments, and people in other clothes.
func (s *session) draws(hand artist.Artist) {
	gallery, moments, outfits := s.Gallery, store().Moments(s.id), store().Outfits(s.id)
	if s.Settings.DrawOutfits {
		s.DrawOutfit = func(ctx context.Context, f art.Fitting) error {
			return errors.Join(hand.Outfit(ctx, f, outfits), gallery.Dress(outfits))
		}
	}
	if !s.Settings.Draw {
		return
	}
	s.Draw = func(ctx context.Context, looks art.Looks) (string, error) {
		extra, err := hand.Draw(ctx, looks)
		return extra, errors.Join(err, gallery.Stock(hand.Stock))
	}
	s.DrawMoment = func(ctx context.Context, of int, m art.Moment) (string, error) {
		name := fmt.Sprintf("%d.webp", of)
		return name, hand.Moment(ctx, m, filepath.Join(moments, name))
	}
	if hand.Land == "" {
		return
	}
	s.DrawPlace = func(ctx context.Context, scene art.Scene) (string, error) {
		p, again := gallery.Place(scene.Of)
		if again {
			return p.ID, errors.Join(hand.Relight(ctx, p, scene.Light), gallery.Stock(hand.Stock))
		}
		id, err := hand.Place(ctx, scene)
		return id, errors.Join(err, gallery.Stock(hand.Stock))
	}
}

// sortNames has a model find out what the names in the game are, and returns what
// stops it.
func (s *session) sortNames(ctx context.Context) (stop func()) {
	if s.names == nil {
		return func() {}
	}
	reader := &names.Reader{Opener: s.Opener, Model: *s.names}
	listening := names.Listen(ctx, s.Campaign, s.Log, reader.Ask)
	shown := s.Log.Recorded
	s.Log.Recorded = func(e game.Event) {
		shown(e)
		listening.Hear(e)
	}
	return func() {
		listening.Close()
		reader.Close()
	}
}
