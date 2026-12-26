package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/artist"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
	"github.com/shhac/dnd-campaigner/internal/table"
	"github.com/shhac/dnd-campaigner/internal/web"
)

func serveCommand() *cobra.Command {
	var view viewing
	var reveal bool
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Open the menu in your browser, to choose a campaign or pick up a game",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return host(cmd, view, reveal, nil)
		},
	}
	cmd.Flags().BoolVar(&reveal, "reveal", false, "start with journals, private rolls and the Game Master's notes showing")
	view.away(cmd, "also open it to your phone and other devices on your Tailscale network")
	return cmd
}

// host keeps the menu and one game at a time in the browser until the owner stops
// it. First is what to have on to begin with, if it isn't the menu.
func host(cmd *cobra.Command, view viewing, reveal bool, first func(*hall) error) error {
	h := &hall{cmd: cmd, reveal: reveal, known: map[string]shelved{}}
	site, closeSite, err := openSite(cmd, h, view)
	if err != nil {
		return err
	}
	defer closeSite()
	h.site = site
	defer h.stop()
	if first != nil {
		if err := first(h); err != nil {
			return err
		}
	}
	<-cmd.Context().Done()
	h.stop()
	fmt.Println("\nStopped. Everything is saved. Pick it up again with: campaigner serve")
	return nil
}

// hall is where games are put on, one at a time.
type hall struct {
	cmd    *cobra.Command
	site   *web.Site
	reveal bool

	mu    sync.Mutex // held while games change over
	on    *playing   // nil when there's only the menu
	known map[string]shelved
}

// playing is the game that's on, which its owner may still be reading after it's
// over.
type playing struct {
	*session
	leave context.CancelFunc
	over  chan struct{}
}

// shelved is a campaign as it was when the menu was first opened.
type shelved struct {
	design  *campaign.Campaign
	theme   web.Theme
	gallery art.Gallery
}

// Shelves implements web.Menu. A campaign or a game that can't be read is left out,
// and the terminal says why.
func (h *hall) Shelves() ([]web.Shelf, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ids, err := campaignIDs(h.cmd)
	if err != nil {
		return nil, h.says(err)
	}
	games, unread := store().List()
	h.says(unread)
	saved := map[string][]web.Saved{}
	for _, g := range games {
		events, err := game.ReadLog(store().LogFile(g.ID))
		if h.says(err) != nil || len(events) == 0 { // nobody said how they wanted to play
			continue
		}
		one := web.Saved{Game: g, Events: events}
		if b, ok := store().Bookmark(g.ID); ok {
			one.Left = &b
		}
		saved[g.Campaign] = append(saved[g.Campaign], one)
	}
	var all []web.Shelf
	for _, id := range ids {
		c, err := h.campaign(id)
		if h.says(err) != nil {
			continue
		}
		all = append(all, web.Shelf{Campaign: c.design, Theme: c.theme, Gallery: c.gallery, Games: saved[id]})
	}
	return all, nil
}

// says prints what went wrong, for the owner to read, and hands it back.
func (h *hall) says(err error) error {
	if err != nil && !seat.Refused(err) {
		fmt.Fprintln(os.Stderr, "campaigner: "+err.Error())
	}
	return err
}

func (h *hall) campaign(id string) (shelved, error) {
	if c, ok := h.known[id]; ok {
		return c, nil
	}
	c, err := h.load(id)
	if err == nil {
		h.known[id] = c
	}
	return c, err
}

func (h *hall) load(id string) (c shelved, err error) {
	if c.design, err = loadCampaign(h.cmd, id); err != nil {
		return c, err
	}
	if c.theme, err = web.ReadTheme(folderOf(h.cmd, c.design.ID)); err != nil {
		return c, err
	}
	c.gallery, err = pictures(h.cmd, c.design.ID)
	return c, err
}

// Start implements web.Menu.
func (h *hall) Start(id string, how web.Choices) error {
	design, err := loadCampaign(h.cmd, id)
	if err != nil {
		return h.says(err)
	}
	settings, err := how.Over(game.DefaultSettings(), design.Acts())
	if err != nil {
		return err
	}
	return h.says(h.begin(design, settings))
}

// Resume implements web.Menu.
func (h *hall) Resume(id string, how *web.Choices) error {
	id = cmp.Or(id, h.playing())
	g, err := store().Get(id)
	if err != nil {
		return h.says(err)
	}
	design, err := loadCampaign(h.cmd, g.Campaign)
	if err != nil {
		return h.says(err)
	}
	if how != nil {
		if g.Settings, err = how.Over(g.Settings, design.Acts()); err != nil {
			return err
		}
	}
	return h.says(h.put(design, g))
}

// playing is the name of the game that's on.
func (h *hall) playing() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.on == nil {
		return ""
	}
	return h.on.id
}

// Back implements web.Menu.
func (h *hall) Back(id string, session int) error {
	again, err := store().Back(id, session, time.Now())
	if err != nil {
		return h.says(err)
	}
	return h.Resume(again.ID, nil)
}

// PutAway implements web.Menu.
func (h *hall) PutAway(id string, away bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	g, err := store().Get(id)
	if err != nil {
		return h.says(err)
	}
	g.Away = away
	return h.says(store().Save(g))
}

// Leave implements web.Menu.
func (h *hall) Leave() error {
	h.stop()
	return nil
}

// stop saves the game that's on and takes it off. Whatever was in the middle of
// happening is done again when somebody comes back to it.
func (h *hall) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clear()
}

func (h *hall) clear() {
	if h.on == nil {
		return
	}
	h.on.leave()
	<-h.on.over
	h.site.Show(nil)
	h.on.close()
	h.on = nil
}

// begin puts on a new game. It isn't saved until it's known that it can be played.
func (h *hall) begin(design *campaign.Campaign, settings game.Settings) error {
	if _, err := h.artist(design, settings); err != nil {
		return err
	}
	g, err := store().Create(design.ID, settings, time.Now())
	if err != nil {
		return err
	}
	return h.put(design, g)
}

// artist draws whatever nobody has drawn yet. It's nil if nothing is to be.
func (h *hall) artist(design *campaign.Campaign, settings game.Settings) (*artist.Artist, error) {
	if !settings.Draw && !settings.DrawOutfits {
		return nil, nil
	}
	hand, err := drawing(h.cmd, design)
	if err != nil {
		return nil, seat.Refuse("New pictures can’t be drawn: %v", err)
	}
	return &hand, nil
}

// put has a game on, in place of whatever was.
func (h *hall) put(design *campaign.Campaign, g game.Game) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	hand, err := h.artist(design, g.Settings)
	if err != nil {
		return err
	}
	look, err := h.load(design.ID)
	if err != nil {
		return err
	}
	h.clear()
	s, err := openSession(design, g, h.reveal)
	if err != nil {
		return err
	}
	if err := look.gallery.Dress(store().Outfits(g.ID)); err != nil {
		s.close()
		return err
	}
	page := web.New(s.page(look, h.reveal))
	if hand != nil {
		s.draws(*hand)
	}
	ctx, leave := context.WithCancel(h.cmd.Context())
	over := make(chan struct{})
	h.on = &playing{session: s, leave: leave, over: over}
	h.site.Show(page)
	go func() {
		defer close(over)
		s.onPage(ctx, page)
	}()
	return nil
}

// page is what a browser is shown of the session.
func (s *session) page(c shelved, reveal bool) web.Config {
	config := web.Config{Campaign: s.Campaign, Theme: c.theme, Gallery: c.gallery, Events: s.Log.Events, Private: reveal, Moments: store().Moments(s.id)}
	s.Gallery = c.gallery // nobody sees a picture in the terminal
	if b, ok := store().Bookmark(s.id); ok {
		config.Left = &b
	}
	config.Keep = func(b game.Bookmark) {
		if err := store().Leave(s.id, b); err != nil {
			fmt.Fprintln(os.Stderr, "campaigner: where you are couldn't be saved: "+err.Error())
		}
	}
	return config
}

// onPage plays the session on a page, once somebody has said how they want to
// play if the game is new. The game runs ahead of whoever is reading, so none of
// it is printed here.
func (s *session) onPage(ctx context.Context, page *web.Server) {
	s.Log.Recorded, s.Hold, s.Thinking, s.Asking = page.Recorded, page.Hold, page.Thinking, page.Asking
	defer s.sortNames(ctx)()
	err := s.playOn(ctx, page)
	switch {
	case ctx.Err() != nil: // it's being taken off
	case err != nil:
		fmt.Fprintf(os.Stderr, "campaigner: %s stopped: %v\n", s.id, err)
		page.Broke()
		page.Over()
	default:
		fmt.Println("\nThe session is over.")
		page.Over()
	}
}

func (s *session) playOn(ctx context.Context, page *web.Server) error {
	at := table.New(s.Config)
	page.Seat(at)
	if len(s.Log.Events()) == 0 || page.Unplaced() {
		s.Status("Waiting to be told, in the browser, how you want to play")
		if err := page.Choose(ctx); err != nil {
			return err
		}
	}
	return at.Play(ctx)
}
