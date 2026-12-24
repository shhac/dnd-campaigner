package campaign

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNothingIsLostWhenASheetIsTakenApart(t *testing.T) {
	sheets, _ := filepath.Glob("../../campaigns/*/party/*/sheet.md")
	if len(sheets) == 0 {
		t.Fatal("no sheets")
	}
	for _, file := range sheets {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		_, sheet, _ := strings.Cut(string(raw), "\n")
		who, can := Apart(sheet)
		if strings.Contains(who, "| **Class** |") || !strings.Contains(can, "| **Class** |") {
			t.Errorf("%s: their class isn't with what they can do", file)
		}
		if strings.Contains(who+can, "**Campaign**") {
			t.Errorf("%s: says which campaign it's for", file)
		}
		for line := range strings.Lines(sheet) {
			line = strings.TrimSpace(line)
			if left(line) || strings.Contains(who, line) || strings.Contains(can, line) {
				continue
			}
			t.Errorf("%s loses %q", file, line)
		}
	}
}

// left is what is left out or changed on purpose.
func left(line string) bool {
	for _, start := range []string{"## Basic Information", "**Campaign**", "**Death Saves**", "| **Hit Points**", "- **Hold**"} {
		if strings.HasPrefix(line, start) {
			return true
		}
	}
	return false
}
