package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/shhac/lib-agent-cli/xdg"
	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/artist"
	"github.com/shhac/dnd-campaigner/internal/campaign"
)

// stockFolder is where the extras drawn during play are kept on this computer.
func stockFolder(campaign string) string {
	return filepath.Join(xdg.StateDir(appName), "art", campaign)
}

// pictures is a campaign's gallery, with the extras kept on this computer.
func pictures(cmd *cobra.Command, campaign string) (art.Gallery, error) {
	g, err := art.Load(filepath.Join(campaignsFolder(cmd), campaign))
	if err != nil {
		return g, err
	}
	return g, g.Stock(stockFolder(campaign))
}

// drawing is an artist for a campaign, if it says how its people are drawn.
func drawing(cmd *cobra.Command, design *campaign.Campaign) (artist.Artist, error) {
	style, err := os.ReadFile(filepath.Join(campaignsFolder(cmd), design.ID, "art", "style.txt"))
	if err != nil {
		return artist.Artist{}, fmt.Errorf("--draw needs the campaign's art/style.txt, which says how its people are drawn: %w", err)
	}
	return artist.Artist{Style: string(style), Stock: stockFolder(design.ID)}, artist.Ready()
}

func extrasCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extras CAMPAIGN",
		Short: "List the people drawn during play, or keep some in the campaign",
		Long:  "List the people that --draw has had drawn for a campaign. They're kept on this computer, by what they look like and never by who they were, and used again when somebody like them turns up in another game.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			design, err := loadCampaign(cmd, args[0])
			if err != nil {
				return err
			}
			g, err := art.Load(filepath.Join(campaignsFolder(cmd), design.ID))
			if err != nil {
				return err
			}
			kept := len(g.Extras())
			if err := g.Stock(stockFolder(design.ID)); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, id := range g.Extras() {
				p, _ := g.Extra(id)
				if inside(stockFolder(design.ID), p.File) {
					fmt.Fprintf(out, "%s  %s\n  %s\n", strings.TrimPrefix(id, "extras/"), p.Description(), p.File)
				}
			}
			fmt.Fprintf(out, "%d on this computer, and %d in the campaign itself.\n", len(g.Extras())-kept, kept)
			return nil
		},
	}
	cmd.AddCommand(keepCommand())
	return cmd
}

func keepCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "keep CAMPAIGN NUMBER...",
		Short: "Move people drawn during play into the campaign's own folder",
		Long:  "Move people drawn during play into the campaign's own folder, so that they can be committed and everyone who has the campaign has them. Look at them first.",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			design, err := loadCampaign(cmd, args[0])
			if err != nil {
				return err
			}
			to := filepath.Join(campaignsFolder(cmd), design.ID, "art", "extras")
			if err := os.MkdirAll(to, 0o755); err != nil {
				return err
			}
			var failed error
			for _, number := range args[1:] {
				if err := keep(stockFolder(design.ID), number, to); err != nil {
					failed = errors.Join(failed, fmt.Errorf("%s: %w", number, err))
					continue
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s is now in %s\n", number, filepath.Join(to, number))
			}
			return failed
		},
	}
}

// keep copies somebody before taking them away, because the two folders can be
// on different disks.
func keep(stock, number, to string) error {
	if number != filepath.Base(number) || strings.HasPrefix(number, ".") {
		return errors.New("that isn't a number from the list")
	}
	from := filepath.Join(stock, "extras", number)
	if _, err := os.Stat(from); err != nil {
		return errors.New("nobody by that number has been drawn on this computer")
	}
	if err := os.CopyFS(filepath.Join(to, number), os.DirFS(from)); err != nil {
		return err
	}
	return os.RemoveAll(from)
}

func inside(folder, file string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && filepath.IsLocal(rel)
}
