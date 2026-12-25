package main

import (
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// aHall is the menu, open on this machine, with games saved somewhere of their own.
// A new game waits to be told how somebody wants to play, so no model is asked for
// anything.
func aHall(t *testing.T) *hall {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	c, _, err := root().Find([]string{"serve"})
	if err != nil {
		t.Fatal(err)
	}
	c.SetContext(t.Context())
	if err := c.ParseFlags([]string{"--campaigns", "../../campaigns"}); err != nil {
		t.Fatal(err)
	}
	h := &hall{cmd: c, known: map[string]shelved{}}
	if h.site, err = web.Open(h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		h.stop()
		h.site.Close()
	})
	return h
}

func starts(t *testing.T, h *hall, campaign string) string {
	t.Helper()
	s := game.DefaultSettings()
	if err := h.Start(campaign, web.Choices{Beats: 2, GM: s.GM, Players: s.Players, NPCs: s.NPCs, Act: 1}); err != nil {
		t.Fatal(err)
	}
	return h.playing()
}

// free is whether nobody has a game open.
func free(id string) bool {
	log, err := game.OpenLog(store().LogFile(id))
	if err != nil {
		return false
	}
	log.Close()
	return true
}

func TestOneGameIsOnAtATime(t *testing.T) {
	h := aHall(t)
	first := starts(t, h, "the-dimming")
	if free(first) {
		t.Error("a game that's on can be opened by somebody else")
	}
	if g, err := store().Get(first); err != nil || g.Settings.Beats != 2 {
		t.Errorf("%+v, %v", g, err)
	}
	second := starts(t, h, "the-dimming")
	if first == second || !free(first) || free(second) {
		t.Errorf("%s and then %s: the first is free %v, and the second %v", first, second, free(first), free(second))
	}
	if err := h.Resume(first, nil); err != nil || h.playing() != first || !free(second) {
		t.Errorf("going back to the first: %v, with %s on", err, h.playing())
	}
	since := time.Now()
	if err := h.Leave(); err != nil || h.playing() != "" || !free(first) {
		t.Errorf("leaving: %v, with %q on", err, h.playing())
	}
	if took := time.Since(since); took > 5*time.Second {
		t.Errorf("leaving took %s", took)
	}
}

func TestAGameThatWontOpenLeavesNothingHeld(t *testing.T) {
	h := aHall(t)
	first := starts(t, h, "the-dimming")
	h.stop()
	held, err := game.OpenLog(store().LogFile(first))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Resume(first, nil); err == nil || h.playing() != "" {
		t.Errorf("a game open elsewhere was put on: %v", err)
	}
	held.Close()
	if err := h.Resume(first, nil); err != nil {
		t.Errorf("and it can't be put on afterwards: %v", err)
	}
	if err := h.Resume("no-such-game", nil); err == nil {
		t.Error("a game that isn't there was put on")
	}
}

func TestTheMenuHasGamesThatHaveBegun(t *testing.T) {
	h := aHall(t)
	id := starts(t, h, "the-dimming")
	h.stop()
	saved := func() (all []web.Saved) {
		shelves, err := h.Shelves()
		if err != nil || len(shelves) < 2 {
			t.Fatalf("%d campaigns, %v", len(shelves), err)
		}
		for _, s := range shelves {
			all = append(all, s.Games...)
		}
		return all
	}
	if got := saved(); len(got) != 0 {
		t.Errorf("a game nobody has begun is on the menu: %+v", got)
	}
	log, err := game.OpenLog(store().LogFile(id))
	if err != nil {
		t.Fatal(err)
	}
	for _, closed := range []bool{false, true, false} {
		if _, err := log.Record(game.Event{Kind: game.Session, Closed: closed, SeenBy: []string{game.GM}}); err != nil {
			t.Fatal(err)
		}
	}
	log.Close()
	if got := saved(); len(got) != 1 || got[0].Game.ID != id {
		t.Fatalf("%+v", got)
	}
	if err := h.PutAway(id, true); err != nil {
		t.Fatal(err)
	}
	if got := saved(); len(got) != 1 || !got[0].Game.Away {
		t.Errorf("a game that was put away: %+v", got)
	}
}
