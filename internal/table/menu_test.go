package table

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// shelved is a menu with one campaign on it, where nothing can be played.
type shelved struct {
	web.Menu
	web.Shelf
}

func (s shelved) Shelves() ([]web.Shelf, error) { return []web.Shelf{s.Shelf}, nil }

// A saved game says where somebody left it, however far they had got and whoever's
// eyes they had, and nothing that they hadn't seen.
func TestASavedGameSaysOnlyWhatWasSeenBeforeLeaving(t *testing.T) {
	shown, _ := plantedGame(t)
	events := shown.Events()
	shelf := web.Shelf{Campaign: shown.Campaign, Theme: shown.Theme, Gallery: shown.Gallery}
	left := map[string]game.Bookmark{}
	for _, id := range shown.Campaign.Starting {
		for read := 0; read <= len(events); read += 5 {
			b := game.Bookmark{Read: read, As: id}
			name := fmt.Sprintf("%s-%d", id, read)
			left[name] = b
			shelf.Games = append(shelf.Games, web.Saved{Game: game.Game{ID: name, Campaign: shown.Campaign.ID}, Events: events, Left: &b})
		}
	}
	shelf.Games = append(shelf.Games, web.Saved{Game: game.Game{ID: "unread"}, Events: events})
	site, err := web.Open(shelved{Shelf: shelf})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(site.Close)
	var menu struct {
		Shelves []struct {
			Games []struct {
				ID, Place, Hour, Said string
				Drawn                 bool
				Ends                  []struct{ Place, Hour string }
			}
		}
	}
	if err := json.Unmarshal([]byte(fetch(t, site.URL()+"menu")), &menu); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, card := range menu.Shelves[0].Games {
		given, _ := json.Marshal(card)
		if card.ID == "unread" {
			if card.Place+card.Hour+card.Said != "" || card.Drawn {
				t.Errorf("nobody has read this game, and its card says %s", given)
			}
			continue
		}
		b := left[card.ID]
		who, _ := shown.Campaign.Character(b.As)
		name, _, _ := strings.Cut(who.Name, " ")
		var read strings.Builder
		for _, e := range events[:b.Read] {
			read.WriteString(e.Text)
		}
		says := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(given))
		for _, found := range marker.FindAllStringSubmatch(card.Said, -1) {
			if !strings.Contains(read.String(), found[1]) {
				t.Errorf("%s hadn't got to %s when they left at %d", name, found[1], b.Read)
			}
		}
		if card.Drawn {
			says += fetch(t, site.URL()+"menu/picture/place/"+card.ID)
		}
		for _, found := range marker.FindAllStringSubmatch(says, -1) {
			seen[name+" "+found[1]] = true
			if !allowed(name, found[1]) {
				t.Errorf("%s's saved game at %d has %s", name, b.Read, found[1])
			}
		}
	}
	for _, want := range []string{"Ossara planted-square-day=" + everyoneHere, "Verdakho planted-belfry-night=GVTM"} {
		if !seen[want] {
			t.Errorf("never shown: %s", want)
		}
	}
	if len(seen) < 6 {
		t.Errorf("the cards said too little to go by: %v", seen)
	}
}
