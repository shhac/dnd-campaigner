package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/screen"
	"github.com/shhac/dnd-campaigner/internal/web"
)

func showCommand() *cobra.Command {
	var reveal bool
	var view viewing
	var as string
	cmd := &cobra.Command{
		Use:   "show [GAME]",
		Short: "Read back what happened in a game",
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
			events, err := game.ReadLog(store().LogFile(g.ID))
			if err != nil {
				return err
			}
			if !view.inBrowser() {
				return readBack(cmd.OutOrStdout(), design, events, as, reveal)
			}
			if as != "" {
				return errors.New("choose whose eyes to look through on the page itself, not with --as")
			}
			_, closePage, err := openPage(cmd, web.Config{Campaign: design, Events: func() []game.Event { return events }, Finished: true, Private: reveal, Moments: store().Moments(g.ID)}, view)
			if err != nil {
				return err
			}
			defer closePage()
			<-cmd.Context().Done()
			return nil
		},
	}
	cmd.Flags().BoolVar(&reveal, "reveal", false, "also show journals, private rolls and the Game Master's notes")
	view.flags(cmd, "play it back in your browser")
	cmd.Flags().StringVar(&as, "as", "", "show only what this character knows of, private parts included")
	return cmd
}

// readBack prints a game, as one character knows it or in full.
func readBack(out io.Writer, design *campaign.Campaign, events []game.Event, as string, reveal bool) error {
	witness, err := witnessing(design, as)
	if err != nil {
		return err
	}
	options := screen.For(os.Stdout, reveal)
	if c, ok := design.Resolve(as); ok {
		options.As = c.ID
	}
	play := screen.New(out, design, options)
	for _, e := range events {
		if !witness(e) {
			play.Meet(e)
			continue
		}
		play.Event(e)
	}
	return nil
}

// witnessing picks the events one character knows of, or all of them for nobody.
func witnessing(design *campaign.Campaign, as string) (func(game.Event) bool, error) {
	if as == "" {
		return func(game.Event) bool { return true }, nil
	}
	c, ok := design.Resolve(as)
	if !ok {
		return nil, fmt.Errorf("%s isn't in this campaign's party", as)
	}
	return func(e game.Event) bool { return e.Witnessed(c.ID) }, nil
}

func gamesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "games",
		Short: "List saved games, newest first",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			games, unread := store().List()
			for _, g := range games {
				events, err := game.ReadLog(store().LogFile(g.ID))
				if err != nil {
					unread = errors.Join(unread, fmt.Errorf("%s: %w", g.ID, err))
					continue
				}
				s := game.Replay(events)
				state := "finished its last session"
				if s.Open {
					state = "stopped part-way"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s  sessions: %d, %s\n", g.ID, s.Sessions, state)
			}
			return unread
		},
	}
}
