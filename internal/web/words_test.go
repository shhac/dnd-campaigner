package web

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func lineOf(t *testing.T, kind game.Kind, events ...game.Event) Line {
	t.Helper()
	s := open(t, "the-ember-tithe", events...)
	v := newView(Viewer{As: "ossara"}, s.Campaign, s.look)
	for _, e := range s.Events() {
		v.take(e)
	}
	for _, l := range v.lines {
		if l.Kind == kind {
			return l
		}
	}
	t.Fatalf("no line of kind %s in %+v", kind, v.lines)
	return Line{}
}

// A scene takes time that only the GM is told of.
func TestTimeIsCountedFromTheHourOnThePage(t *testing.T) {
	all := withGM("ossara")
	l := lineOf(t, game.Time,
		game.Event{Kind: game.Session, Who: []string{"ossara"}, SeenBy: all},
		game.Event{Kind: game.Arrival, Who: []string{"ossara"}, Place: "the inn", SeenBy: all},
		game.Event{Kind: game.Time, Clock: 2400, SeenBy: all},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: all},
		game.Event{Kind: game.Beat, Actor: game.GM, Text: "Done.", Clock: 2460, SeenBy: withGM()},
		game.Event{Kind: game.Time, Actor: game.GM, Text: "25 minutes later", Clock: 2485, SeenBy: all},
	)
	if l.FromName != "1 hour and 25 minutes later" {
		t.Errorf("the page says %q", l.FromName)
	}
}

func TestARollSaysWhatElseTheyMeantToUse(t *testing.T) {
	all := withGM("ossara")
	roll := func(what string, mode dice.Mode, seen ...string) *Roll {
		r := dice.Roller(func(int) int { return 9 }).D20(2, mode)
		return lineOf(t, game.Roll,
			game.Event{Kind: game.Session, Who: []string{"ossara", "verdakho"}, SeenBy: withGM("ossara", "verdakho")},
			game.Event{Kind: game.Arrival, Who: []string{"ossara", "verdakho"}, Place: "the inn", SeenBy: withGM("ossara", "verdakho")},
			game.Event{Kind: game.Attempt, Actor: "verdakho", Text: "Verdakho holds on.", Skill: "CON", SeenBy: withGM(seen...)},
			game.Event{Kind: game.Roll, Actor: "verdakho", Text: game.RollText(what, r), Roll: &r, SeenBy: all},
		).Roll
	}
	if r := roll("CHA", dice.Advantage, "ossara", "verdakho"); r.Asked != "CON" || r.Mode != "advantage" {
		t.Errorf("%+v", r)
	}
	if r := roll("con", dice.Normal, "ossara", "verdakho"); r.Asked != "" || r.Mode != "" {
		t.Errorf("%+v", r)
	}
	if r := roll("DEX save", dice.Disadvantage, "ossara", "verdakho"); r.Asked != "" || r.Mode != "disadvantage" {
		t.Errorf("%+v", r)
	}
	if r := roll("CHA", dice.Normal, "verdakho"); r.Asked != "" {
		t.Errorf("Ossara was told of an attempt she didn't see: %+v", r)
	}
}

// Why they go names them already, so the caption doesn't do it again.
func TestACaptionNamesWhoMovesOnce(t *testing.T) {
	both := []string{"ossara", "verdakho"}
	move := func(why string) Line {
		return lineOf(t, game.Move,
			game.Event{Kind: game.Session, Who: both, SeenBy: withGM(both...)},
			game.Event{Kind: game.Arrival, Who: both, Place: "the inn", SeenBy: withGM(both...)},
			game.Event{Kind: game.Move, Actor: game.GM, Who: both, Place: "the yard", Here: why, SeenBy: withGM(both...)},
		)
	}
	if l := move("Ossara and Verdakho have gone out to see to the mule."); l.FromName != "" || l.How != "now at the yard" || l.Why == "" {
		t.Errorf("%+v", l)
	}
	if l := move("Ossara has gone out to see to the mule."); l.FromName != "Ossara, Verdakho" || l.Why == "" {
		t.Errorf("%+v", l)
	}
}

// The page puts the skill beside what somebody tries, and whoever a lie is told to
// isn't to know that it's one.
func TestALieIsntLabelledForWhoeverItsToldTo(t *testing.T) {
	seen := []string{"ossara", "verdakho"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: seen, SeenBy: withGM(seen...)},
		game.Event{Kind: game.Arrival, Who: seen, Place: "the inn", SeenBy: withGM(seen...)},
		game.Event{Kind: game.Attempt, Actor: "verdakho", Text: "Verdakho shrugs.", Skill: "deception", Hope: "She lets it go.", SeenBy: withGM(seen...)},
	)
	for as, want := range map[string]string{"": "deception", "verdakho": "deception", "ossara": ""} {
		p := through(s, as)
		lines := p.catchUp()
		if got := lines[len(lines)-1]; got.Kind != game.Attempt || got.Skill != want {
			t.Errorf("through %q it's a %s with %q", as, got.Kind, got.Skill)
		}
	}
}
