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
	g, err := art.Load(folderOf(cmd, campaign))
	if err != nil {
		return g, err
	}
	return g, g.Stock(stockFolder(campaign))
}

// drawing is an artist for a campaign, if it says how its people are drawn.
func drawing(cmd *cobra.Command, design *campaign.Campaign) (artist.Artist, error) {
	style, err := os.ReadFile(filepath.Join(folderOf(cmd, design.ID), "art", "style.txt"))
	if err != nil {
		return artist.Artist{}, fmt.Errorf("--draw needs the campaign's art/style.txt, which says how its people are drawn: %w", err)
	}
	land, err := os.ReadFile(filepath.Join(folderOf(cmd, design.ID), "art", "places.txt"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return artist.Artist{}, err
	}
	return artist.Artist{Style: string(style), Land: string(land), Stock: stockFolder(design.ID)}, artist.Ready()
}

func extrasCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extras CAMPAIGN",
		Short: "List the people and places drawn during play, or keep some in the campaign",
		Long:  "List the people and places that --draw has had drawn for a campaign. They're kept on this computer, by what they look like and never by who or where they were, and used again when somebody or somewhere like them turns up in another game.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			design, err := loadCampaign(cmd, args[0])
			if err != nil {
				return err
			}
			g, err := art.Load(folderOf(cmd, design.ID))
			if err != nil {
				return err
			}
			kept, places := len(g.Extras()), len(g.Places())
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
			for _, p := range g.Places()[places:] {
				fmt.Fprintf(out, "%s  %s, by %s\n  %s\n", p.ID, p.Name, strings.Join(p.Lights, " and "), p.File(p.Lights[0]))
			}
			fmt.Fprintf(out, "On this computer: %d people and %d places. In the campaign itself: %d and %d.\n", len(g.Extras())-kept, len(g.Places())-places, kept, places)
			return nil
		},
	}
	cmd.AddCommand(keepCommand())
	return cmd
}

func keepCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "keep CAMPAIGN NUMBER...",
		Short: "Move people and places drawn during play into the campaign's own folder",
		Long:  "Move people and places drawn during play into the campaign's own folder, so that they can be committed and everyone who has the campaign has them. Look at them first.",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			design, err := loadCampaign(cmd, args[0])
			if err != nil {
				return err
			}
			var failed error
			for _, number := range args[1:] {
				to, err := keep(stockFolder(design.ID), number, folderOf(cmd, design.ID))
				if err != nil {
					failed = errors.Join(failed, fmt.Errorf("%s: %w", number, err))
					continue
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s is now in %s\n", number, to)
			}
			return failed
		},
	}
}

// keep copies somebody or somewhere before taking them away, because the two
// folders can be on different disks. If the campaign can't be opened with them in
// it, such as when it has a place of the same name, they stay where they were.
func keep(stock, number, folder string) (string, error) {
	if number != filepath.Base(number) || strings.HasPrefix(number, ".") {
		return "", errors.New("that isn't one from the list")
	}
	for _, sort := range []string{"extras", "places"} {
		from, to := filepath.Join(stock, sort, number), filepath.Join(folder, "art", sort, number)
		if _, err := os.Stat(from); err != nil {
			continue
		}
		if _, err := os.Stat(to); err == nil {
			return "", errors.New("the campaign already has one called that")
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return "", err
		}
		err := os.CopyFS(to, os.DirFS(from))
		if err == nil {
			_, err = art.Load(folder)
		}
		if err != nil {
			return "", errors.Join(err, os.RemoveAll(to))
		}
		return to, os.RemoveAll(from)
	}
	return "", errors.New("nothing called that has been drawn on this computer")
}

func inside(folder, file string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && filepath.IsLocal(rel)
}
