package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeepingSomeoneMovesOnlyThem(t *testing.T) {
	stock, folder := t.TempDir(), t.TempDir()
	to := filepath.Join(folder, "art", "extras")
	for _, n := range []string{"7", "8"} {
		if err := os.MkdirAll(filepath.Join(stock, "extras", n, "usual"), 0o700); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{"neutral.webp": n, "neutral.json": "{}"} {
			if err := os.WriteFile(filepath.Join(stock, "extras", n, "usual", name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, bad := range []string{"..", ".", "9", "7/usual", ""} {
		if _, err := keep(stock, bad, folder); err == nil {
			t.Errorf("kept %q", bad)
		}
	}
	if _, err := keep(stock, "7", folder); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(to, "7", "usual", "neutral.webp")); string(got) != "7" {
		t.Error("the picture didn't arrive")
	}
	if left, _ := os.ReadDir(filepath.Join(stock, "extras")); len(left) != 1 || left[0].Name() != "8" {
		t.Errorf("left on this computer: %v", left)
	}
	if err := os.MkdirAll(filepath.Join(stock, "extras", "7"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stock, "extras", "7", "usual"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := keep(stock, "7", folder); err == nil {
		t.Error("someone in the campaign was written over")
	}
	if _, err := os.Stat(filepath.Join(stock, "extras", "7")); err != nil {
		t.Error("someone who couldn't be kept was thrown away")
	}
}

func TestAPlaceIsKeptOnlyIfTheCampaignStillOpens(t *testing.T) {
	stock, folder := t.TempDir(), t.TempDir()
	for id, name := range map[string]string{"shop-1": "a shop", "shop-2": "A shop"} {
		dir := filepath.Join(stock, "places", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for file, text := range map[string]string{"day.webp": "x", "place.json": `{"name": "` + name + `", "lights": ["day"], "approved": true}`} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := keep(stock, "shop-1", folder); err != nil {
		t.Fatal(err)
	}
	if _, err := keep(stock, "shop-2", folder); err == nil {
		t.Error("two places have one name")
	}
	for file, want := range map[string]bool{
		filepath.Join(folder, "art", "places", "shop-1", "day.webp"): true,
		filepath.Join(folder, "art", "places", "shop-2"):             false,
		filepath.Join(stock, "places", "shop-1"):                     false,
		filepath.Join(stock, "places", "shop-2", "day.webp"):         true,
	} {
		if _, err := os.Stat(file); (err == nil) != want {
			t.Errorf("%s: %v", file, err)
		}
	}
}
