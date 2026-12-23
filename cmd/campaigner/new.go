package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/shhac/lib-agent-cli/xdg"
	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/design"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

func newCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "new", Short: "Design a campaign or a character in conversation"}
	cmd.AddCommand(
		designCommand(design.Campaign, "campaign FOLDER [IDEA...]", "Design a new campaign",
			"Design a new campaign in conversation. FOLDER names it, such as the-ember-tithe."),
		designCommand(design.Character, "character CAMPAIGN [IDEA...]", "Add a character to a campaign",
			"Design a party member, or someone the Game Master plays, for a campaign that exists."),
	)
	return cmd
}

func designCommand(kind design.Kind, use, short, long string) *cobra.Command {
	var modelName string
	cmd := &cobra.Command{
		Use: use, Short: short,
		Long: long + "\n\nNothing is saved to the campaigns folder until you agree. If you leave early, the draft is kept and the same command picks it up.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			model, err := seat.ParseModel(modelName)
			if err != nil {
				return err
			}
			id := args[0]
			if kind == design.Character {
				c, err := loadCampaign(cmd, id)
				if err != nil {
					return err
				}
				id = c.ID
			}
			folder, err := sessionsFolder()
			if err != nil {
				return err
			}
			defer os.RemoveAll(folder)
			err = design.Run(cmd.Context(), design.Config{
				Kind: kind, Campaigns: campaignsFolder(cmd), ID: id,
				Draft: filepath.Join(xdg.StateDir(appName), "drafts", string(kind), id),
				Idea:  strings.Join(args[1:], " "), Model: model,
				Opener: seat.Sealed{Dir: folder}, Roll: dice.Fair,
				Owner: &terminal{in: bufio.NewReader(cmd.InOrStdin()), out: cmd.OutOrStdout()},
			})
			if errors.Is(err, io.EOF) || cmd.Context().Err() != nil {
				fmt.Fprintln(cmd.OutOrStdout(), "\nStopped. Your draft is kept, and the same command picks it up.")
				return nil
			}
			return err
		},
	}
	cmd.Flags().StringVar(&modelName, "model", "claude:opus", "who helps with the design, as engine:model")
	return cmd
}

// terminal is the owner at a keyboard.
type terminal struct {
	in  *bufio.Reader
	out io.Writer
}

func (t *terminal) Ask(message string) (string, error) {
	fmt.Fprintf(t.out, "\n%s\n", message)
	for {
		fmt.Fprint(t.out, "\n> ")
		line, err := t.in.ReadString('\n')
		if reply := strings.TrimSpace(line); reply != "" {
			return reply, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func (t *terminal) Agree(question string) (bool, error) {
	reply, err := t.Ask(question + " (yes or no)")
	return strings.HasPrefix(strings.ToLower(reply), "y"), err
}

func (t *terminal) Status(s string) { fmt.Fprintln(t.out, "· "+s) }
