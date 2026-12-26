package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// played is a game of two finished sessions and one under way, with a picture in
// each of the first two.
func played(t *testing.T) (Store, Game) {
	t.Helper()
	s := Store{Dir: t.TempDir()}
	g, err := s.Create("the-inn", DefaultSettings(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for session := range 3 {
		g.Settings.Act = session + 1
		g.Opens(session + 1)
	}
	if err := s.Save(g); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(s.Moments(g.ID), 0o700)
	os.WriteFile(filepath.Join(s.Moments(g.ID), "2.webp"), []byte("first"), 0o600)
	os.WriteFile(filepath.Join(s.Moments(g.ID), "6.webp"), []byte("second"), 0o600)
	for _, look := range []string{"worn-2", "worn-7"} {
		os.MkdirAll(filepath.Join(s.Outfits(g.ID), "party", "ossara", look), 0o700)
		os.WriteFile(filepath.Join(s.Outfits(g.ID), "party", "ossara", look, "neutral.webp"), []byte(look), 0o600)
	}
	l := open(t, s.LogFile(g.ID))
	defer l.Close()
	all := []string{GM, "ossara"}
	for _, e := range []Event{
		{Kind: Session, Who: []string{"ossara"}}, {Kind: Narration, Text: "one"}, {Kind: Pictured, Of: 2, Look: "2.webp"},
		{Kind: Session, Closed: true}, {Kind: Fitted, Who: []string{"ossara"}, Look: "worn-2", Clad: "a sack"},
		{Kind: Session, Who: []string{"ossara"}}, {Kind: Pictured, Of: 6, Look: "6.webp"}, {Kind: Session, Closed: true},
		{Kind: Session, Who: []string{"ossara"}}, {Kind: Narration, Text: "three"},
	} {
		e.SeenBy = all
		record(t, l, e)
	}
	return s, g
}

func TestGoingBackCopiesTheGameAsItWas(t *testing.T) {
	s, g := played(t)
	if err := s.Leave(g.ID, Bookmark{Read: 9, As: "ossara", Playing: true}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(s.LogFile(g.ID))
	again, err := s.Back(g.ID, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(s.LogFile(again.ID))
	events, err := ReadLog(s.LogFile(again.ID))
	if err != nil || len(events) != 5 || !bytes.HasPrefix(before, log) {
		t.Errorf("the copy has %d events, %v", len(events), err)
	}
	if after, _ := os.ReadFile(s.LogFile(g.ID)); !bytes.Equal(before, after) {
		t.Error("the game itself changed")
	}
	if b, ok := s.Bookmark(again.ID); !ok || b.Read != 5 || b.As != "ossara" || !b.Playing {
		t.Errorf("left at %+v", b)
	}
	saved, _ := s.Get(again.ID)
	if saved.From != g.ID || saved.Settings.Act != 1 {
		t.Errorf("%+v: a copy can't read further than the session it goes back to", saved)
	}
	pictures, _ := filepath.Glob(filepath.Join(s.Moments(again.ID), "*"))
	if len(pictures) != 1 || filepath.Base(pictures[0]) != "2.webp" {
		t.Errorf("the copy has the pictures %v", pictures)
	}
	if outfits, _ := filepath.Glob(filepath.Join(s.Outfits(again.ID), "party", "ossara", "*", "*")); len(outfits) != 1 || filepath.Base(filepath.Dir(outfits[0])) != "worn-2" {
		t.Errorf("the copy has the outfits %v", outfits)
	}
	for _, session := range []int{0, 3, -1} { // the third isn't over
		if _, err := s.Back(g.ID, session, time.Now()); err == nil {
			t.Errorf("went back to the end of session %d", session)
		}
	}
	if games, err := s.List(); err != nil || len(games) != 2 {
		t.Errorf("%d games, %v", len(games), err)
	}
}

func TestACopyDoesNotSkipWhatWasUnread(t *testing.T) {
	s, g := played(t)
	if err := s.Leave(g.ID, Bookmark{Read: 3}); err != nil {
		t.Fatal(err)
	}
	again, err := s.Back(g.ID, 2, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := s.Bookmark(again.ID); b.Read != 3 {
		t.Errorf("left at %d", b.Read)
	}
}
