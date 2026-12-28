package game

import (
	"slices"
	"testing"
)

func TestSomebodyCanMeanSomeOfWhatTheyHave(t *testing.T) {
	const passes = "three stamped passes of the gate"
	for _, c := range []struct {
		what, whole string
		many        int
		name        string
	}{
		{"a stamped pass of the gate", passes, 1, "stamped pass of the gate"},
		{"stamped pass", passes, 1, "stamped pass"},
		{"one of the three stamped passes", passes, 1, "stamped pass"},
		{"the second pass", passes, 1, "pass"},
		{"two of the passes", passes, 2, "two passes"},
		{"the stamped passes", passes, 0, ""},
		{"three passes", passes, 0, ""},
		{"three stamped passes of the gate", passes, 0, ""},
		{"a lantern", passes, 0, ""},
		{"a letter", "two letters", 1, "letter"},
		{"a copy", "4 copies", 1, "copy"},
		{"a rope", "50 ft hempen rope", 0, ""},
		{"a torch", "torch", 0, ""},
	} {
		many, name, ok := Portion(c.what, c.whole)
		if many != c.many || name != c.name || ok != (c.many > 0) {
			t.Errorf("%q, of %q: %d, %q", c.what, c.whole, many, name)
		}
	}
}

func TestWhoeverPartsWithOneOfSeveralKeepsTheRest(t *testing.T) {
	s := Begin()
	s.exchange(Exchange{To: "ossara", Thing: Thing{Name: "three letters", Notes: "They're all alike."}})
	give := func(what, whole string) {
		t.Helper()
		many, name, ok := Portion(what, whole)
		if !ok {
			t.Fatalf("%q isn't some of %q", what, whole)
		}
		s.exchange(Exchange{From: "ossara", To: "lasinne", Thing: Thing{Name: name}, Of: whole, Many: many})
	}
	has := func(id string, want ...string) {
		t.Helper()
		var got []string
		for _, thing := range s.Things[id] {
			got = append(got, thing.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s has %q, not %q", id, got, want)
		}
	}
	give("a letter", "three letters")
	has("ossara", "two letters")
	has("lasinne", "letter")
	if s.Things["ossara"][0].Notes == "" {
		t.Error("she's forgotten what she could tell about them")
	}
	give("a letter", "two letters")
	has("ossara", "letter")
	give("a torch", "10 torches") // from her sheet
	has("ossara", "letter", "nine torches")
	if !s.Parted("ossara", "torches") {
		t.Error("she still has the ones she began with")
	}
}
