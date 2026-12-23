package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
	"github.com/shhac/dnd-campaigner/internal/table"
)

const turnLimit = 6 * time.Minute

// choices are what the owner can set for one session.
type choices struct {
	settings   game.Settings
	gm, player string
	reveal     bool
}

func (c *choices) flags(cmd *cobra.Command) {
	d := game.DefaultSettings()
	f := cmd.Flags()
	f.BoolVar(&c.settings.FadeToBlack, "fade-to-black", d.FadeToBlack, "cut away from intimate scenes at the threshold")
	f.IntVar(&c.settings.Beats, "beats", d.Beats, "how many scenes the session runs")
	f.IntVar(&c.settings.Act, "act", d.Act, "the furthest act the Game Master may read")
	f.StringVar(&c.gm, "gm", "claude:opus", "who plays the Game Master, as engine:model")
	f.StringVar(&c.player, "players", "claude:sonnet", "who plays the party, as engine:model")
	f.BoolVar(&c.reveal, "reveal", false, "also show journals, private rolls and the Game Master's notes")
}

// over applies what was set on the command line to a saved game's settings, so
// anything left out stays as it was last session.
func (c *choices) over(cmd *cobra.Command, saved game.Settings) (game.Settings, error) {
	if cmd.Flags().Changed("fade-to-black") {
		saved.FadeToBlack = c.settings.FadeToBlack
	}
	if cmd.Flags().Changed("beats") {
		saved.Beats = c.settings.Beats
	}
	if cmd.Flags().Changed("act") {
		saved.Act = c.settings.Act
	}
	if saved.Beats < 1 || saved.Act < 1 {
		return saved, errors.New("--beats and --act start from 1")
	}
	return saved, nil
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
			settings, err := c.over(cmd, game.DefaultSettings())
			if err != nil {
				return err
			}
			g, err := store().Create(design.ID, settings, time.Now())
			if err != nil {
				return err
			}
			return c.session(cmd.Context(), design, g)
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
			if g.Settings, err = c.over(cmd, g.Settings); err != nil {
				return err
			}
			if err := store().Save(g); err != nil {
				return err
			}
			return c.session(cmd.Context(), design, g)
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

func (c *choices) session(ctx context.Context, design *campaign.Campaign, g game.Game) error {
	gm, err := seat.ParseModel(c.gm)
	if err != nil {
		return err
	}
	player, err := seat.ParseModel(c.player)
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

	show := printer{out: os.Stdout, campaign: design, reveal: c.reveal}
	log.Recorded = show.event
	fmt.Printf("%s\nSaved as %s\n\n", design.Title, g.ID)
	err = table.New(table.Config{
		Campaign: design, Log: log, Settings: g.Settings,
		Opener: seat.Sealed{Dir: folder}, Roll: dice.Fair,
		GM: gm, Player: player, TurnLimit: turnLimit,
		Status: func(s string) { fmt.Fprintf(os.Stderr, "· %s\n", s) },
	}).Play(ctx)
	if errors.Is(err, context.Canceled) {
		fmt.Printf("\nStopped. Pick it up again with: campaigner continue %s\n", g.ID)
		return nil
	}
	return err
}
