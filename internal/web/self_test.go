package web

import (
	"strings"
	"testing"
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
