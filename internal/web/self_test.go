package web

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestASheetSaysWhoSomebodyIsFirst(t *testing.T) {
	pages := open(t, "banked-fires").selfOf("jory-tallack").Pages
	who, can := pages[0], pages[1]
	if who.Title != "Who you are" || !strings.Contains(who.Text, "**He wants**") || !strings.Contains(who.Text, "## Backstory") || strings.Contains(who.Text, "| STR |") {
		t.Errorf("the first page is %q", who)
	}
	if can.Title != "What you can do" || !strings.Contains(can.Text, "### Attacks") || !strings.Contains(can.Text, "| **Hit Points** | 23 at most |") || strings.Contains(can.Text, "Death Saves") {
		t.Errorf("the second page is %q", can)
	}
}

// What somebody can do now would tell whoever plays their prologue how it ends.
func TestAPrologueKeepsLaterAbilitiesBack(t *testing.T) {
	bolt := func(s *Solo) bool {
		return slices.ContainsFunc(s.selfOf("jory-tallack").Checks, func(c check) bool { return c.Name == "fire bolt" })
	}
	if !bolt(open(t, "banked-fires")) {
		t.Fatal("this tests nothing: he has no fire bolt")
	}
	then := open(t, "banked-fires", game.Event{Kind: game.Prologue, Who: []string{"jory-tallack"}, Place: "the workshop", SeenBy: withGM("jory-tallack")})
	if bolt(then) || len(then.selfOf("jory-tallack").Checks) == 0 {
		t.Error("the prologue offers what he can only do later")
	}
}

func TestASkillSomebodyHasForNowCountsOnTheirPage(t *testing.T) {
	medicine := func(seenBy ...string) int {
		s := open(t, "the-ember-tithe", game.Event{Kind: game.Afflict, Actor: "drakkenne", Condition: &game.Condition{Name: "nurse-wise", Skills: []string{"medicine"}}, SeenBy: withGM(seenBy...)})
		checks := s.selfOf("drakkenne").Checks
		return checks[slices.IndexFunc(checks, func(c check) bool { return c.Name == "medicine" })].Bonus
	}
	if known, unaware := medicine("drakkenne"), medicine(); known != unaware+2 {
		t.Errorf("their page has %+d when they know of it and %+d when they don't", known, unaware)
	}
}
