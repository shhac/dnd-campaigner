package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/artist"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/explain"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/names"
	"github.com/shhac/dnd-campaigner/internal/overhear"
	"github.com/shhac/dnd-campaigner/internal/recap"
	"github.com/shhac/dnd-campaigner/internal/remember"
	"github.com/shhac/dnd-campaigner/internal/screen"
	"github.com/shhac/dnd-campaigner/internal/seat"
	"github.com/shhac/dnd-campaigner/internal/table"
	"github.com/shhac/dnd-campaigner/internal/tutor"
	"github.com/shhac/dnd-campaigner/internal/web"
)

const turnLimit = 6 * time.Minute

// choices are what the owner can set for one session.
type choices struct {
	settings game.Settings
	own      map[string]string
	reveal   bool
	view     viewing
}

func (c *choices) flags(cmd *cobra.Command) {
	d := game.DefaultSettings()
	f := cmd.Flags()
	f.BoolVar(&c.settings.FadeToBlack, "fade-to-black", d.FadeToBlack, "cut away from intimate scenes at the threshold")
	f.IntVar(&c.settings.Beats, "beats", d.Beats, "how many scenes the session runs")
	f.IntVar(&c.settings.Act, "act", d.Act, "the furthest act the Game Master may read")
	f.BoolVar(&c.settings.Draw, "draw", d.Draw, "in the browser, have Codex draw people and places the Game Master makes up, when no picture suits them, and the biggest moments")
	f.StringVar(&c.settings.GM, "gm", d.GM, "who plays the Game Master, as engine:model")
	f.StringVar(&c.settings.Players, "players", d.Players, "who plays the party, as engine:model")
	f.StringVar(&c.settings.NPCs, "npcs", d.NPCs, "who plays everyone else in the world, as engine:model")
	f.StringVar(&c.settings.Names, "names", d.Names, "in the browser, who tells people from places when a name isn't in the campaign, as engine:model, or none")
	f.StringVar(&c.settings.Reader, "reader", d.Reader, "who reads what the Game Master is about to tell people, for things they couldn't know, and reminds you of the last session, as engine:model, or none")
	f.StringToStringVar(&c.own, "model", nil, "who plays one person, as NAME=engine:model, for someone in party/ or cast/")
	f.BoolVar(&c.reveal, "reveal", false, "also show journals, private rolls and the Game Master's notes")
	c.view.flags(cmd, "show the game in your browser, where it waits for you to read")
}

// over applies what was set on the command line to a saved game's settings, so
// anything left out stays as it was last session.
func (c *choices) over(cmd *cobra.Command, design *campaign.Campaign, saved game.Settings) (game.Settings, error) {
	if cmd.Flags().Changed("fade-to-black") {
		saved.FadeToBlack = c.settings.FadeToBlack
	}
	if cmd.Flags().Changed("beats") {
		saved.Beats = c.settings.Beats
	}
	if cmd.Flags().Changed("act") {
		saved.Act = c.settings.Act
	}
	if cmd.Flags().Changed("draw") {
		saved.Draw = c.settings.Draw
	}
	if cmd.Flags().Changed("names") || saved.Names == "" { // or it was saved before there was a choice
		saved.Names = c.settings.Names
	}
	if cmd.Flags().Changed("reader") || saved.Reader == "" {
		saved.Reader = c.settings.Reader
	}
	if cmd.Flags().Changed("gm") {
		saved.GM = c.settings.GM
	}
	if cmd.Flags().Changed("players") {
		saved.Players = c.settings.Players
	}
	if cmd.Flags().Changed("npcs") {
		saved.NPCs = c.settings.NPCs
	}
	saved.Models = maps.Clone(saved.Models)
	for name, model := range c.own {
		id, err := personCalled(design, name)
		if err != nil {
			return saved, err
		}
		if saved.Models == nil {
			saved.Models = map[string]string{}
		}
		saved.Models[id] = model
	}
	if _, err := playedBy(saved); err != nil {
		return saved, err
	}
	if saved.Beats < 1 || saved.Act < 1 {
		return saved, errors.New("--beats and --act start from 1")
	}
	return saved, nil
}

// personCalled is how the log refers to someone in the party or in cast/.
func personCalled(design *campaign.Campaign, name string) (string, error) {
	if c, ok := design.Resolve(name); ok {
		return c.ID, nil
	}
	if people := design.People(name); len(people) == 1 && !design.Answers(name) {
		return game.CastID(people[0].ID), nil
	}
	return "", fmt.Errorf("--model: %q isn't one person in this campaign's party/ or cast/", name)
}

// models are who plays whom.
type models struct {
	gm, players, npcs seat.Model
	names             *seat.Model // nil if names aren't to be sorted
	reader            *seat.Model // nil if nobody reads what the GM says first
	own               map[string]seat.Model
}

func playedBy(s game.Settings) (models, error) {
	m := models{own: map[string]seat.Model{}}
	var errs [3]error
	m.gm, errs[0] = seat.ParseModel(s.GM)
	m.players, errs[1] = seat.ParseModel(s.Players)
	m.npcs, errs[2] = seat.ParseModel(s.NPCs)
	err := errors.Join(errs[:]...)
	if s.Names != "none" {
		sorter, bad := seat.ParseModel(s.Names)
		m.names, err = &sorter, errors.Join(err, bad)
	}
	if s.Reader != "none" {
		reader, bad := seat.ParseModel(s.Reader)
		m.reader, err = &reader, errors.Join(err, bad)
	}
	for id, name := range s.Models {
		own, bad := seat.ParseModel(name)
		m.own[id], err = own, errors.Join(err, bad)
	}
	return m, err
}

func playCommand() *cobra.Command {
	var c choices
	cmd := &cobra.Command{
		Use:   "play CAMPAIGN",
		Short: "Start a new game and play its first session",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			design, err := loadCampaign(cmd, args[0])
			if err != nil {
				return err
			}
			settings, err := c.over(cmd, design, game.DefaultSettings())
			if err != nil {
				return err
			}
			draw, err := c.drawing(cmd, design, settings)
			if err != nil {
				return err
			}
			g, err := store().Create(design.ID, settings, time.Now())
			if err != nil {
				return err
			}
			return c.session(cmd, design, g, draw)
		},
	}
	c.flags(cmd)
	return cmd
}

func continueCommand() *cobra.Command {
	var c choices
	cmd := &cobra.Command{
		Use:   "continue [GAME]",
		Short: "Play the next session of a game, or finish one that was stopped",
		Long:  "Play the next session of a game, or finish one that was stopped. Without a name, it is the newest game. Settings stay as they were unless you change them.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, err := chosen(args)
			if err != nil {
				return err
			}
			design, err := loadCampaign(cmd, g.Campaign)
			if err != nil {
				return err
			}
			if g.Settings, err = c.over(cmd, design, g.Settings); err != nil {
				return err
			}
			draw, err := c.drawing(cmd, design, g.Settings)
			if err != nil {
				return err
			}
			if err := store().Save(g); err != nil {
				return err
			}
			return c.session(cmd, design, g, draw)
		},
	}
	c.flags(cmd)
	return cmd
}

// chosen is the game named, or the newest.
func chosen(args []string) (game.Game, error) {
	if len(args) == 1 {
		return store().Get(args[0])
	}
	games, err := store().List()
	if err != nil {
		return game.Game{}, fmt.Errorf("name the game you want, because the newest can't be told while one is unreadable: %w", err)
	}
	if len(games) == 0 {
		return game.Game{}, errors.New("there are no saved games. Start one with: campaigner play CAMPAIGN")
	}
	return games[0], nil
}

// status passes by on a terminal. Anywhere else it's kept apart from the story.
func status(play *screen.Screen) func(string) {
	if play.Live {
		return play.Status
	}
	return func(s string) { fmt.Fprintf(os.Stderr, "· %s\n", s) }
}

// drawing is found before a game is saved, so that one that can't start isn't
// left among the saved games. It's nil if nothing is to be drawn.
func (c *choices) drawing(cmd *cobra.Command, design *campaign.Campaign, settings game.Settings) (*artist.Artist, error) {
	if !settings.Draw || !c.view.inBrowser() {
		return nil, nil
	}
	hand, err := drawing(cmd, design)
	if err != nil {
		return nil, err
	}
	return &hand, nil
}

func (c *choices) session(cmd *cobra.Command, design *campaign.Campaign, g game.Game, hand *artist.Artist) error {
	who, err := playedBy(g.Settings)
	if err != nil {
		return err
	}
	log, err := game.OpenLog(store().LogFile(g.ID))
	if err != nil {
		return err
	}
	defer log.Close()
	folder, err := sessionsFolder()
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)

	play := screen.New(os.Stdout, design, screen.For(os.Stdout, c.reveal))
	for _, e := range log.Events() {
		play.Meet(e)
	}
	log.Recorded = play.Event
	fmt.Printf("%s\nSaved as %s\n\n", design.Title, g.ID)
	config := table.Config{
		Campaign: design, Log: log, Settings: g.Settings,
		Opener: seat.Sealed{Dir: folder}, Roll: dice.Fair, Lots: dice.Fair,
		GM: who.gm, Player: who.players, NPC: who.npcs, Own: who.own, TurnLimit: turnLimit,
		Status: status(play),
	}
	if who.reader != nil {
		config.Overhear = overhear.Reader{Opener: config.Opener, Model: *who.reader}.Read
		config.Answer = explain.Helper{Opener: config.Opener, Model: *who.reader}.Answer
		writer := recap.Writer{Opener: config.Opener, Model: *who.reader}
		config.Recap, config.Weigh = writer.Write, writer.Changes
		reader := remember.Reader{Opener: config.Opener, Model: *who.reader}
		config.Tallies, config.Search = reader.Deeds, reader.Search
		config.Tutor = tutor.Tutor{Opener: config.Opener, Model: *who.reader}.Ways
	}
	if c.view.inBrowser() {
		return stopped(c.inBrowser(cmd, config, store().Moments(g.ID), hand, who.names), g)
	}
	if text := design.Cover.Text; text != "" && len(log.Events()) == 0 {
		play.Cover(text)
	}
	return stopped(table.New(config).Play(cmd.Context()), g)
}

// inBrowser plays on the page, and leaves it open once the session is over. The
// game runs ahead of whoever is reading, so none of it is printed here.
func (c *choices) inBrowser(cmd *cobra.Command, config table.Config, moments string, hand *artist.Artist, sorter *seat.Model) error {
	ctx, log := cmd.Context(), config.Log
	page, closePage, err := openPage(cmd, web.Config{Campaign: config.Campaign, Events: log.Events, Private: c.reveal, Moments: moments}, c.view)
	if err != nil {
		return err
	}
	defer closePage()
	log.Recorded, config.Hold, config.Thinking, config.Asking = page.Recorded, page.Hold, page.Thinking, page.Asking
	if sorter != nil {
		defer sortNames(ctx, config, *sorter)()
	}
	config.Gallery = page.Gallery // nobody sees a picture in the terminal
	if hand != nil {
		draws(&config, *hand)
		config.DrawMoment = func(ctx context.Context, of int, m art.Moment) (string, error) {
			name := fmt.Sprintf("%d.webp", of)
			return name, hand.Moment(ctx, m, filepath.Join(moments, name))
		}
	}
	if err := onPage(ctx, page, config); err != nil {
		return err
	}
	fmt.Println("\nThe session is over. The page stays open until you press Ctrl-C.")
	<-ctx.Done()
	return nil
}

// draws has whoever and wherever nobody has drawn yet drawn during play.
func draws(config *table.Config, hand artist.Artist) {
	gallery := config.Gallery
	config.Draw = func(ctx context.Context, looks art.Looks) (string, error) {
		extra, err := hand.Draw(ctx, looks)
		return extra, errors.Join(err, gallery.Stock(hand.Stock))
	}
	if hand.Land == "" {
		return
	}
	config.DrawPlace = func(ctx context.Context, scene art.Scene) (string, error) {
		p, again := gallery.Place(scene.Of)
		if again {
			return p.ID, errors.Join(hand.Relight(ctx, p, scene.Light), gallery.Stock(hand.Stock))
		}
		id, err := hand.Place(ctx, scene)
		return id, errors.Join(err, gallery.Stock(hand.Stock))
	}
}

// sortNames has a model find out what the names in a game are, and returns what
// stops it.
func sortNames(ctx context.Context, config table.Config, model seat.Model) (stop func()) {
	reader := &names.Reader{Opener: config.Opener, Model: model}
	listening := names.Listen(ctx, config.Campaign, config.Log, reader.Ask)
	shown := config.Log.Recorded
	config.Log.Recorded = func(e game.Event) {
		shown(e)
		listening.Hear(e)
	}
	return func() {
		listening.Close()
		reader.Close()
	}
}

// onPage plays a session, once somebody has said how they want to play if the
// game is new.
func onPage(ctx context.Context, page *web.Server, config table.Config) error {
	defer page.Over()
	at := table.New(config)
	page.Seat(at)
	if len(config.Log.Events()) == 0 {
		config.Status("Waiting to be told, in the browser, how you want to play")
		if err := page.Choose(ctx); err != nil {
			return err
		}
	}
	return at.Play(ctx)
}

// stopped says how to go on after the owner stops a game.
func stopped(err error, g game.Game) error {
	if errors.Is(err, context.Canceled) {
		fmt.Printf("\nStopped. Pick it up again with: campaigner continue %s\n", g.ID)
		return nil
	}
	return err
}
