package game

import (
	"strings"
	"testing"
)

func TestWhatIsDoneInTheMiddleOfALineStaysWhereItCame(t *testing.T) {
	line := "My brother. " + Amid("He looks at the door.") + " Never mind."
	parts := Stretches(line)
	if len(parts) != 3 || parts[0] != (Stretch{"My brother.", false}) || parts[1] != (Stretch{"He looks at the door.", true}) || parts[2] != (Stretch{"Never mind.", false}) {
		t.Errorf("%q came apart into %v", line, parts)
	}
	if got := Said(line, " "); got != "My brother. Never mind." {
		t.Errorf("the words are %q", got)
	}
	if plain := "Never mind."; Said(plain, " ") != plain || len(Stretches(plain)) != 1 {
		t.Error("a line with nothing done in it comes apart")
	}
}

// Somebody who only hears it can tell that it stopped, and not why. Nobody learns that
// they couldn't see.
func TestWhoeverOnlyHearsALineIsntToldWhatWasDone(t *testing.T) {
	e := Event{Kind: Speech, Actor: "ossara", Text: "My brother. [She hides the key.] Never mind.", Mood: "worried", SeenBy: []string{GM, "ossara", "drakkenne", "lasinne"}, Unseen: []string{"lasinne"}}
	if got := e.For("lasinne"); got.Text != "My brother. … Never mind." || got.Mood != "" || got.Unseen != nil {
		t.Errorf("Lasinne can't see, and is told %q (%v)", got.Text, got.Unseen)
	}
	for _, by := range []string{GM, "ossara", "drakkenne", ""} {
		if got := e.For(by); got.Text != e.Text || got.Mood != e.Mood || got.Unseen != nil {
			t.Errorf("%q is told %q (%v)", by, got.Text, got.Unseen)
		}
	}
}

func TestWhatIsDoneInTheMiddleOfALineNamesNobodyInDisguise(t *testing.T) {
	e := Event{Kind: Speech, Actor: "lasinne", Text: "Ossara? [Lasinne looks at Ossara.] Gone.", SeenBy: []string{GM, "lasinne", "ossara", "drakkenne"},
		Guises: map[string]Guise{"ossara": {As: "the pedlar", Names: []string{"Ossara"}, Knows: []string{"ossara", "lasinne"}}}}
	if got := e.For("drakkenne").Text; !strings.HasPrefix(got, "Ossara? ") || strings.Contains(got, "at Ossara") || !strings.Contains(got, "looks at the pedlar") {
		t.Errorf("who doesn't know is told %q", got)
	}
}
