package main

import (
	"fmt"

	"github.com/spf13/cobra"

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
	cmd.Flags().BoolVar(&v.browser, "web", false, browser)
	v.away(cmd, "--web, and also open the page to your phone and other devices on your Tailscale network")
}

func (v *viewing) away(cmd *cobra.Command, says string) {
	cmd.Flags().BoolVar(&v.tailscale, "tailscale", false, says)
	cmd.Flags().IntVar(&v.port, "tailscale-port", 8443, "the port the page has on your Tailscale network")
}

func (v viewing) inBrowser() bool { return v.browser || v.tailscale }

// openPage serves one game to the owner's browser and says where to find it. The
// page is there until what it returns is called.
func openPage(cmd *cobra.Command, c web.Config, v viewing) (closePage func(), err error) {
	if c.Theme, err = web.ReadTheme(folderOf(cmd, c.Campaign.ID)); err != nil {
		return nil, err
	}
	if c.Gallery, err = pictures(cmd, c.Campaign.ID); err != nil {
		return nil, err
	}
	page, err := web.Start(c)
	if err != nil {
		return nil, err
	}
	return found(cmd, page.Site, v)
}

// openSite serves the menu.
func openSite(cmd *cobra.Command, m web.Menu, v viewing) (site *web.Site, closeSite func(), err error) {
	if site, err = web.Open(m); err != nil {
		return nil, nil, err
	}
	closeSite, err = found(cmd, site, v)
	return site, closeSite, err
}

// found says where to find a site, and opens the ways to it that the owner wants.
func found(cmd *cobra.Command, site *web.Site, v viewing) (closeSite func(), err error) {
	out := cmd.OutOrStdout()
	if !v.tailscale {
		fmt.Fprintf(out, "Open this in your browser on this computer:\n\n  %s\n\nPress Ctrl-C here to stop.\n\n", site.URL())
		return site.Close, nil
	}
	route, err := tailnet.Open(cmd.Context(), v.port, site.Address())
	if err != nil {
		site.Close()
		return nil, err
	}
	pin := site.Share(route.Host, route.Owner)
	fmt.Fprintf(out, "Open this in your browser on this computer:\n\n  %s\n\nOr on your phone, or anything else on your Tailscale network:\n\n  %s\n\n%s %s\n\nPress Ctrl-C here to stop.\n\n", site.URL(), route.URL(), welcome(route.Owner), pin)
	return func() { route.Close(); site.Close() }, nil
}

func welcome(owner string) string {
	if owner == "" {
		return "This computer isn't signed in to Tailscale as a person, so everybody needs this PIN:"
	}
	return "Devices signed in to Tailscale as you go straight in. Anybody else needs this PIN, and can join the game that's on but not open the menu:"
}
