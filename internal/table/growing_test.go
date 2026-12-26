package table

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/overhear"
	"github.com/shhac/dnd-campaigner/internal/web"
)

// earning is a quiet day after which the GM says that they came through something.
func earning(answers *[]string) script {
	return func(who string, turn int, told string, use call) error {
		switch {
		case strings.Contains(told, "You're going up to level"):
			use("grow", m{"way": "More strength", "why": "I had to."})
		case strings.Contains(told, "The session is over") && who == game.GM:
			*answers = append(*answers, use("milestone", m{"came_through": "You got through the rain."}))
			use("note", m{"text": "All is well."})
		case strings.Contains(told, "The session is over"):
			use("journal", m{"text": "A day.", "learnt": "Rain stops."})
		default:
			return quietDay(who, turn, told, use)
		}
		return nil
	}
}

func grewIn(log *game.Log) (all []game.Event) {
	for _, e := range log.Events() {
		if e.Kind == game.Grew {
			all = append(all, e)
		}
	}
	return all
}

func TestThePartyGoesUpALevelEveryOtherSessionAtMost(t *testing.T) {
	log := openLog(t)
	var answers []string
	var given []string
	for range 4 {
		fake := newFake(t, earning(&answers))
		play(t, ember(t, log, 1, fake))
		given = append(given, fake.given["Ossara"].String())
	}
	for i, says := range []string{"too soon", "go up a level", "too soon", "go up a level"} {
		if !strings.Contains(answers[i], says) {
			t.Errorf("after session %d the GM was told %q", i+1, answers[i])
		}
	}
	s := game.Replay(log.Events())
	for id, levels := range s.Grown {
		if len(levels) != 2 || levels[1].Level != levels[0].Level+1 {
			t.Errorf("%s: %+v", id, levels)
		}
	}
	if len(s.Grown) != 4 {
		t.Errorf("%d of them went up", len(s.Grown))
	}
	was, _ := straightIn(t).Character("ossara")
	level := func(up int) string { return fmt.Sprintf("| **Level** | %d |", was.Level()+up) }
	for i, up := range []int{0, 0, 1, 1} {
		if !strings.Contains(given[i], level(up)) || strings.Contains(given[i], level(up+1)) {
			t.Errorf("in session %d Ossara's sheet doesn't say %q", i+1, level(up))
		}
	}
	if !strings.Contains(given[1], "What you've learnt, as you see it: Rain stops.") {
		t.Error("Ossara isn't reminded of what she learnt")
	}
}

func TestNobodyHasToStayWhileASessionIsClosed(t *testing.T) {
	log := openLog(t)
	var answers []string
	for range 2 {
		table := ember(t, log, 1, newFake(t, earning(&answers)))
		table.Hold = func(context.Context) error {
			if last := log.Events()[len(log.Events())-1]; slices.ContainsFunc([]game.Kind{game.Note, game.Journal, game.Offered, game.Grew}, func(k game.Kind) bool { return last.Kind == k }) {
				t.Errorf("a reader is waited for after a %s", last.Kind)
			}
			return nil
		}
		play(t, table)
	}
	if len(grewIn(log)) != 4 {
		t.Error("they didn't all go up")
	}
}

func TestALevelIsNeverLost(t *testing.T) {
	for name, tutor := range map[string]func(context.Context, campaign.Character, game.Growth) ([]game.Way, error){
		"the tutor fails": func(context.Context, campaign.Character, game.Growth) ([]game.Way, error) {
			return nil, errors.New("no")
		},
		"nobody chooses": func(_ context.Context, _ campaign.Character, next game.Growth) ([]game.Way, error) {
			return []game.Way{{Name: "One", Growth: next}, {Name: "Two", Growth: next}}, nil
		},
	} {
		log := openLog(t)
		var answers []string
		for range 2 {
			table := ember(t, log, 1, newFake(t, earning(&answers)))
			table.Tutor = tutor
			play(t, table)
		}
		if all := grewIn(log); len(all) != 4 || name == "nobody chooses" && all[0].Name != "One" {
			t.Errorf("when %s: %+v", name, all)
		}
	}
}

func TestWhatThePartyCameThroughIsReadBeforeItIsTold(t *testing.T) {
	log := openLog(t)
	var answers []string
	play(t, ember(t, log, 1, newFake(t, earning(&answers))))
	table := ember(t, log, 1, newFake(t, func(who string, turn int, told string, use call) error {
		if who == game.GM && strings.Contains(told, "The session is over") {
			use("milestone", m{"came_through": "You got away from the duke's spy."})
			use("milestone", m{"came_through": "You got away."})
			use("note", m{"text": "All is well."})
			return nil
		}
		if who == game.GM && turn == 1 { // so that somebody has missed something
			use("narrate", m{"text": "A spy winks.", "to": []string{"Lasinne"}})
		}
		return quietDay(who, turn, told, use)
	}))
	table.Overhear = func(_ context.Context, _ []string, _, passage string) (overhear.Slip, bool) {
		return overhear.Slip{Who: "Ossara", Words: "the duke's spy"}, strings.Contains(passage, "duke")
	}
	play(t, table)
	i := slices.IndexFunc(log.Events(), func(e game.Event) bool { return e.Kind == game.Reached })
	if i < 0 || log.Events()[i].Text != "You got away." {
		t.Errorf("event %d", i)
	}
}

// Somebody playing chooses on their page, which nobody else's page says a word of.
func TestAPersonChoosesHowTheyGrow(t *testing.T) {
	log := openLog(t)
	var answers []string
	play(t, ember(t, log, 1, newFake(t, earning(&answers))))
	page := serve(t, web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events})
	table := ember(t, log, 1, newFake(t, earning(&answers)))
	table.Tutor = marked
	_, watching := look(t, page.URL()+"events")
	ids := map[string]string{}
	for _, eyes := range watching.Live.Eyes {
		ids[eyes.Name] = eyes.ID
	}
	page.Seat(table)
	_, ossara := look(t, page.URL()+"events?as="+ids["Ossara"])
	tell(t, page, "seat", fmt.Sprintf(`{"page":%q,"who":%q,"do":"sit"}`, ossara.Page, ids["Ossara"]))
	var offered, others string
	table.Asking = func(who string, only game.Kind) {
		page.Asking(who, only)
		if who == "" {
			return
		}
		go func() {
			sent, now := look(t, page.URL()+"events?as="+ids["Ossara"])
			move := func(tool, with string) int {
				return tell(t, page, "move", fmt.Sprintf(`{"page":%q,"tool":%q,"with":%s}`, now.Page, tool, with))
			}
			if only != game.Offered {
				if move("grow", `{"way":"<<way-O=O>>"}`) != 409 {
					t.Error("she could choose before there was anything to")
				}
				move("pass", `{}`)
				return
			}
			offered = sent
			others, _ = look(t, page.URL()+"events?as="+ids["Lasinne"])
			whole, _ := look(t, page.URL()+"events")
			others += whole
			if move("journal", `{"text":"Something else."}`) != 409 || move("grow", `{"way":"Flying"}`) != 409 {
				t.Error("something that wasn't on offer was allowed")
			}
			if code := move("grow", `{"way":"<<way-O=O>>"}`); code != 200 {
				t.Errorf("choosing: %d", code)
			}
			move("pass", `{}`)
		}()
	}
	play(t, table)
	var sent struct {
		Live struct{ Offer web.Offer }
	}
	if err := json.Unmarshal([]byte(offered), &sent); err != nil {
		t.Fatal(err)
	}
	if o := sent.Live.Offer; len(o.Ways) != 2 || o.Ways[1].Name != "<<way-O=O>>" || len(o.All.Gains) != 1 || o.All.Changes[0].What != "Hit points" {
		t.Errorf("offered %+v", o)
	}
	for _, found := range marker.FindAllStringSubmatch(others, -1) {
		if found[1] != "" {
			t.Errorf("somebody else's page has %s", found[1])
		}
	}
	for _, e := range log.Events() {
		mine := e.Kind == game.Grew || e.Kind == game.Offered
		if mine && !slices.Equal(e.SeenBy, []string{e.Actor}) || e.Kind == game.Grew && e.Actor == "ossara" && e.Name != "<<way-O=O>>" {
			t.Errorf("%+v", e)
		}
	}
	after, _ := look(t, page.URL()+"events?as="+ids["Ossara"])
	if !strings.Contains(after, "It helps.") || strings.Contains(after, `"offer"`) {
		t.Error("her page doesn't say what she became")
	}
}
