package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
	"github.com/shhac/dnd-campaigner/internal/table"
	"github.com/shhac/dnd-campaigner/internal/web"
)

func checkCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "check [CAMPAIGN]",
		Short: "Look for problems in a campaign's files, or in all of them",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ids, err := campaignIDs(cmd)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				ids = args
			}
			bad := false
			for _, id := range ids {
				problems, summary := check(cmd, id)
				for _, p := range problems {
					bad = true
					fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", id, p)
				}
				if len(problems) == 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "%s: ready, %s\n", id, summary)
				}
			}
			if bad {
				return errors.New("some campaigns need fixing")
			}
			return nil
		},
	}
}

func check(cmd *cobra.Command, id string) (problems []string, summary string) {
	c, err := loadCampaign(cmd, id)
	if err != nil {
		return []string{err.Error()}, ""
	}
	problems = c.Problems()
	dir := folderOf(cmd, c.ID)
	if _, err := web.ReadTheme(dir); err != nil {
		problems = append(problems, err.Error())
	}
	gallery, err := art.Load(dir)
	if err != nil {
		problems = append(problems, err.Error())
	}
	_, undrawn := os.Stat(filepath.Join(dir, "art"))
	for _, shape := range art.Shapes {
		if undrawn == nil && gallery.Cover[shape] == "" {
			problems = append(problems, fmt.Sprintf("the menu has no picture for it: art/cover/%s.webp", shape))
		}
	}
	return problems, fmt.Sprintf("characters: %d, there at the start: %d", len(c.Party), len(c.Starting))
}

func doctorCommand() *cobra.Command {
	var models []string
	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Prove that sessions on this machine are sealed, without using a model",
		Long: `Start each kind of seat the way a game does, and check that it's offered only the game's tools. For Claude, the first request is also caught on this machine and read, so nothing is sent to a model.

It can't see what Claude Code adds once you're signed in, which is your account's email address. Every seat is told it, and there is no documented way to leave it out, so a game refuses anything a model says with that address in it. This warns you if it can't find the address to look for. You can still play.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			design, err := playable(cmd)
			if err != nil {
				return err
			}
			claude := false
			for _, name := range models {
				model, err := seat.ParseModel(name)
				if err != nil {
					return err
				}
				if err := prove(cmd, design, model); err != nil {
					return fmt.Errorf("%s: %w", model, err)
				}
				claude = claude || model.Engine == "claude"
			}
			if claude {
				fmt.Fprintln(cmd.OutOrStdout(), guarded(seat.Blind(cmd.Context())))
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&models, "model", []string{"claude:opus", "claude:sonnet"}, "the models to check, as engine:model")
	return cmd
}

// guarded says whether a game can keep your email address out of itself. If it
// can't, that's worth knowing and no reason to stop.
func guarded(why string) string {
	if why == "" {
		return "claude: your email address was found, so a game refuses anything a model says with it in"
	}
	return "Warning: your email address couldn't be found (" + why + "). You can still play, but if a model wrote it into a game, nothing would stop it."
}

// playable is any campaign with a character in it.
func playable(cmd *cobra.Command) (*campaign.Campaign, error) {
	ids, err := campaignIDs(cmd)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if c, err := loadCampaign(cmd, id); err == nil && len(c.Starting) > 0 {
			return c, nil
		}
	}
	return nil, errors.New("there is no campaign with a character to check with")
}

// prove checks each kind of seat a real game has.
func prove(cmd *cobra.Command, design *campaign.Campaign, model seat.Model) error {
	folder, err := sessionsFolder()
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	gallery, err := art.Load(folderOf(cmd, design.ID))
	if err != nil {
		return err
	}
	specs := table.New(table.Config{Campaign: design, Gallery: gallery, Settings: game.DefaultSettings(), Roll: dice.Fair, GM: model, Player: model, NPC: model}).Specs()
	for who, spec := range specs {
		if err := (seat.Sealed{Dir: folder}).Prove(cmd.Context(), spec); err != nil {
			return fmt.Errorf("the seat for %s isn't sealed: %w", who, err)
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s: the seat for %s has only the game's tools\n", model, who)
	}
	return nil
}
