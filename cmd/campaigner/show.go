package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// printer shows play to the owner. Unless revealed, it leaves out what only one
// person at the table knows.
type printer struct {
	out      io.Writer
	campaign *campaign.Campaign
	reveal   bool
}

func (p printer) event(e game.Event) {
	if line := p.line(e); line != "" {
		fmt.Fprintln(p.out, line+"\n")
	}
}

func (p printer) line(e game.Event) string {
	who := p.name(e.Actor)
	switch e.Kind {
	case game.Narration:
		return p.only(e) + e.Text
	case game.Speech:
		if e.Voice != "" {
			who = e.Voice
		}
		return fmt.Sprintf("%s%s: “%s”", p.only(e), who, e.Text)
	case game.Action, game.Attempt:
		if c, ok := p.campaign.Character(e.Actor); ok && c.Mentioned(e.Text) {
			return p.only(e) + e.Text
		}
		return fmt.Sprintf("%s%s: %s", p.only(e), who, e.Text)
	case game.Roll:
		return fmt.Sprintf("  [%s, %s]", who, e.Text)
	case game.Session:
		return p.session(e)
	case game.Arrival:
		return ""
	case game.Prompt:
		return p.private(who, "asks "+strings.Join(p.names(e.Who), ", "), e.Text)
	}
	return p.private(who, string(e.Kind), e.Text)
}

func (p printer) private(who, what, text string) string {
	if !p.reveal {
		return ""
	}
	return fmt.Sprintf("  {%s, %s: %s}", who, what, text)
}

func (p printer) session(e game.Event) string {
	if e.Closed {
		return "— The session ends —"
	}
	return "— The session begins: " + strings.Join(p.names(e.Who), ", ") + " —"
}

// only marks what part of the company didn't perceive.
func (p printer) only(e game.Event) string {
	heard := slices.DeleteFunc(slices.Clone(e.SeenBy), func(id string) bool { return id == game.GM || id == e.Actor })
	switch {
	case e.Actor != game.GM && len(heard) == 0:
		return "(unseen) "
	case len(e.To) > 0 || (e.Actor == game.GM && len(heard) == 1):
		return "(only to " + strings.Join(p.names(heard), ", ") + ") "
	}
	return ""
}

func (p printer) name(id string) string {
	if c, ok := p.campaign.Character(id); ok {
		return c.Name
	}
	return "Game Master"
}

func (p printer) names(ids []string) []string {
	var all []string
	for _, id := range ids {
		all = append(all, p.name(id))
	}
	return all
}

func showCommand() *cobra.Command {
	var reveal bool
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
			if as != "" {
				c, ok := design.Resolve(as)
				if !ok {
					return fmt.Errorf("%s isn't in this campaign's party", as)
				}
				events, reveal = game.Witnessed(events, c.ID), true
			}
			p := printer{out: cmd.OutOrStdout(), campaign: design, reveal: reveal}
			for _, e := range events {
				p.event(e)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&reveal, "reveal", false, "also show journals, private rolls and the Game Master's notes")
	cmd.Flags().StringVar(&as, "as", "", "show only what this character knows of, private parts included")
	return cmd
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
