package table

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

var marker = regexp.MustCompile(`<<([^<>]+)>>`)

// planted copies a real campaign with a marker naming each file inside it.
func planted(t *testing.T) string {
	t.Helper()
	from, to := "../../campaigns/the-ember-tithe", filepath.Join(t.TempDir(), "the-ember-tithe")
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(to, func(p string, d os.DirEntry, err error) error {
		if err != nil || filepath.Ext(p) != ".md" {
			return err
		}
		rel, _ := filepath.Rel(to, p)
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = fmt.Fprintf(f, "\n<<file:%s>>\n", filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return to
}

// mayRead is the rule in campaigns/README.md, written out again on its own so
// that a mistake in the campaign package can't excuse itself here. In this game
// the starting four meet, and Tsveri arrives where only Verdakho is.
func mayRead(who, file string) bool {
	parts := strings.Split(file, "/")
	switch {
	case strings.Contains(file, "act-2.md"), strings.Contains(file, "act-3.md"):
		return false
	case who == game.GM:
		return true
	case parts[0] == "common":
		return true
	case parts[0] != "party":
		return false
	case parts[2] == "sheet.md":
		return parts[1] == strings.ToLower(who)
	case parts[2] == "appearance.md":
		starters := []string{"verdakho", "drakkenne", "lasinne", "ossara"}
		self := strings.ToLower(who)
		if slices.Contains(starters, parts[1]) && slices.Contains(starters, self) {
			return true
		}
		return slices.Contains([]string{"tsveri", "verdakho"}, parts[1]) && slices.Contains([]string{"tsveri", "verdakho"}, self)
	}
	return false
}

// mayKnow says who may learn of something done with a tool. The marker lists
// them by initial, G being the Game Master, since a full name would sound like
// someone being spoken to.
func mayKnow(who, mark string) bool {
	_, initials, _ := strings.Cut(mark, "=")
	return strings.Contains(initials, initial(who))
}

func initial(who string) string { return strings.ToUpper(who[:1]) }

func allowed(who, mark string) bool {
	if file, ok := strings.CutPrefix(mark, "file:"); ok {
		return mayRead(who, file)
	}
	return mayKnow(who, mark)
}

// whispered is who hears something said quietly to Lasinne by someone in this
// company.
func whispered(company, me string) string {
	heard := "G" + me
	if strings.Contains(company, "L") && me != "L" {
		heard = "GL" + me
	}
	return heard
}

func TestNobodyIsGivenWhatTheirCharacterDoesNotKnow(t *testing.T) {
	const everyone, below = "GVDLO", "GDLO"
	split, above, all := false, "GV", []string{"everyone"}
	fake := newFake(t, nil)
	fake.play = func(who string, turn int, told string, use call) error {
		say := func(label, to string) string { return fmt.Sprintf("<<%s%d=%s>>", label, turn, to) }
		if strings.Contains(told, "The session is over") {
			if who == game.GM {
				use("narrate", m{"text": say("late", ""), "to": all})
				use("note", m{"text": say("note", "G")})
				return nil
			}
			use("say", m{"text": say("late", "")})
			use("journal", m{"text": say("journal", initial(who))})
			return nil
		}
		if who != game.GM {
			me, company := initial(who), below
			switch {
			case !split:
				company = everyone
			case who == "Verdakho", who == "Tsveri":
				company = above
			}
			use("journal", m{"text": say(me+"-journal", me)})
			use("say", m{"text": say(me+"-aloud", company)})
			use("say", m{"text": say(me+"-whisper", whispered(company, me)), "to": []string{"Lasinne", "Takkele <<name-tried=G" + me + ">>"}})
			use("act", m{"text": say(me+"-act", company)})
			use("act", m{"text": say(me+"-hidden", "G"+me), "hidden": true})
			use("act", m{"text": say(me+"-misplaced", ""), "to": []string{"Lasinne"}})
			use("torn", m{"over": "Going along with a plan"})
			use("try", m{"skill": "stealth", "doing": say(me+"-try", "G"+me), "hidden": true})
			return nil
		}
		for _, name := range []string{"Verdakho", "Drakkenne", "Lasinne", "Ossara", "Tsveri"} {
			use("check", m{"who": name, "skill": "stealth", "dc": 12, "why": say("why-"+initial(name), "G")})
		}
		use("note", m{"text": say("gm-note", "G")})
		use("read", m{"file": "ayantu.md"})
		use("read", m{"file": "story-arcs/act-2.md"})
		switch turn {
		case 1:
			use("narrate", m{"text": say("opening", everyone), "to": all})
			use("narrate", m{"text": say("noticed", "GO"), "to": []string{"Ossara"}})
			use("narrate", m{"text": say("unaddressed", "")})
			use("speak_as", m{"as": "Currodze", "text": say("npc", everyone), "to": all})
			use("hand_over", m{"turns": []m{
				{"who": "Verdakho", "prompt": say("ask-v", "GV"), "decision": true},
				{"who": "Drakkenne", "prompt": say("ask-d", "GD"), "decision": false},
				{"who": "Lasinne", "prompt": say("ask-l", "GL"), "decision": false},
				{"who": "Ossara", "prompt": say("ask-o", "GO"), "decision": true},
			}})
		case 2:
			use("move", m{"who": []string{"Verdakho"}, "place": "<<tower=GVT>>"})
			split = true
			use("narrate", m{"text": say("nowhere", ""), "to": all})
			use("narrate", m{"text": say("above", above), "to": []string{"Verdakho"}})
			use("roll", m{"dice": "1d6", "for": say("damage", "GV"), "seen_by": []string{"Verdakho"}})
			use("end_beat", m{"summary": say("summary", "G")})
			use("hand_over", handTo("Verdakho", "Drakkenne", "Lasinne", "Ossara"))
		case 3:
			use("arrive", m{"who": "Tsveri", "place": "<<TOWER=GVT>>"})
			above = "GVT"
			use("hand_over", handTo("Verdakho", "Tsveri", "Drakkenne"))
		default:
			use("end_beat", m{"summary": say("summary", "G")})
			use("hand_over", handTo("Lasinne"))
		}
		return nil
	}

	campaign := load(t, planted(t))
	log := openLog(t)
	for range 2 { // the second session starts from the log alone
		table := New(Config{Campaign: campaign, Log: log, Opener: fake, Roll: dice.Fair, TurnLimit: time.Minute,
			Settings: game.Settings{Beats: 2, Act: 1}})
		if err := table.Play(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	seen := map[string]bool{}
	for who, given := range fake.given {
		for _, found := range marker.FindAllStringSubmatch(given.String(), -1) {
			seen[who+" "+found[1]] = true
			if !allowed(who, found[1]) {
				t.Errorf("%s was given %s", who, found[1])
			}
		}
	}
	// A test that withheld everything would pass the check above.
	for _, want := range []string{
		"Ossara file:party/ossara/sheet.md", "Ossara file:common/world.md", "Ossara file:party/lasinne/appearance.md",
		"Tsveri file:party/verdakho/appearance.md", "Verdakho file:party/tsveri/appearance.md",
		"gm file:party/tsveri/gm.md", "gm file:gm/npcs/ayantu.md", "gm file:gm/story-arcs/act-1.md",
		"Ossara noticed1=GO", "Lasinne O-whisper1=GLO", "Verdakho V-journal1=V",
		"gm V-hidden1=GV", "Drakkenne O-aloud1=" + everyone, "Verdakho T-aloud1=GVT",
	} {
		if !seen[want] {
			t.Errorf("never happened: %s", want)
		}
	}
	for who, given := range fake.given {
		if who != game.GM && strings.Contains(given.String(), " DC ") {
			t.Errorf("%s was told a DC", who)
		}
	}
	if strings.Contains(fake.given[game.GM].String(), "you rolled") {
		t.Error("the GM learnt of a private roll")
	}
}
