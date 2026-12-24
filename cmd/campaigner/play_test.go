package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// withoutPictures is a campaigns folder where one campaign has no art.
func withoutPictures(t *testing.T, campaign string) string {
	t.Helper()
	folder := t.TempDir()
	from := filepath.Join("../../campaigns", campaign)
	entries, err := os.ReadDir(from)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "art" {
			continue
		}
		to := filepath.Join(folder, campaign, e.Name())
		if e.IsDir() {
			if err := os.CopyFS(to, os.DirFS(filepath.Join(from, e.Name()))); err != nil {
				t.Fatal(err)
			}
			continue
		}
		text, err := os.ReadFile(filepath.Join(from, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), os.WriteFile(to, text, 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func run(args ...string) error {
	c := root()
	c.SetArgs(args)
	return c.Execute()
}

func TestAGameThatCantStartLeavesNothingBehind(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	folder := withoutPictures(t, "the-dimming")

	err := run("play", "the-dimming", "--campaigns", folder, "--web", "--draw")
	if err == nil || !strings.Contains(err.Error(), "style.txt") {
		t.Fatalf("play said %v", err)
	}
	if games, err := store().List(); err != nil || len(games) != 0 {
		t.Errorf("saved games: %v, %v", games, err)
	}

	g, err := store().Create("the-dimming", game.DefaultSettings(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := run("continue", g.ID, "--campaigns", folder, "--web", "--draw"); err == nil {
		t.Fatal("continue drew without a style")
	}
	if saved, err := store().Get(g.ID); err != nil || saved.Settings.Draw {
		t.Errorf("a refused setting was kept: %+v, %v", saved.Settings, err)
	}
}
