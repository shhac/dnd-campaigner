package campaign

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestOnlyNamesInWhatEverybodyReadsAreKnown(t *testing.T) {
	c := &Campaign{
		docs: []Doc{{Path: "common/world.md", Text: "Everyone buys bread from Tam Orrel, by the Long Weir."}, {Path: "gm/overview.md", Text: "Wren Vale hides in the Sunken Hall."}},
		Cast: []Person{{ID: "cast/tam-orrel", Name: "Tam Orrel"}, {ID: "cast/wren-vale", Name: "Wren Vale"}},
	}
	c.Known = c.known([]string{"the Long Weir", "the Sunken Hall"})
	for name, want := range map[string]bool{"Tam": true, "Long Weir": true, "Wren Vale": false, "Wren": false} {
		if c.Knows(name) != want {
			t.Errorf("knowing %q is %v", name, !want)
		}
	}
	for _, k := range c.Known {
		if k.Is == game.Person && k.Name != "Tam Orrel" {
			t.Errorf("%s is known", k.Name)
		}
	}
	problems := strings.Join(c.Problems(), "\n")
	if !strings.Contains(problems, "the Sunken Hall") || strings.Contains(problems, "the Long Weir") {
		t.Errorf("a place that is only in the GM's files wasn't reported, or one that isn't was: %s", problems)
	}
}
