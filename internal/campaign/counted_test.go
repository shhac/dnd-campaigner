package campaign

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestEverySheetCountsWhatItSays(t *testing.T) {
	sheets, err := filepath.Glob("../../campaigns/*/party/*/sheet.md")
	if err != nil || len(sheets) == 0 {
		t.Fatal("no sheets", err)
	}
	for _, p := range sheets {
		raw, _ := os.ReadFile(p)
		s, err := ParseSheet(string(raw))
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		slots := 0
		for _, c := range s.Counts {
			slots += c.Slot
		}
		if knows := strings.Contains(string(raw), "**1st Level"); knows != (slots > 0) {
			t.Errorf("%s: knows spells %v, but has slots worth %d", p, knows, slots)
		}
		if dice := s.Counts[len(s.Counts)-1]; dice.Name != hitDice || dice.Of < 1 || dice.Sides < 6 {
			t.Errorf("%s: hit dice are %+v", p, dice)
		}
	}
}

func TestAThingIsFoundHoweverItsWritten(t *testing.T) {
	s := Sheet{Counts: []Counted{{Name: "1st-level spell slots", Slot: 1}, {Name: "2nd-level spell slots", Slot: 2}, {Name: "Stone's Endurance"}, {Name: "Sorcery Points"}}}
	for written, want := range map[string]string{
		"1st-level spell slot": "1st-level spell slots", "2nd level slot": "2nd-level spell slots", "1st": "1st-level spell slots",
		"stone's endurance": "Stone's Endurance", "sorcery point": "Sorcery Points", "3rd-level spell slots": "", "slots": "",
	} {
		if got, _ := s.Find(written); got.Name != want {
			t.Errorf("%q found %q, want %q", written, got.Name, want)
		}
	}
}

func TestWhatARestGivesBack(t *testing.T) {
	c := Character{ID: "x", Sheet: Sheet{Counts: []Counted{
		{Name: "slots", Of: 4, Back: Long, Slot: 1}, {Name: "wind", Of: 1, Back: Short}, {Name: "kit", Of: 10},
		{Name: "heat", Rises: true, Eases: 2}, {Name: "shield heat", Rises: true, Eases: everything}, {Name: hitDice, Of: 5, Back: Long, Sides: 8},
	}}}
	used := game.Replay([]game.Event{{Kind: game.Tally, Actor: "x", Counts: []game.Count{
		{Name: "slots", Now: 1, Of: 4}, {Name: "wind", Now: 0, Of: 1}, {Name: "kit", Now: 3, Of: 10}, {Name: "heat", Now: 5}, {Name: "shield heat", Now: 3}, {Name: hitDice, Now: 1, Of: 5},
	}}})
	for _, night := range []struct {
		long bool
		want map[string]int
	}{
		{false, map[string]int{"wind": 1, "heat": 3, "shield heat": 0}},
		{true, map[string]int{"slots": 4, "wind": 1, "heat": 0, "shield heat": 0, hitDice: 3}},
	} {
		got := map[string]int{}
		for _, change := range c.Rested(used, night.long) {
			got[change.Name] = change.Now
		}
		if len(got) != len(night.want) {
			t.Errorf("long %v: changed %v, want %v", night.long, got, night.want)
		}
		for name, now := range night.want {
			if got[name] != now {
				t.Errorf("long %v: %s is %d, want %d", night.long, name, got[name], now)
			}
		}
	}
}

func TestATableOfCountsHasToMakeSense(t *testing.T) {
	head := "\n## What Runs Out\n\n| What | How many | Comes back after a |\n|---|---|---|\n"
	rises := "\n## What Builds Up\n\n| What | Goes up with | A short rest takes off |\n|---|---|---|\n"
	for text, want := range map[string]string{
		head + "| Rage | three | long rest |\n":                              "needs a number",
		head + "| Rage | 3 | sunrise |\n":                                    "comes back after",
		head + "| Rage | 3 | - |\n| rage | 2 | - |\n":                        "counted twice",
		rises + "| Heat | spell slots, by their level | some |\n":            "takes a number off",
		"\n### Spell Slots\n| 1st |\n|---|\n| 4 |\n":                         "list the spell slots in",
		head + "| Rage | 3 | long rest |\n" + rises + "| Heat | x | all |\n": "",
	} {
		_, err := parseCounts(text)
		if (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%q gave %v, want %q", text, err, want)
		}
	}
}
