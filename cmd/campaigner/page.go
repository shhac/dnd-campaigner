package main

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/tailnet"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// viewing is where the owner wants to see a game.
type viewing struct {
	browser   bool
	tailscale bool
	port      int
}

func (v *viewing) flags(cmd *cobra.Command, browser string) {
	f := cmd.Flags()
	f.BoolVar(&v.browser, "web", false, browser)
	f.BoolVar(&v.tailscale, "tailscale", false, "--web, and also open the page to your phone and other devices on your Tailscale network")
	f.IntVar(&v.port, "tailscale-port", 8443, "the port the page has on your Tailscale network")
}

func (v viewing) inBrowser() bool { return v.browser || v.tailscale }

// openPage serves a game to the owner's browser and says where to find it. The
// page is there until what it returns is called.
func openPage(cmd *cobra.Command, c web.Config, v viewing) (*web.Server, func(), error) {
	dir := filepath.Join(campaignsFolder(cmd), c.Campaign.ID)
	var err error
	if c.Theme, err = web.ReadTheme(dir); err != nil {
		return nil, nil, err
	}
	if c.Gallery, err = art.Load(dir); err != nil {
		return nil, nil, err
	}
	page, err := web.Start(c)
	if err != nil {
		return nil, nil, err
	}
	out := cmd.OutOrStdout()
	if !v.tailscale {
		fmt.Fprintf(out, "Open this in your browser on this computer:\n\n  %s\n\nPress Ctrl-C here to stop.\n\n", page.URL())
		return page, page.Close, nil
	}
	route, err := tailnet.Open(cmd.Context(), v.port, page.Address())
	if err != nil {
		page.Close()
		return nil, nil, err
	}
	pin := page.Share(route.Host, route.Owner)
	fmt.Fprintf(out, "Open this in your browser on this computer:\n\n  %s\n\nOr on your phone, or anything else on your Tailscale network:\n\n  %s\n\n%s %s\n\nPress Ctrl-C here to stop.\n\n", page.URL(), route.URL(), welcome(route.Owner), pin)
	return page, func() { route.Close(); page.Close() }, nil
}

func welcome(owner string) string {
	if owner == "" {
		return "This computer isn't signed in to Tailscale as a person, so everybody needs this PIN:"
	}
	return "Devices signed in to Tailscale as you go straight in. Anybody else needs this PIN:"
}
