package table

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// A place without a picture is drawn while play goes on, from what anybody there
// can see, and only those there are shown it. When it gets dark it's lit again.
func TestAPlaceIsDrawnWhilePlayGoesOn(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	var (
		mu      sync.Mutex
		scenes  []art.Scene
		answers []string
	)
	stock := t.TempDir()
	drawn := func() int { mu.Lock(); defer mu.Unlock(); return len(scenes) }
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		if closing(told) {
			return nil
		}
		if who != game.GM {
			use("say", m{"text": "Quiet in here."})
			return nil
		}
		switch turn {
		case 1:
			use("show_place", m{"place": game.OpeningPlace, "picture": "planted-square"})
			use("move", m{"who": []string{"Verdakho"}, "place": "the shop"})
			answers = append(answers,
				use("describe", m{"place": "the shop", "what": "Boots to the ceiling."}),
				use("describe", m{"place": "the shop", "what": "Boots to the ceiling.", "sort": "Verdakho's shop"}),
				use("describe", m{"place": game.OpeningPlace, "what": "A square with a well."}),
				use("describe", m{"place": "the shop", "what": "Boots to the ceiling.", "sort": "a cobbler's shop"}),
				use("describe", m{"place": "the shop", "what": "The last on the left is hollow.", "known_to": []string{"Verdakho"}}))
			use("hand_over", handTo("Verdakho"))
		case 2:
			use("pass_time", m{"until": "22:00"})
			use("hand_over", handTo("Verdakho"))
		default:
			use("end_beat", m{"summary": "Done."})
		}
		return nil
	})
	log := openLog(t)
	table := ember(t, log, 1, fake)
	table.Gallery = gallery
	table.DrawPlace = func(_ context.Context, s art.Scene) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		scenes = append(scenes, s)
		lights := []string{game.Day}
		if s.Of != "" {
			lights = append(lights, s.Light)
		}
		dir := filepath.Join(stock, "places", "shop-1")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		tags, _ := json.Marshal(art.Place{Name: "a cobbler's shop", Lights: lights, Approved: true})
		for name, text := range map[string]string{"place.json": string(tags), s.Light + ".webp": "x"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				return "", err
			}
		}
		return "shop-1", gallery.Stock(stock)
	}
	table.Hold = func(context.Context) error {
		for until := time.Now().Add(5 * time.Second); len(table.studio.done) < len(table.backdrops.asked)-shownSoFar(log) && time.Now().Before(until); {
			time.Sleep(time.Millisecond) // reading, while the artist finishes
		}
		return nil
	}
	play(t, table)
	for i, want := range []string{"about to be drawn", "Leave Verdakho", "Everyone there", "Everyone there", "Only "} {
		if !strings.Contains(answers[i], want) {
			t.Errorf("answer %d was %q", i, answers[i])
		}
	}
	if drawn() != 2 || scenes[0] != (art.Scene{Sort: "a cobbler's shop", What: "Boots to the ceiling.", Light: game.Day}) || scenes[1] != (art.Scene{Of: "shop-1", Light: game.Night}) {
		t.Errorf("drew %+v", scenes)
	}
	if n := shownSoFar(log); n != 2 {
		t.Errorf("put up %d times", n)
	}
	for _, e := range log.Events() {
		if e.Kind == game.Setting && e.Look == "shop-1" && (e.Place != "the shop" || !slices.Equal(e.SeenBy, []string{game.GM, "verdakho"})) {
			t.Errorf("shown as %+v", e)
		}
	}
	if _, light, _ := gallery.Shown("the shop", table.state().Scenery("the shop")); light != game.Night {
		t.Errorf("at night it's shown by %s", light)
	}
}

func shownSoFar(log *game.Log) int {
	n := 0
	for _, e := range log.Events() {
		if e.Kind == game.Setting && e.Look == "shop-1" {
			n++
		}
	}
	return n
}

func TestAPictureTheGMChoseMeanwhileStays(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	log := openLog(t)
	table := ember(t, log, 1, newFake(t, nil))
	table.Gallery = gallery
	for _, e := range []game.Event{
		{Kind: game.Arrival, Actor: game.GM, Who: []string{"verdakho"}, Place: "the shop", SeenBy: []string{game.GM, "verdakho"}},
		{Kind: game.Setting, Actor: game.GM, Place: "the shop", Look: "planted-attic", SeenBy: []string{game.GM, "verdakho"}},
	} {
		if _, err := table.write(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := table.unveil("the shop", "planted-belfry"); err != nil {
		t.Fatal(err)
	}
	if got := table.state().Scenery("the shop").Picture; got != "planted-attic" {
		t.Errorf("it's shown as %s", got)
	}
}

// A picture that was finished after a game was left is there when it's picked up
// again, and nobody need draw it twice.
func TestAPlaceThatHasBeenDrawnIsNotDrawnAgain(t *testing.T) {
	gallery, err := art.Load(planted(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "places", "shop-1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	tags, _ := json.Marshal(art.Place{Name: "a cobbler's shop", Lights: []string{game.Day}, Approved: true})
	for name, text := range map[string]string{"place.json": string(tags), "day.webp": "x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := gallery.Stock(filepath.Dir(filepath.Dir(dir))); err != nil {
		t.Fatal(err)
	}
	log := openLog(t)
	table := ember(t, log, 1, newFake(t, nil))
	table.Gallery = gallery
	table.DrawPlace = func(context.Context, art.Scene) (string, error) { return "", nil }
	table.life, table.backdrops.asked = t.Context(), map[string]bool{}
	arrives := func(who, place string) {
		for _, e := range []game.Event{
			{Kind: game.Arrival, Actor: game.GM, Who: []string{who}, Place: place, SeenBy: []string{game.GM, who}},
			{Kind: game.Described, Actor: game.GM, Place: place, Text: "Boots.", Sort: "A cobbler's shop", SeenBy: []string{game.GM, who}},
		} {
			if _, err := table.write(e); err != nil {
				t.Fatal(err)
			}
		}
		if err := table.furnish(); err != nil {
			t.Fatal(err)
		}
	}
	arrives("verdakho", "the shop")
	if got := table.state().Scenery("the shop").Picture; got != "shop-1" || len(table.backdrops.asked) != 0 {
		t.Errorf("it's shown as %q, and %v was sent for", got, table.backdrops.asked)
	}
	arrives("ossara", "another shop")
	if got := table.state().Scenery("another shop").Picture; got != "" || !table.backdrops.asked["another shop"] {
		t.Errorf("two places look the same: %q", got)
	}
}
