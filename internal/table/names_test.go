package table

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// A new character called Voss Marren joins a party that has a Corwin Voss.
func TestAnAmbiguousNameReachesNobody(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the-rot-beneath")
	if err := os.CopyFS(dir, os.DirFS("../../campaigns/the-rot-beneath")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(dir, "party/voss-marren"), os.DirFS(filepath.Join(dir, "party/corwin-voss"))); err != nil {
		t.Fatal(err)
	}
	sheet := filepath.Join(dir, "party/voss-marren/sheet.md")
	text, _ := os.ReadFile(sheet)
	if err := os.WriteFile(sheet, []byte(strings.Replace(string(text), "# Corwin Voss", "# Voss Marren", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	campaign := load(t, dir)
	if problems := strings.Join(campaign.Problems(), "\n"); !strings.Contains(problems, "voss-marren") {
		t.Errorf("the check missed it: %q", problems)
	}
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who == game.GM {
			use("narrate", m{"text": "SECRET-ONE", "to": []string{"Voss"}})
			use("narrate", m{"text": "FOR-MARREN", "to": []string{"Voss Marren"}})
			use("hand_over", handTo("Gideon"))
			return nil
		}
		if who == "Gideon" {
			use("say", m{"text": "SECRET-TWO", "to": []string{"Voss"}})
		}
		return nil
	})
	table := ember(t, openLog(t), 1, fake)
	table.Campaign = campaign
	if err := table.Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	corwin, marren := fake.given["Corwin"].String(), fake.given["Voss"].String()
	if strings.Contains(corwin+marren, "SECRET") || strings.Contains(corwin, "FOR-MARREN") {
		t.Error("an ambiguous name reached somebody")
	}
	if !strings.Contains(marren, "FOR-MARREN") {
		t.Error("a full name should still work")
	}
}
