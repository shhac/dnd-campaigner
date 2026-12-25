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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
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
	c.AddCommand(serveCommand(), playCommand(), continueCommand(), gamesCommand(), showCommand(), extrasCommand(), checkCommand(), doctorCommand(), newCommand())
	return c
}
