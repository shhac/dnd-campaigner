// Command campaigner plays Dungeons & Dragons with an AI Game Master and AI
// party members, each in a sealed session of their own.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

var version = "dev"

func main() {
	// An engine starts the bridge, and its output is the tool protocol itself,
	// so nothing else may run first.
	if len(os.Args) == 2 && os.Args[1] == seat.BridgeCommand {
		if seat.Bridge(context.Background()) != nil {
			os.Exit(1)
		}
		return
	}
	// Claude Code keeps notes between conversations, and every seat signs in as
	// the same person, so one character could read what another wrote. The
	// library passes this on but doesn't let a session set it.
	_ = os.Setenv("CLAUDE_CODE_DISABLE_AUTO_MEMORY", "1")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := root().ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "campaigner: "+err.Error())
		os.Exit(1)
	}
}

func root() *cobra.Command {
	c := &cobra.Command{
		Use:           "campaigner",
		Short:         "Play Dungeons & Dragons with an AI Game Master and an AI party",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	c.PersistentFlags().String("campaigns", "campaigns", "the folder campaigns are in")
	c.AddCommand(playCommand(), continueCommand(), gamesCommand(), showCommand(), checkCommand(), doctorCommand(), newCommand())
	return c
}
