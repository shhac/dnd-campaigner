package main

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// openPage serves a game to the owner's browser and says where to find it.
func openPage(cmd *cobra.Command, c web.Config) (*web.Server, error) {
	dir := filepath.Join(campaignsFolder(cmd), c.Campaign.ID)
	var err error
	if c.Theme, err = web.ReadTheme(dir); err != nil {
		return nil, err
	}
	if c.Gallery, err = art.Load(dir); err != nil {
		return nil, err
	}
	page, err := web.Start(c)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Open this in your browser on this computer:\n\n  %s\n\nPress Ctrl-C here to stop.\n\n", page.URL())
	return page, nil
}
