package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKeepingSomeoneMovesOnlyThem(t *testing.T) {
	stock, to := t.TempDir(), t.TempDir()
	for _, n := range []string{"7", "8"} {
		if err := os.MkdirAll(filepath.Join(stock, "extras", n, "usual"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stock, "extras", n, "usual", "neutral.webp"), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{"..", ".", "9", "7/usual", ""} {
		if err := keep(stock, bad, to); err == nil {
			t.Errorf("kept %q", bad)
		}
	}
	if err := keep(stock, "7", to); err != nil {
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
	if err := keep(stock, "7", to); err == nil {
		t.Error("someone in the campaign was written over")
	}
	if _, err := os.Stat(filepath.Join(stock, "extras", "7")); err != nil {
		t.Error("someone who couldn't be kept was thrown away")
	}
}
