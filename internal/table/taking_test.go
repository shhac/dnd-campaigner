package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

var (
	wrenID = game.CastID("Wren")
	wren   = game.Event{Kind: game.Enter, Actor: game.GM, Who: []string{wrenID}, Name: "Wren", Voice: "the boy", Place: game.OpeningPlace, SeenBy: []string{game.GM, wrenID}}
	ossara = game.Event{Kind: game.Hand, Actor: game.GM, Exchange: &game.Exchange{To: "ossara", Thing: game.Thing{Name: "brass key"}}, SeenBy: withGM([]string{"ossara"})}
)

func (t *Table) trying(id string, a takeArgs) (*turn, string) {
	now := &turn{who: id}
	a.How = "A hand goes out."
	answer, err := t.takes(now, id, a)
	if err != nil {
		return now, err.Error()
	}
	return now, answer
}

func (t *Table) handing(id string, a giveArgs) string {
	answer, err := t.give(&turn{who: id}, id, a)
	if err != nil {
		return err.Error()
	}
	return answer
}

func holder(s game.State, name string) string {
	for id := range s.Things {
		if _, has := s.Holds(id, name); has {
			return id
		}
	}
	return ""
}

func grab(who string, dc int) checkArgs {
	return checkArgs{Who: who, Skill: snatching, DC: dc, Why: "The key.", Works: "It's gone.", Fails: "A hand closes on it."}
}

// Whoever tries is told the same, so that trying says nothing of who has what.
func TestTakingFromSomebodyIsATry(t *testing.T) {
	answers := map[string]bool{}
	for _, what := range []string{"brass key", "crown of Arn", "50 silver marks"} {
		table := opened(t, ossara)
		now, answer := table.trying("drakkenne", takeArgs{What: what, From: "Ossara"})
		answers[answer] = true
		tried := find(t, table.Log, "A hand goes out.")
		if !now.tried || tried.Kind != game.Attempt || !tried.Witnessed("ossara") || holder(table.state(), "brass key") != "ossara" {
			t.Errorf("%s: %q, %+v", what, answer, tried)
		}
		if gm, seen := table.tell(game.GM, tried), table.tell("ossara", tried); !strings.Contains(gm, what) || strings.Contains(seen, "trying to take") {
			t.Errorf("%s: the GM was told %q, and Ossara %q", what, gm, seen)
		}
	}
	if len(answers) != 1 {
		t.Errorf("they could tell what she has from %v", answers)
	}
}

func TestATheftIsSettledByARoll(t *testing.T) {
	for why, c := range map[string]struct {
		what, by string
		hidden   bool
		dc       int
		has      string
		knows    bool
		says     string
	}{
		"it works":           {"the key", "drakkenne", false, 5, "drakkenne", true, "Drakkenne has it now"},
		"nobody notices":     {"the key", "drakkenne", true, 5, "drakkenne", false, "Drakkenne has it now"},
		"it doesn't":         {"the key", "drakkenne", false, 25, "ossara", false, "check fails"},
		"it isn't there":     {"the crown of Arn", "drakkenne", false, 5, "ossara", false, "If it was there to be had, use change_hands"},
		"somebody they meet": {"the key", wrenID, false, 5, wrenID, true, "has it now"},
	} {
		table := opened(t, wren, ossara)
		table.Roll = dice.Roller(func(int) int { return 10 })
		table.trying(c.by, takeArgs{What: c.what, From: "Ossara", Hidden: c.hidden})
		got, err := table.check(nil, grab(table.name(c.by), c.dc))
		if err != nil || !strings.Contains(got, c.says) || len(table.state().Pending) != 0 {
			t.Errorf("%s: the GM was told %q, %v", why, got, err)
		}
		if has := holder(table.state(), "brass key"); has != c.has {
			t.Errorf("%s: %q has it", why, has)
		}
		if _, thinks := table.known("ossara").Holds("ossara", "brass key"); thinks == c.knows {
			t.Errorf("%s: whether Ossara thinks she has it: %v", why, thinks)
		}
	}
}

func TestWhatIsHeldOutIsTheirsToTake(t *testing.T) {
	for why, c := range map[string]struct {
		to     string
		before []game.Event
		taker  string
		has    string
	}{
		"it's for them":       {"Drakkenne", nil, "drakkenne", "drakkenne"},
		"it's for anybody":    {"", nil, "lasinne", "lasinne"},
		"somebody they meet":  {"", nil, wrenID, wrenID},
		"it's for another":    {"Drakkenne", nil, "lasinne", "ossara"},
		"she has gone off":    {"Drakkenne", []game.Event{placedAt("ossara", "the well"), placedAt("drakkenne", "the well")}, "drakkenne", "ossara"},
		"that was last scene": {"Drakkenne", []game.Event{{Kind: game.Beat, Actor: game.GM, SeenBy: []string{game.GM}}}, "drakkenne", "ossara"},
	} {
		table := opened(t, wren, ossara)
		if got := table.handing("ossara", giveArgs{What: "the brass key", To: c.to, Offer: true}); !strings.HasPrefix(got, "It's there") {
			t.Fatalf("%s: %s", why, got)
		}
		if holder(table.state(), "brass key") != "ossara" {
			t.Errorf("%s: it had gone before anybody took it", why)
		}
		happen(t, table, c.before...)
		now, answer := table.trying(c.taker, takeArgs{What: "key", From: "Ossara"})
		if has := holder(table.state(), "brass key"); has != c.has || now.tried != (c.has == "ossara") {
			t.Errorf("%s: %q has it, and they were told %q", why, has, answer)
		}
		if c.has != "ossara" && len(table.state().HeldOut) != 0 {
			t.Errorf("%s: it's still held out", why)
		}
	}
}

// What was offered in words is theirs too, without a roll, as long as it was.
func TestWhatWasOfferedAloudIsTheirsToTake(t *testing.T) {
	offers := game.Event{Kind: game.Speech, Actor: "ossara", Text: "Take the brass key, and mind the stairs.", SeenBy: withGM([]string{"ossara", "drakkenne"})}
	told := game.Event{Kind: game.Narration, Actor: game.GM, Text: "The boy pushes a paper bird across the table to you. Ossara's brass key hangs at her belt.", SeenBy: withGM([]string{"ossara", "drakkenne"})}
	for why, c := range map[string]struct {
		taker, what, from, words string
		person, theirs           bool
	}{
		"she said so":             {"drakkenne", "brass key", "Ossara", "Take the brass key", false, true},
		"not in those words":      {"drakkenne", "brass key", "Ossara", "It's yours", false, false},
		"he never heard it":       {"lasinne", "brass key", "Ossara", "Take the brass key", false, false},
		"they were his own words": {"drakkenne", "brass key", "Ossara", "I'll have that", false, false},
		"nobody plays for her":    {"drakkenne", "brass key", "Ossara", "brass key hangs at her belt", false, false},
		"somebody they meet":      {"drakkenne", "paper bird", "the boy", "pushes a paper bird across", false, true},
		"she hasn't got it":       {"drakkenne", "crown of Arn", "Ossara", "Take the brass key", false, false},
		"a person says it was":    {"drakkenne", "brass key", "Ossara", "yes", true, true},
	} {
		table := opened(t, wren, ossara, offers, told, game.Event{Kind: game.Speech, Actor: "drakkenne", Text: "I'll have that.", SeenBy: withGM(four)})
		if c.person {
			seating(c.taker)(table)
		}
		now, answer := table.trying(c.taker, takeArgs{What: c.what, From: c.from, Offered: c.words})
		if got := holder(table.state(), c.what) == c.taker; got != c.theirs || now.tried {
			t.Errorf("%s: has it %v, and was told %q", why, got, answer)
		}
		if !c.theirs {
			continue
		}
		had := table.Log.Events()[len(table.Log.Events())-1]
		if gm, seen := table.tell(game.GM, had), table.tell("ossara", had); !strings.Contains(gm, "took it as offered") || strings.Contains(seen, "as offered") {
			t.Errorf("%s: the GM was told %q, and Ossara %q", why, gm, seen)
		}
		if _, again := table.trying(c.taker, takeArgs{What: c.what, From: c.from, Offered: c.words}); !c.person && !strings.Contains(again, "only the first time") {
			t.Errorf("%s: had twice: %q", why, again)
		}
	}
}

func TestWhateverIsLyingAboutCanBePickedUp(t *testing.T) {
	table := opened(t)
	table.trying("drakkenne", takeArgs{What: "a lantern"})
	if has := holder(table.state(), "lantern"); has != "drakkenne" {
		t.Errorf("%q has it", has)
	}
	taken := table.Log.Events()[len(table.Log.Events())-1]
	if told := table.tell(game.GM, taken); !strings.Contains(told, "put it right with change_hands") {
		t.Errorf("the GM was told %q", told)
	}
	if told := table.tell("ossara", taken); strings.Contains(told, "change_hands") {
		t.Errorf("Ossara was told %q", told)
	}
	for what, says := range map[string]string{"3 silver marks": "how much there is", "the lantern": "have that already"} {
		if _, got := table.trying("drakkenne", takeArgs{What: what}); !strings.Contains(got, says) {
			t.Errorf("%s: %s", what, got)
		}
	}
	happen(t, table, placedAt("ossara", "the well"))
	if _, got := table.trying("drakkenne", takeArgs{What: "a hat", From: "Ossara"}); !strings.Contains(got, "nobody called Ossara with you") {
		t.Errorf("from somebody who isn't there: %s", got)
	}
}

// Somebody the party meets has no sheet, so the GM hears of whatever turns up.
func TestSomebodyTheyMeetHandsThingsOver(t *testing.T) {
	table := opened(t, wren)
	table.handing(wrenID, giveArgs{What: "a paper bird", To: "Ossara"})
	given := table.Log.Events()[len(table.Log.Events())-1]
	if holder(table.state(), "paper bird") != "ossara" || !strings.Contains(table.tell(game.GM, given), "Nobody had written down") || strings.Contains(table.tell("ossara", given), "Wren") {
		t.Errorf("Ossara was told %q, and the GM %q", table.tell("ossara", given), table.tell(game.GM, given))
	}
	var tools []string
	for _, tool := range table.castTools(wrenID) {
		tools = append(tools, tool.Name)
	}
	if !slices.Contains(tools, "give") || !slices.Contains(tools, "take") {
		t.Errorf("they have %q", tools)
	}
}

func TestOnlyWhoIsTryingSomethingCanBeRolledFor(t *testing.T) {
	table := opened(t, wren)
	if _, err := table.check(nil, grab("Wren", 10)); err == nil || !strings.Contains(err.Error(), "isn't trying anything") {
		t.Errorf("a roll for nothing: %v", err)
	}
}

// Nobody counts what somebody the party meets has, but what they hand over is
// counted once one of the party has it.
func TestSomebodyTheyMeetPays(t *testing.T) {
	for _, offered := range []bool{false, true} {
		table := opened(t, wren)
		c, _ := table.Campaign.Character("ossara")
		sum, _ := table.Campaign.Money.Read("3 silver marks")
		had := c.Purse(table.state())[sum.Coin]
		now := &turn{who: wrenID}
		pays := giveArgs{What: "3 silver marks", To: "Ossara", Offer: offered}
		if offered {
			pays.To = "" // for whoever wants it
		}
		if _, err := table.give(now, wrenID, pays); err == nil || !strings.Contains(err.Error(), "do it again") {
			t.Errorf("they weren't asked: %v", err)
		}
		if _, err := table.give(now, wrenID, pays); err != nil {
			t.Fatal(err)
		}
		if offered {
			if got := c.Purse(table.state())[sum.Coin]; got != had {
				t.Errorf("she had %d before she took it", got-had)
			}
			table.trying("ossara", takeArgs{What: "3 silver marks", From: "the boy"})
		}
		if got := c.Purse(table.state())[sum.Coin]; got != had+3 {
			t.Errorf("offered %v: she has %d more", offered, got-had)
		}
	}
}

func TestMoneyLeftForThemIsPickedUpAtOnce(t *testing.T) {
	says := func(kind game.Kind, actor, text string) game.Event {
		return game.Event{Kind: kind, Actor: actor, Text: text, SeenBy: withGM([]string{"ossara", "drakkenne"})}
	}
	picked := func(by string) game.Event {
		return game.Event{Kind: game.Hand, Actor: by, Exchange: &game.Exchange{To: by, Coin: "silver mark", Thing: game.Thing{Name: "12 silver marks"}}, SeenBy: withGM([]string{"ossara", "drakkenne"})}
	}
	lies := says(game.Narration, game.GM, "Twelve silver marks lie on the step.")
	for why, c := range map[string]struct {
		before []game.Event
		what   string
		gets   int
		says   string
	}{
		"they were told how much":        {[]game.Event{lies}, "twelve silver marks", 12, "Ossara has"},
		"they say which":                 {[]game.Event{lies}, "the twelve silver marks on the step", 12, "Ossara has"},
		"they take some of it":           {[]game.Event{lies}, "5 silver marks", 5, "Ossara has"},
		"somebody offered it aloud":      {[]game.Event{says(game.Speech, "drakkenne", "There's twelve silver marks. It's yours.")}, "12 silver marks", 12, "Ossara has"},
		"there was so much for each":     {[]game.Event{says(game.Narration, game.GM, "There are twelve silver marks each."), picked("drakkenne")}, "12 silver marks", 12, "Ossara has"},
		"somebody else has had it":       {[]game.Event{lies, picked("drakkenne")}, "12 silver marks", 0, "Nobody has said"},
		"they take more":                 {[]game.Event{lies}, "13 silver marks", 0, "Nobody has said"},
		"nobody has mentioned any":       {nil, "12 silver marks", 0, "Nobody has said"},
		"only they have":                 {[]game.Event{says(game.Speech, "ossara", "Twelve silver marks!")}, "12 silver marks", 0, "Nobody has said"},
		"they never heard of it":         {[]game.Event{{Kind: game.Narration, Actor: game.GM, Text: "Twelve silver marks.", SeenBy: withGM([]string{"lasinne"})}}, "12 silver marks", 0, "Nobody has said"},
		"they've had what there was":     {[]game.Event{lies, picked("ossara")}, "12 silver marks", 0, "Nobody has said"},
		"whoever left it has gone since": {[]game.Event{lies}, "12 silver marks", 0, "leave out from"},
	} {
		table := opened(t, c.before...)
		character, _ := table.Campaign.Character("ossara")
		had := character.Purse(table.state())["silver mark"]
		from := ""
		if strings.HasPrefix(why, "whoever left it") {
			from = "Lasinne"
			happen(t, table, placedAt("lasinne", "the well"))
		}
		_, answer := table.trying("ossara", takeArgs{What: c.what, From: from})
		if got := character.Purse(table.state())["silver mark"] - had; got != c.gets || !strings.Contains(answer, c.says) {
			t.Errorf("%s: she got %d and heard %q", why, got, answer)
		}
	}
}
