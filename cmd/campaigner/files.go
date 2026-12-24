package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/shhac/lib-agent-cli/xdg"
	"github.com/spf13/cobra"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const appName = "app.paulie.dnd-campaigner"

func store() game.Store { return game.Store{Dir: filepath.Join(xdg.StateDir(appName), "games")} }

// sessionsFolder makes a private folder for one run's sessions.
func sessionsFolder() (string, error) {
	parent := filepath.Join(xdg.StateDir(appName), "sessions")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "")
}

func campaignsFolder(cmd *cobra.Command) string {
	dir, _ := cmd.Flags().GetString("campaigns")
	return dir
}

func campaignIDs(cmd *cobra.Command) ([]string, error) {
	entries, err := os.ReadDir(campaignsFolder(cmd))
	if err != nil {
		return nil, fmt.Errorf("finding the campaigns. Run this from the repository, or use --campaigns: %w", err)
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// folderOf is where a campaign is kept.
func folderOf(cmd *cobra.Command, id string) string {
	return filepath.Join(campaignsFolder(cmd), id)
}

// loadCampaign accepts a campaign's folder name, with or without "the-".
func loadCampaign(cmd *cobra.Command, name string) (*campaign.Campaign, error) {
	ids, err := campaignIDs(cmd)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if id == name || id == "the-"+name {
			return campaign.Load(folderOf(cmd, id))
		}
	}
	return nil, fmt.Errorf("there is no campaign called %q. There is: %s", name, strings.Join(ids, ", "))
}
