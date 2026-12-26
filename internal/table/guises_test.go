package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

const seller = "the flower seller"

// disguised is a game in which Lasinne saw Ossara dress up as somebody else in the yard,
// and Ossara has come back to the square, where Drakkenne and Verdakho are. Drakkenne
// knew her, had a note on her and had her promise.
func disguised(t *testing.T) *Table {
	t.Helper()
	table := opened(t,
		game.Event{Kind: game.Speech, Actor: "ossara", Text: "I'll bring the lamp back.", SeenBy: withGM([]string{"ossara", "drakkenne"})},
		regard("drakkenne", "ossara", "She owes me a lamp."),
	)
	happen(t, table,
		game.Event{Kind: game.Promised, Actor: game.GM, Who: []string{"ossara"}, To: []string{"drakkenne"}, Text: "bring the lamp back", Of: 1, SeenBy: withGM([]string{"ossara", "drakkenne"})},
		game.Event{Kind: game.Move, Actor: game.GM, Who: []string{"ossara", "lasinne"}, Place: "the yard", Text: "Off they go.", SeenBy: withGM([]string{"ossara", "lasinne"})},
		game.Event{Kind: game.Passing, Actor: game.GM, Who: []string{"ossara"}, Closed: true, SeenBy: withGM([]string{"drakkenne", "verdakho"})},
	)
	table.turn = &turn{who: "ossara"}
	if _, err := table.wear(table.turn, "ossara", wearArgs{Into: "a shawl and a tray of violets", As: seller}); err != nil {
		t.Fatal(err)
	}
	if _, err := table.leg(table.turn, "ossara", goArgs{How: "Ossara shuffles in with her tray."}, game.OpeningPlace); err != nil {
		t.Fatal(err)
	}
	table.turn = &turn{who: "ossara"}
	return table
}

// awayAndBack is somebody taking a turn round the lane, and seeing who's there afresh.
func awayAndBack(who string) []game.Event {
	return []game.Event{
		{Kind: game.Move, Actor: game.GM, Who: []string{who}, Place: "the lane", Text: "Out for air.", SeenBy: withGM([]string{who})},
		{Kind: game.Move, Actor: game.GM, Who: []string{who}, Place: game.OpeningPlace, Text: "And back.", SeenBy: withGM([]string{who})},
		{Kind: game.Narration, Actor: game.GM, Text: "Nothing has changed.", SeenBy: withGM([]string{who, "ossara", "verdakho"})},
	}
}

// sinceDisguise is everything somebody has been told since the disguise went on, and what
// their turn starts with.
func sinceDisguise(table *Table, id string) string {
	at := slices.IndexFunc(table.Log.Events(), func(e game.Event) bool { return e.Guise != nil })
	asks, _ := table.asks(id)
	return table.news(id, at) + "\n" + asks + "\n" + strings.Join(table.namesTo(id, table.company(id)), ", ")
}

func TestADisguiseHoldsForWhoeverDoesntKnow(t *testing.T) {
	table := disguised(t)
	do := func(kind string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	_, err := table.act(table.turn, "ossara", actArgs{Text: "Ossara holds out a bunch, and Ossara's hand is steady."})
	do("act", err)
	_, err = table.say(table.turn, "ossara", sayArgs{Text: "Violets, love?"})
	do("say", err)
	_, err = table.write(game.Event{Kind: game.Hurt, Actor: "drakkenne", Text: "Ossara's care", Points: &game.Points{Left: 5, Of: 9}, SeenBy: withGM([]string{"ossara", "drakkenne"})})
	do("hurt", err)
	if told := table.tell("drakkenne", find(t, table.Log, "holds out a bunch")); campaign.Named(told, "Ossara") {
		t.Errorf("straight from the log, Drakkenne was told %q", told)
	}
	told := sinceDisguise(table, "drakkenne")
	for _, line := range strings.Split(told, "\n") {
		if campaign.Named(line, "Ossara") && !strings.Contains(line, "lamp") { // the one she knew is somewhere else
			t.Errorf("Drakkenne was told %q", line)
		}
	}
	if !strings.Contains(told, seller) || strings.Contains(told, "You promised "+seller) || strings.Contains(told, seller+" promised") {
		t.Errorf("Drakkenne was told %q", told)
	}
	if told := table.news(game.GM, 0); !strings.Contains(told, "Ossara") || strings.Contains(told, "[Here is") {
		t.Errorf("the Game Master was told %q", told)
	}
	if brief := strings.Join(table.guised(table.state()), " "); !strings.Contains(brief, "Only Lasinne would know better") {
		t.Errorf("the Game Master is reminded %q", brief)
	}
	if own := table.clothes("ossara"); !strings.Contains(own, seller) || strings.Contains(own, "Lasinne") {
		t.Errorf("Ossara is reminded %q", own)
	}
}

func TestNobodyReachesADisguisedFriendByTheirRealName(t *testing.T) {
	table := disguised(t)
	table.turn = &turn{who: "drakkenne"}
	if heard := table.hears("drakkenne", []string{"Ossara"}); slices.Contains(heard, "ossara") {
		t.Errorf("she was heard by %v", heard)
	}
	if heard := table.hears("drakkenne", []string{seller}); !slices.Contains(heard, "ossara") {
		t.Errorf("and by %v", heard)
	}
	if _, _, err := table.invited("drakkenne", []string{"Ossara"}); err == nil {
		t.Error("Ossara could be asked along")
	}
	if asked, _, err := table.invited("drakkenne", []string{seller}); err != nil || !slices.Equal(asked, []string{"ossara"}) {
		t.Errorf("the seller couldn't be: %v, %v", asked, err)
	}
	if err := table.tellAbsent(table.turn, "drakkenne", sayArgs{Text: "Ossara, are you there?"}); err == nil {
		t.Error("nothing said that Ossara isn't there")
	}
	notes, _, err := table.regards("drakkenne", []regardArgs{{Who: seller, Note: "Sharp eyes."}, {Who: "Ossara", Note: "Where is she?"}})
	if err != nil || notes[0].Who[0] != "guise/"+seller || notes[1].Who[0] != "ossara" {
		t.Errorf("the notes went to %+v, %v", notes, err)
	}
	happen(t, table, awayAndBack("drakkenne")...)
	if with := table.company("drakkenne"); slices.Contains(with, "ossara") || !slices.Contains(with, "guise/"+seller) {
		t.Errorf("after a walk, Drakkenne thinks she's with %v", with)
	}
	if now := table.calling("lasinne")("ossara"); now != "Ossara" {
		t.Errorf("Lasinne calls her %q", now)
	}
}

func TestADisguiseEndsForWhoeverIsToldOrSees(t *testing.T) {
	table := disguised(t)
	if _, err := table.say(table.turn, "ossara", sayArgs{Text: "It's Ossara.", To: []string{"Drakkenne"}}); err == nil || !strings.Contains(err.Error(), "its_me") {
		t.Errorf("she wasn't asked whether she meant it: %v", err)
	}
	if _, err := table.say(table.turn, "ossara", sayArgs{Text: "It's Ossara.", To: []string{"Drakkenne"}, ItsMe: true}); err != nil {
		t.Fatal(err)
	}
	if with := table.company("drakkenne"); !slices.Contains(with, "ossara") || slices.Contains(with, "guise/"+seller) {
		t.Errorf("Drakkenne thinks she's with %v", with)
	}
	if with := table.company("verdakho"); slices.Contains(with, "ossara") || !slices.Contains(with, "guise/"+seller) {
		t.Errorf("Verdakho thinks he's with %v", with)
	}
	gm := &turn{who: game.GM}
	for name, all := range map[string][]passage{"Verdakho": {{text: "Ossara turns her head.", to: []string{game.GM, "verdakho"}}}, "": {{text: "Ossara turns her head.", to: []string{game.GM, "drakkenne"}}}} {
		if err := table.unmasking(gm, all); (err != nil) != (name != "") {
			t.Errorf("telling %v, the Game Master was stopped by %v", all[0].to, err)
		}
	}
	if _, err := table.wear(table.turn, "ossara", wearArgs{Into: "her own coat"}); err == nil {
		t.Error("nobody asked whether the disguise is off")
	}
	if _, err := table.wear(table.turn, "ossara", wearArgs{Into: "her own coat"}); err != nil {
		t.Fatal(err)
	}
	if told := table.news("verdakho", len(table.Log.Events())-1); !strings.Contains(told, "it's Ossara") {
		t.Errorf("Verdakho saw it come off, and was told %q", told)
	}
	if with := table.company("verdakho"); !slices.Contains(with, "ossara") || slices.Contains(with, "guise/"+seller) {
		t.Errorf("and thinks he's with %v", with)
	}
}

func TestThePageKeepsADisguiseToo(t *testing.T) {
	table := disguised(t)
	happen(t, table,
		game.Event{Kind: game.Action, Actor: "ossara", Text: "Ossara holds out a bunch.", SeenBy: withGM([]string{"ossara", "drakkenne", "verdakho"})},
		game.Event{Kind: game.Hurt, Actor: "ossara", Text: "a thorn", Points: &game.Points{Change: -1, Left: 8, Of: 9}, SeenBy: withGM([]string{"ossara", "drakkenne", "verdakho"})},
		game.Event{Kind: game.Speech, Actor: "drakkenne", Text: "How much?", To: []string{seller}, SeenBy: withGM([]string{"ossara", "drakkenne"})},
	)
	happen(t, table, awayAndBack("drakkenne")...)
	page := serve(t, web.Config{Campaign: table.Campaign, Theme: theme(t), Events: table.Log.Events})
	eyes := map[string]string{}
	_, all := look(t, page.URL()+"events")
	for _, e := range all.Live.Eyes {
		eyes[e.Name] = e.ID
	}
	since := func(who string) []pageLine {
		_, shown := look(t, page.URL()+"events?as="+eyes[who])
		at := slices.IndexFunc(shown.Lines, func(l pageLine) bool {
			return slices.ContainsFunc(l.Met, func(p struct{ ID, Name, Look string }) bool { return p.Name == seller })
		})
		if at < 0 {
			return nil
		}
		return shown.Lines[at:]
	}
	for _, who := range []string{"Drakkenne", "Verdakho"} {
		lines := since(who)
		if len(lines) == 0 {
			t.Fatalf("%s's page never met the seller", who)
		}
		for _, l := range lines {
			words := l.FromName + " " + l.How
			for _, s := range l.Text {
				words += s.T
			}
			if campaign.Named(words, "Ossara") || l.From == eyes["Ossara"] || (l.Stage != nil && slices.Contains(l.Stage.People, eyes["Ossara"])) || slices.Contains(l.Aimed, eyes["Ossara"]) {
				t.Errorf("%s's page has %+v", who, l)
			}
		}
	}
	if lines := since("Ossara"); lines != nil {
		t.Errorf("Ossara met herself: %+v", lines)
	}
	if lines := since(""); lines != nil {
		t.Errorf("whoever watches everybody was fooled: %+v", lines)
	}
	if given, _ := look(t, page.URL()+"events?as="+eyes["Ossara"]); !strings.Contains(given, `"guise":"`+seller) {
		t.Error("Ossara's own card doesn't say who she passes for")
	}
	if given, _ := look(t, page.URL()+"events?as="+eyes["Verdakho"]); strings.Contains(given, `"guise"`) {
		t.Error("Verdakho's page says that somebody is in disguise")
	}

	if _, err := table.say(table.turn, "ossara", sayArgs{Text: "It's Ossara.", To: []string{"Verdakho"}, ItsMe: true}); err != nil {
		t.Fatal(err)
	}
	for who, knows := range map[string]bool{"Verdakho": true, "Drakkenne": false} {
		lines := since(who)
		var here []string
		for _, l := range lines {
			if l.Stage != nil {
				here = l.Stage.People
			}
		}
		if slices.Contains(here, eyes["Ossara"]) != knows {
			t.Errorf("%s's page has %v there", who, here)
		}
	}
}

func TestADisguiseHidesEveryPartOfAName(t *testing.T) {
	table := &Table{Config: Config{Campaign: load(t, "../../campaigns/the-gilded-accord")}}
	for _, c := range table.Campaign.Party {
		names := table.goesBy(c.ID)
		if got := game.Renamed(c.FullName+" bows, and "+c.Name+" smiles.", names, seller); got != "The flower seller bows, and the flower seller smiles." {
			t.Errorf("%s: %q, with %q", c.FullName, got, names)
		}
	}
}
