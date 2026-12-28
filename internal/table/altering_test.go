package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// shop is a room with a lamp in it and a yard behind, where the four of them are.
func shop(t *testing.T, more ...game.Event) *Table {
	t.Helper()
	table := opened(t, append([]game.Event{sight(game.OpeningPlace, "A shop. A lamp is lit. The door stands open.", "the yard"), sight("the yard", "Mud.", game.OpeningPlace)}, more...)...)
	table.rounds = 1
	return table
}

func acting(t *testing.T, table *Table, who string, a actArgs) string {
	t.Helper()
	now := &turn{who: who}
	answer, err := table.act(now, who, a)
	if err != nil {
		return err.Error()
	}
	return answer
}

func TestAPlaceKeepsUpWithWhatPeopleDoThere(t *testing.T) {
	table := shop(t)
	table.surroundings("lasinne")
	table.surroundings("ossara")
	if got := acting(t, table, "ossara", actArgs{Text: "Ossara blows out the lamp.", Leaves: "the lamp is out"}); got != "Done." {
		t.Fatalf("Ossara was told %q", got)
	}
	told := table.surroundings("lasinne")
	if !strings.Contains(told, "different since, the latest last: The lamp is out.") || strings.Contains(told, "A shop") || strings.Contains(told, "counts for more") {
		t.Errorf("Lasinne was told %q", told)
	}
	if again := table.surroundings("lasinne"); strings.Contains(again, "The lamp is out") || !strings.Contains(again, "as you were last told") {
		t.Errorf("and then %q", again)
	}
	happen(t, table, placedAt("verdakho", "the yard"), placedAt("verdakho", game.OpeningPlace))
	if come := table.surroundings("verdakho"); !strings.Contains(come, "A lamp is lit") || !strings.Contains(come, "The lamp is out.") {
		t.Errorf("who comes in later was told %q", come)
	}
	for what, now := range map[string]string{"the GM": table.sight(table.state(), game.OpeningPlace), "the reader": table.onRecord(table.state()), "a new conversation": table.asThingsStand("drakkenne")} {
		if !strings.Contains(now, "The lamp is out.") {
			t.Errorf("%s has %q", what, now)
		}
	}
	happen(t, table, sight(game.OpeningPlace, "A dark shop.", "the yard"))
	if now := table.surroundings("ossara"); !strings.Contains(now, "A dark shop.") || strings.Contains(now, "The lamp is out") {
		t.Errorf("described afresh, it's %q", now)
	}
}

// Whoever does it unseen can count on it, and the others find out from the GM.
func TestWhatIsLeftDifferentUnseenIsKnownToThemAlone(t *testing.T) {
	table := shop(t)
	acting(t, table, "ossara", actArgs{Text: "Ossara eases the bolt across.", Leaves: "the door is bolted", Hidden: true})
	if told := table.surroundings("ossara"); !strings.Contains(told, "Only you know this about it, unless you've told somebody: The door is bolted.") {
		t.Errorf("Ossara was told %q", told)
	}
	if told := table.surroundings("lasinne"); strings.Contains(told, "bolted") {
		t.Errorf("Lasinne was told %q", told)
	}
	if told := table.sight(table.state(), game.OpeningPlace); !strings.Contains(told, "Only Ossara knows: The door is bolted.") {
		t.Errorf("the GM was told %q", told)
	}
	happen(t, table, placedAt("verdakho", "the yard"))
	acting(t, table, "verdakho", actArgs{Text: "Verdakho shuts the gate.", Leaves: "the gate is shut", Hidden: true})
	if s := table.state().Sights["the yard"]; !slices.Equal(s.Since, []string{"The gate is shut."}) {
		t.Errorf("with nobody there to hide it from, the yard is %+v", s)
	}
}

func TestWhatIsLeftNamesNobody(t *testing.T) {
	table := shop(t)
	before := len(table.Log.Events())
	if got := acting(t, table, "ossara", actArgs{Text: "Ossara hangs up the cloak.", Leaves: "Lasinne's cloak is on the hook"}); !strings.Contains(got, "Name nobody") || len(table.Log.Events()) != before {
		t.Errorf("Ossara was told %q", got)
	}
}

func TestTheGMAltersOneThingAndTheWaysWithIt(t *testing.T) {
	table := shop(t)
	gm := &turn{who: game.GM}
	if _, err := table.alter(gm, alterArgs{Place: game.OpeningPlace, Now: "the back door is nailed up", Shuts: []string{"The Yard"}, Opens: []string{"the loft"}}); err != nil {
		t.Fatal(err)
	}
	s := table.state()
	if !slices.Equal(s.Sights[game.OpeningPlace].Ways, []string{"the loft"}) || slices.Contains(s.Sights["the yard"].Ways, game.OpeningPlace) || !slices.Contains(s.Sights["the loft"].Ways, game.OpeningPlace) {
		t.Errorf("the ways are %+v", s.Sights)
	}
	if got := sets(table, "ossara", goArgs{Place: "the loft", How: "Ossara climbs."}); table.whereabouts("ossara") != "the loft" {
		t.Errorf("going by the new way: %q", got)
	}
	if _, err := table.alter(gm, alterArgs{Place: game.OpeningPlace, Now: "one of the nails is loose", Known: []string{"Lasinne"}}); err != nil {
		t.Fatal(err)
	}
	if told := table.surroundings("lasinne"); !strings.Contains(told, "loose") {
		t.Errorf("Lasinne was told %q", told)
	}
	if told := table.surroundings("drakkenne"); strings.Contains(told, "loose") {
		t.Errorf("Drakkenne was told %q", told)
	}
	if _, err := table.alter(gm, alterArgs{Place: "the moon", Now: "it's cheese"}); err == nil {
		t.Error("a place that nobody has described was altered")
	}
}

// What's held back for somebody elsewhere waits for play to get to them, whatever
// happens to the place.
func TestAlteringAPlaceLetsNothingHeldBackOut(t *testing.T) {
	held := game.Event{Kind: game.Narration, SeenBy: withGM([]string{"ossara"})}
	if overdue(game.Event{Kind: game.Altered, SeenBy: withGM([]string{"ossara"})}, held) {
		t.Error("it does")
	}
}

// People come and go, and somebody who comes later may not know what they're called.
func TestPeopleArentPartOfAPlace(t *testing.T) {
	table := shop(t)
	gm := &turn{who: game.GM}
	for range 2 {
		_, err := table.alter(gm, alterArgs{Place: game.OpeningPlace, Now: "Lasinne is asleep in the chair"})
		if len(table.state().Sights[game.OpeningPlace].Since) == 0 && err == nil || err != nil && !strings.Contains(err.Error(), "come and go") {
			t.Fatalf("the GM was told %v", err)
		}
	}
	if since := table.state().Sights[game.OpeningPlace].Since; len(since) != 1 {
		t.Errorf("it's stopped once, and then up to the GM: %q", since)
	}
	if _, err := table.describe(&turn{who: game.GM}, describeArgs{Place: game.OpeningPlace, What: "A shop, with Lasinne asleep in it."}); err == nil {
		t.Error("she's part of the shop")
	}
	if _, err := table.alter(&turn{who: game.GM}, alterArgs{Place: game.OpeningPlace, Now: "Lasinne hid a key under the chair", Known: []string{"Lasinne"}}); err != nil {
		t.Errorf("what somebody alone knows can have a name in it: %v", err)
	}
}
