package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
	"github.com/shhac/dnd-campaigner/internal/table"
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
	f.BoolVar(&c.settings.DrawOutfits, "draw-outfits", d.DrawOutfits, "in the browser, have Codex draw people in clothes they haven't been drawn in, when they put some on")
	f.BoolVar(&c.settings.Debrief, "debrief", d.Debrief, "once the session ends, ask every model that played what was hard and what it would change, and save what they say. It has spoilers in it")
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
	if cmd.Flags().Changed("draw-outfits") {
		saved.DrawOutfits = c.settings.DrawOutfits
	}
	if cmd.Flags().Changed("debrief") {
		saved.Debrief = c.settings.Debrief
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
			if c.view.inBrowser() {
				return host(cmd, c.view, c.reveal, func(h *hall) error { return h.begin(design, settings) })
			}
			g, err := store().Create(design.ID, settings, time.Now())
			if err != nil {
				return err
			}
			return c.inTerminal(cmd, design, g)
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
		Long:  "Play the next session of a game, or finish one that was stopped. Without a name, it is the one you played last. Settings stay as they were unless you change them.",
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
			if c.view.inBrowser() {
				return host(cmd, c.view, c.reveal, func(h *hall) error { return h.put(design, g) })
			}
			return c.inTerminal(cmd, design, g)
		},
	}
	c.flags(cmd)
	return cmd
}

// inTerminal prints a session as it's played.
func (c *choices) inTerminal(cmd *cobra.Command, design *campaign.Campaign, g game.Game) error {
	s, err := openSession(design, g, c.reveal)
	if err != nil {
		return err
	}
	defer s.close()
	s.Log.Recorded = s.screen.Event
	if text := design.Cover.Text; text != "" && len(s.Log.Events()) == 0 {
		s.screen.Cover(text)
	}
	err = table.New(s.Config).Play(cmd.Context())
	if errors.Is(err, context.Canceled) {
		fmt.Printf("\nStopped. Pick it up again with: campaigner continue %s\n", g.ID)
		err = nil
	}
	return errors.Join(err, s.allRead())
}

// chosen is the game named, or the one that was played last.
func chosen(args []string) (game.Game, error) {
	if len(args) == 1 {
		return store().Get(args[0])
	}
	games, err := store().List()
	if err != nil {
		return game.Game{}, fmt.Errorf("name the game you want, because the last one can't be told while one is unreadable: %w", err)
	}
	if len(games) == 0 {
		return game.Game{}, errors.New("there are no saved games. Start one with: campaigner play CAMPAIGN")
	}
	return slices.MaxFunc(games, func(a, b game.Game) int { return lastPlayed(a).Compare(lastPlayed(b)) }), nil
}

// lastPlayed is when anything last happened in a game that hasn't been put away.
func lastPlayed(g game.Game) time.Time {
	events, _ := game.ReadLog(store().LogFile(g.ID)) // whoever opens it finds out what's wrong
	if g.Away || len(events) == 0 {
		return time.Time{}
	}
	return events[len(events)-1].At
}
