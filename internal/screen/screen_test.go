package screen

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

const gm = game.GM

func scene() []game.Event {
	all := []string{gm, "ossara", "lasinne", "verdakho"}
	keeper := game.CastID("currodze")
	roll := dice.Result{Expr: "1d20+5", Dice: []int{9}, Total: 14}
	return []game.Event{
		{Kind: game.Session, Who: all[1:], SeenBy: all},
		{Kind: game.Arrival, Who: all[1:], Place: "the inn", SeenBy: all},
		{Kind: game.Narration, Actor: gm, Text: "Rain on the shutters, and a fire that has burned down to almost nothing.", SeenBy: all},
		{Kind: game.Enter, Actor: gm, Who: []string{keeper}, Name: "Currodze", Voice: "the innkeeper", Place: "the inn", Text: "You want them gone.", SeenBy: []string{gm, keeper}},
		{Kind: game.Speech, Actor: keeper, Voice: "the innkeeper", Text: "We're shut.", SeenBy: append(all, keeper)},
		{Kind: game.Prompt, Actor: gm, Who: []string{"ossara"}, Text: "She means it.", SeenBy: []string{gm, "ossara"}},
		{Kind: game.Speech, Actor: "ossara", Text: "We can pay.", SeenBy: append(all, keeper)},
		{Kind: game.Action, Actor: "ossara", Text: "Ossara puts a coin on the bar.", SeenBy: append(all, keeper)},
		{Kind: game.Speech, Actor: "lasinne", Text: "She's afraid.", To: []string{"Ossara"}, SeenBy: []string{gm, "lasinne", "ossara"}},
		{Kind: game.Speech, Actor: "verdakho", Text: "Easy.", Toward: "the mule", Sung: true, SeenBy: []string{gm, "verdakho"}},
		{Kind: game.Action, Actor: "verdakho", Text: "Verdakho tries the back door.", SeenBy: []string{gm, "verdakho"}},
		{Kind: game.Roll, Actor: "verdakho", Text: "stealth, " + roll.String(), Roll: &roll, SeenBy: []string{gm, "verdakho"}},
		{Kind: game.Move, Actor: gm, Who: []string{"verdakho"}, Place: "the yard", SeenBy: []string{gm, "verdakho"}},
		{Kind: game.Journal, Actor: "lasinne", Text: "I liked her.", SeenBy: []string{"lasinne"}},
		{Kind: game.Inner, Actor: "lasinne", Text: "Telling Ossara “The ford”.", SeenBy: []string{"lasinne"}},
		{Kind: game.Beat, Actor: gm, Text: "They stayed.", SeenBy: []string{gm}},
	}
}

func shown(t *testing.T, o Options) string {
	t.Helper()
	c, err := campaign.Load("../../campaigns/the-ember-tithe")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	s := New(&out, c, o)
	for _, e := range scene() {
		s.Status("Someone is thinking")
		s.Event(e)
	}
	return out.String()
}

const public = `
── The session begins ──────────────────

Ossara, Lasinne, Verdakho

Game Master → everyone
  Rain on the shutters, and a fire that
  has burned down to almost nothing.

the innkeeper → everyone
  “We're shut.”

Ossara → everyone
  “We can pay.”
  Ossara puts a coin on the bar.

Lasinne → Ossara · quietly
  “She's afraid.”

Verdakho → alone · singing, to the mule
  “Easy.”

Verdakho → nobody else
  Verdakho tries the back door.
  ⚄ stealth: 1d20+5 rolled [9], total 14

Verdakho · now at the yard

── The scene ends ──────────────────────
`

func TestEverythingSaysWhoToWhom(t *testing.T) {
	if got := shown(t, Options{Width: 40}); got != public {
		t.Errorf("got:\n%s", got)
	}
}

func TestRevealAddsWhatOnlyOnePersonKnows(t *testing.T) {
	got := shown(t, Options{Width: 80, Eyes: game.Eyes{Private: true}})
	for _, want := range []string{
		"Game Master · brings in Currodze, known as “the innkeeper”\n  You want them gone.",
		"Game Master → Ossara · asks\n  She means it.", "Lasinne · journal\n  I liked her.", "Game Master · sums up\n  They stayed.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestColourAndStatusLeaveTheSameWords(t *testing.T) {
	got := shown(t, Options{Width: 40, Colour: true, Live: true})
	if !strings.Contains(got, italic+"Ossara puts a coin on the bar."+reset) {
		t.Error("what people do should look different from what they say")
	}
	var kept strings.Builder
	for _, line := range strings.SplitAfter(got, "\n") {
		if i := strings.LastIndex(line, "\r\x1b[2K"); i >= 0 {
			line = line[i+len("\r\x1b[2K"):]
		}
		kept.WriteString(line)
	}
	if plain := escape.ReplaceAllString(kept.String(), ""); plain != public {
		t.Errorf("got:\n%s", plain)
	}
}
