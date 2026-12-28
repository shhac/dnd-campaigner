package table

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/explain"
	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/remember"
	"github.com/shhac/dnd-campaigner/internal/web"
)

var marker = regexp.MustCompile(`<<([^<>]+)>>`)

// plantedFiles copies a real campaign with a marker naming each file inside it.
func plantedFiles(t *testing.T, id string) string {
	t.Helper()
	from, to := "../../campaigns/"+id, filepath.Join(t.TempDir(), id)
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

// planted is the campaign most of these tests play, with places and clothes that
// only some may know of.
func planted(t *testing.T) string {
	t.Helper()
	to := plantedFiles(t, "the-ember-tithe")
	leaveOutPrologue(t, to)
	lights := map[string]string{"planted-square": `"day", "night"`, "planted-belfry": `"day", "night"`, "planted-attic": `"day"`}
	for id, who := range map[string]string{"planted-square": everyoneHere, "planted-belfry": "GVTM", "planted-attic": "G"} {
		dir := filepath.Join(to, "art", "places", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		tags := fmt.Sprintf(`{"name": %q, "lights": [%s], "approved": true}`, id, lights[id])
		for name, text := range map[string]string{"place.json": tags, "day.webp": "<<" + id + "-day=" + who + ">>", "night.webp": "<<" + id + "-night=" + who + ">>"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	plantOutfit(t, to, "party/verdakho", "garb-secret", "GVTM") // put on in the tower
	plantOutfit(t, to, "party/verdakho", "garb-open", everyoneHere)
	return to
}

// leaveOutPrologue makes a copied campaign start at its opening.
func leaveOutPrologue(t *testing.T, dir string) {
	t.Helper()
	for _, name := range []string{"gm/prologue.md", "party/verdakho/prologue.md", "party/verdakho/before.md"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(dir, "campaign.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	delete(settings, "prologue")
	rest, _ := json.Marshal(settings)
	if err := os.WriteFile(file, rest, 0o600); err != nil {
		t.Fatal(err)
	}
}

// plantOutfit draws someone in clothes that say who may know of them.
func plantOutfit(t *testing.T, dir, who, look, to string) {
	t.Helper()
	at := filepath.Join(dir, "art", who, look)
	if err := os.MkdirAll(at, 0o700); err != nil {
		t.Fatal(err)
	}
	mark := "<<" + look + "=" + to + ">>"
	tags := fmt.Sprintf(`{"who": %q, "look": %q, "mood": "neutral", "for": "for a test", "shows": {"clothes": %q}, "approved": true}`, path.Base(who), look, mark)
	for name, text := range map[string]string{"neutral.json": tags, "neutral.webp": mark} {
		if err := os.WriteFile(filepath.Join(at, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// mayRead is the rule in campaigns/README.md, written out again on its own so
// that a mistake in the campaign package can't excuse itself here. In this game
// the starting four meet, and Tsveri arrives where only Verdakho is. Currodze is
// with the four, and Mardvex, who has no page, is where Verdakho goes.
func mayRead(who, file string) bool {
	parts := strings.Split(file, "/")
	starters := []string{"verdakho", "drakkenne", "lasinne", "ossara"}
	switch {
	case strings.Contains(file, "act-2.md"), strings.Contains(file, "act-3.md"):
		return false
	case who == game.GM:
		return true
	case parts[0] == "common":
		return true
	case file == "party/opening.md":
		return slices.Contains(starters, strings.ToLower(who))
	case parts[0] == "cast":
		return parts[1] == strings.ToLower(who)+".md"
	case parts[0] != "party":
		return false
	case parts[2] == "sheet.md":
		return parts[1] == strings.ToLower(who)
	case parts[2] == "appearance.md":
		self := strings.ToLower(who)
		if who == "Currodze" {
			return slices.Contains(starters, parts[1])
		}
		if who == "Mardvex" {
			return slices.Contains([]string{"tsveri", "verdakho"}, parts[1])
		}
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

const everyoneHere = "GVDLOC"

// marked teaches everybody something that only they and the GM may know of, in one
// of two ways that only they are told.
func marked(_ context.Context, c campaign.Character, next game.Growth) ([]game.Way, error) {
	me := initial(c.Name)
	next = c.With(next, game.Growth{Gains: []game.Gain{{Name: "<<gain-" + me + "=G" + me + ">>", Text: "It helps."}}})
	return []game.Way{{Name: "<<other-" + me + "=" + me + ">>", Growth: next}, {Name: "<<way-" + me + "=" + me + ">>", Growth: next}}, nil
}

// counted finds something to count in every line, and calls it by whoever may know
// of everything it was given to count from.
func counted(_ context.Context, s remember.Scene) ([]remember.Deed, error) {
	may := "GVDLOTCM"
	all := strings.Join(s.Words, " ")
	for _, l := range s.Lines {
		all += l.Text
	}
	for _, found := range marker.FindAllStringSubmatch(all, -1) {
		_, initials, _ := strings.Cut(found[1], "=")
		may = strings.Map(func(r rune) rune {
			if strings.ContainsRune(initials, r) {
				return r
			}
			return -1
		}, may)
	}
	var deeds []remember.Deed
	for _, l := range s.Lines {
		if l.N > 0 {
			deeds = append(deeds, remember.Deed{Line: l.N, By: s.People[0], What: "<<deed=" + may + ">>"})
		}
	}
	return deeds, nil
}

// echoed answers with everything it was given to answer from, and passes on
// something for the GM alone.
func echoed(_ context.Context, q explain.Question) (explain.Answer, error) {
	return explain.Answer{Text: q.Seen + strings.Join(q.Now, " "), Look: "<<look=G>>"}, nil
}

// anything remembers all of it.
func anything(_ context.Context, _ string, lines []remember.Line) ([]int, error) {
	var all []int
	for _, l := range lines {
		all = append(all, l.N)
	}
	return all, nil
}

// plantedGame plays two sessions in which everything anyone does carries a marker
// saying who may know of it.
func plantedGame(t *testing.T) (web.Config, *fakeOpener) {
	t.Helper()
	const everyone, below = everyoneHere, "GDLOC"
	split, above, all := false, "GV", []string{"everyone"}
	fake := newFake(t, nil)
	var table *Table
	fake.play = func(who string, turn int, told string, use call) error {
		say := func(label, to string) string { return fmt.Sprintf("<<%s%d=%s>>", label, turn, to) }
		if strings.Contains(told, "You're going up to level") {
			use("grow", m{"way": "<<way-" + initial(who) + "=" + initial(who) + ">>", "why": say("grew-why", initial(who))})
			return nil
		}
		if strings.Contains(told, braced) {
			use("react", m{"with": "<<knack=GO>>", "how": "<<O-react=" + below + ">>"})
			return nil
		}
		if strings.Contains(told, "The session is over") {
			if who == game.GM {
				use("narrate", m{"text": say("late", ""), "to": all})
				use("milestone", m{"came_through": "You came through <<milestone=GVDLOT>>."})
				use("note", m{"text": say("note", "G")})
				return nil
			}
			use("say", m{"text": say("late", "")})
			use("journal", m{"text": say("journal", initial(who)), "learnt": "<<learnt=" + initial(who) + ">>", "wondering": []m{{"about": "Lasinne", "what": say("wonder", initial(who))}, {"about": "Ossara", "what": say("wonder", initial(who))}}})
			return nil
		}
		if who == "Currodze" || who == "Mardvex" {
			me, company := initial(who), below
			switch {
			case who == "Mardvex":
				company = above
			case !split:
				company = everyone
			}
			use("say", m{"text": say(me+"-aloud", company)})
			use("say", m{"text": say(me+"-whisper", whispered(company, me)), "to": []string{"Lasinne"}, "promising": say(me+"-whisper", whispered(company, me))})
			use("act", m{"text": say(me+"-act", company), "gives_away": say(me+"-gives", "G"+me)})
			use("act", m{"text": say(me+"-hidden", "G"+me), "hidden": true, "mood": "hurt"})
			use("journal", m{"text": say(me+"-record", "G"+me), "people": []m{{"who": map[string]string{"C": "Lasinne", "M": "Verdakho"}[me], "note": say(me+"-regard", "G"+me)}}})
			use("think_back", m{"of": "What has happened?"})
			use("act", m{"text": who + " waves. " + say(me+"-named", company)})
			return nil
		}
		if who != game.GM {
			if who != "Lasinne" { // or she'd never let anyone else go first
				if err := table.Nudge("lasinne", say("nudge-"+initial(who), "L")); err != nil {
					t.Error(err)
				}
			}
			me, company := initial(who), below
			switch {
			case !split:
				company = everyone
			case who == "Verdakho", who == "Tsveri":
				company = above
			}
			use("journal", m{"text": say(me+"-journal", me)})
			about := map[string]string{"Lasinne": "Ossara", "Tsveri": "Verdakho"}[who]
			if about == "" {
				about = "Lasinne"
			}
			use("journal", m{"people": []m{{"who": about, "note": say(me+"-regard", me)}}})
			use("think_back", m{"of": "What has happened?"})
			use("say", m{"text": say(me+"-aloud", company) + " *" + say(me+"-amid", company) + "*", "talking_to": say(me+"-toward", company), "sung": true})
			use("say", m{"text": say(me+"-whisper", whispered(company, me)), "to": []string{"Lasinne", "Takkele <<name-tried=G" + me + ">>"}})
			later := company // and whoever comes there afterwards finds it so
			if split && strings.Contains(company, "V") {
				later = "GVTM"
			}
			use("act", m{"text": say(me+"-act", company), "leaves": say(me+"-leaves", later), "to_find_out": say(me+"-seeks", "G"+me)})
			use("act", m{"text": say(me+"-hidden", "G"+me), "hidden": true, "mood": "hurt", "leaves": say(me+"-bolt", "G"+me), "makes": say(me+"-makes", "G"+me)})
			use("act", m{"text": say(me+"-misplaced", ""), "to": []string{"Lasinne"}})
			use("keep", m{"name": say(me+"-kept", "G"+me), "what": say(me+"-what", "G"+me), "why": say(me+"-why", "G"+me), "above_all": say(me+"-above", "G"+me)})
			if turn > 1 {
				use("act", m{"text": say(me+"-told", company), "reveals": []string{fmt.Sprintf("<<%s-kept%d=%s>>", me, 1, "G"+me)}, "moved_by": movedBy[0], "because": say(me+"-because", me)})
				use("act", m{"text": say(me+"-told", company), "reveals": []string{fmt.Sprintf("<<%s-kept%d=%s>>", me, 1, "G"+me)}, "moved_by": movedBy[0], "because": say(me+"-because", me)})
			}
			use("torn", m{"over": "Going along with a plan"})
			if who == "Ossara" {
				use("act", m{"text": "Ossara waits.", "using": uses("<<power=GO>>"), "healing": []m{{"with": "<<salve=GO>>", "who": "Lasinne"}}})
			}
			if who == "Ossara" && turn == 1 {
				if _, err := table.AskGM(t.Context(), "ossara", "<<asked=GO>>", 10); err != nil {
					t.Error(err)
				}
			}
			if who == "Ossara" { // the last to go, because the GM settles what's hidden before anyone else does
				use("try", m{"skill": "stealth", "doing": say(me+"-try", "G"+me), "hoping": say(me+"-hope", "G"+me), "hidden": true, "healing": []m{{"with": "<<salve=GO>>", "who": "Drakkenne"}}})
				return nil
			}
			if turn == 1 && who == "Drakkenne" {
				use("go", m{"place": "<<far=GDL>>", "how": say(me+"-off", company), "along": []string{"Lasinne"}})
			}
			if turn == 1 && who == "Verdakho" {
				use("wait", m{"for": "wait", "how": say(me+"-waits", company), "until": "<<until=GV>>"})
			}
			if turn == 1 && who == "Lasinne" {
				use("ready", m{"if": "<<trigger=GL>>", "then": "<<plan=GL>>"})
			}
			if turn > 1 && who == "Drakkenne" {
				use("take", m{"what": "<<loot=GD>>", "from": "Lasinne", "how": say(me+"-try", company)})
			}
			if turn > 1 { // nobody goes twice before the GM settles it, and the others are still to go
				use("try", m{"skill": "stealth", "doing": say(me+"-try", company), "hoping": say(me+"-hope", "G"+me)})
			}
			return nil
		}
		for _, name := range []string{"Verdakho", "Drakkenne", "Lasinne", "Ossara", "Tsveri"} {
			use("check", m{"who": name, "skill": "stealth", "dc": 12, "why": say("why-"+initial(name), "G"), "works": say("works-"+initial(name), "G"), "fails": say("fails-"+initial(name), "G")})
		}
		use("note", m{"text": say("gm-note", "G")})
		use("read", m{"file": "ayantu.md"})
		use("read", m{"file": "story-arcs/act-2.md"})
		switch turn {
		case 1:
			use("show_place", m{"place": "where the story opens", "picture": "planted-square", "light": "day"})
			use("dress", m{"who": []string{"Verdakho"}, "outfit": "garb-open"})
			use("describe", m{"place": "where the story opens", "what": "<<square-first=" + everyone + ">>"})
			use("describe", m{"place": "where the story opens", "what": "<<loose-stone=GO>>", "known_to": []string{"Ossara"}})
			use("narrate", m{"text": say("opening", everyone), "to": all})
			use("narrate", m{"text": say("unaddressed", "")})
			use("narrate", m{"text": say("noticed", "GO"), "to": []string{"Ossara"}})
			use("cue", m{"who": "Currodze", "prompt": say("too-soon", "")})
			use("enter", m{"who": "Currodze", "as": "the woman at the crates", "brief": say("brief-c", "GC"), "known_for": "<<woman-known=GVDLO>>", "here_because": "<<woman-here=GVDLO>>"})
			use("introduce", m{"who": "the woman at the crates", "known_for": "<<woman-more=GO>>", "seems": "<<woman-seems=GO>>", "to": []string{"Ossara"}})
			use("aim", m{"what": "<<aim-all=GVDLO>>"})
			use("aim", m{"what": "<<aim-d=GD>>", "who": []string{"Drakkenne"}})
			use("cue", m{"who": "Currodze", "prompt": say("cue-c", "GC")})
			use("hurt", m{"who": "Lasinne", "dice": "1", "from": say("sting", everyone), "to": all})
			use("hurt", m{"who": "Drakkenne", "dice": "1", "from": say("sting", everyone), "to": all})
			use("narrate", m{"text": say("with-c", everyone), "to": all})
			use("narrate", m{"text": say("only-c", "GC"), "to": []string{"the woman at the crates"}})
			use("hand_over", m{"turns": []m{
				{"who": "Verdakho", "prompt": say("ask-v", "GV"), "decision": true, "plan": say("plan-v", "GV")},
				{"who": "Drakkenne", "prompt": say("ask-d", "GD"), "decision": false},
				{"who": "Lasinne", "prompt": say("ask-l", "GL"), "decision": false},
				{"who": "Ossara", "prompt": say("ask-o", "GO"), "decision": true, "plan": "the cellar"},
			}})
		case 2:
			use("answer_player", m{"text": "<<reply=GO>>"})
			use("move", m{"who": []string{"Verdakho"}, "place": "<<tower=GVTM>>", "why": say("sent", "GV"), "taken": true})
			use("no_roll", m{"who": "Drakkenne", "why": say("not-there", "G")})
			use("no_roll", m{"who": "Verdakho", "why": say("not-yet", "G")})
			split = true
			use("pass_time", m{"until": "22:00"})
			use("show_place", m{"place": "<<tower=GVTM>>", "picture": "planted-belfry", "light": "night"})
			use("describe", m{"place": "<<tower=GVTM>>", "what": "<<bells=GVTM>>", "ways": []string{"<<roof=GVTM>>", "<<hatch=GVTM>>"}, "earshot": []string{"<<street=GVTM>>"}, "over": "roof"})
			use("weather", m{"sky": "storm", "under": []string{"where the story opens"}, "soaked": []string{"Verdakho"}})
			use("describe", m{"place": "where the story opens", "what": "<<square-later=GDLOC>>"})
			use("narrate", m{"text": say("nowhere", ""), "to": all})
			use("narrate", m{"text": say("above", above), "to": []string{"Verdakho"}})
			use("enter", m{"who": "Mardvex", "as": "the watchman", "place": "<<tower=GVTM>>", "brief": say("brief-m", "GM"),
				"known_for": "<<watchman-known=GV>>", "here_because": "<<watchman-here=GV>>",
				"looks": m{"people": "human", "sex": "man", "age": "old", "build": "bent", "hair": "none", "skin": "grey", "clothes": say("look-m", "GVTM")}})
			above = "GVM"
			use("dress", m{"who": []string{"Verdakho"}, "outfit": "garb-secret"})
			use("dress", m{"who": []string{"Drakkenne"}, "into": say("clad", below)})
			use("describe", m{"place": "<<tower=GVTM>>", "what": "<<ledge=GM>>", "known_to": []string{"the watchman"}})
			use("alter", m{"place": "<<tower=GVTM>>", "now": "<<rope-gone=GVTM>>", "shuts": []string{"<<hatch=GVTM>>"}})
			use("alter", m{"place": "<<tower=GVTM>>", "now": "<<rope-cut=GM>>", "known_to": []string{"the watchman"}})
			use("alter", m{"place": "where the story opens", "now": "<<square-lamp=GDLOC>>"})
			use("found_out", m{"who": []string{"Lasinne"}, "whose": "Verdakho", "secret": "<<V-kept1=GV>>", "owner_knows": false})
			for range 2 { // as above, it takes asking twice
				use("cue", m{"who": "the watchman", "prompt": say("cue-m", "GM")})
			}
			use("check", m{"who": "Verdakho", "skill": "persuasion", "dc": 30, "why": say("why-sway", "G"), "works": say("sway-lost", "G"), "fails": say("sway", "GVM"), "extra": "1d4", "extra_from": say("lent", "GV"), "on": []string{"the watchman"}})
			use("check", m{"who": "Verdakho", "skill": "persuasion", "dc": 30, "why": say("why-sway", "G"), "works": say("sway-lost", "G"), "fails": say("sway-untold", "GM"), "untold": true, "on": []string{"the watchman"}})
			use("cue", m{"who": "Currodze", "prompt": say("cue-c", "GC")})
			use("roll", m{"dice": "1d6", "for": say("damage", "GV"), "seen_by": []string{"Verdakho"}})
			use("hurt", m{"who": "Drakkenne", "dice": "1", "from": say("hurt", "GD"), "to": []string{"Drakkenne"}})
			use("hurt", m{"who": "Lasinne", "dice": "1", "from": say("hurt-below", below), "to": []string{"Drakkenne", "Ossara", "Currodze"}})
			use("tally", m{"who": "Drakkenne", "what": "<<fury=GD>>", "change": 2})
			use("rest", m{"who": []string{"Drakkenne", "Lasinne"}})
			use("foe", m{"who": "<<lurker=G>>", "hit_points": 30, "armour": 5})
			use("foe", m{"who": "<<brute=GDLO>>", "hit_points": 30, "armour": 5})
			use("hurt", m{"who": "<<brute=GDLO>>", "dice": "1", "from": "a stone", "to": []string{"Drakkenne", "Lasinne", "Ossara"}})
			use("attack", m{"who": "Drakkenne", "with": "Shortsword", "against": "<<brute=GDLO>>", "extra": "15", "extra_from": say("backed", "GDLO"), "seen_by": []string{"Lasinne", "Ossara"}})
			use("foe", m{"who": "the watchman", "hit_points": 30, "armour": 5})
			use("attack", m{"who": "Verdakho", "with": "Belt Knife", "against": "the watchman", "extra": "15", "extra_from": "a long reach"})
			use("deadline", m{"what": "<<due=GD>>", "hour": "23:15", "to": []string{"Drakkenne"}})
			use("deadline", m{"what": "<<due-gm=G>>", "hour": "23:30"})
			use("deadline", m{"what": "<<due-below=GDLOC>>", "hour": "23:45", "to": []string{"Drakkenne", "Lasinne", "Ossara", "Currodze"}})
			use("change_hands", m{"what": "<<trinket=GD>>", "into": "Drakkenne", "notes": "<<trinket-notes=GD>>", "to": []string{"Drakkenne"}})
			use("change_hands", m{"what": "<<jewel=GDLOC>>", "into": "Ossara", "notes": "<<jewel-notes=GO>>", "to": []string{"Drakkenne", "Lasinne", "Currodze"}})
			use("change_hands", m{"what": "<<token=GDLOC>>", "into": "Lasinne", "to": []string{"everyone"}})
			use("condition", m{"who": "Verdakho", "condition": say("windswept", "GVM"), "notes": say("windswept-notes", "GVM"), "to": []string{"everyone"}})
			use("change_hands", m{"what": "<<jewel=GDLOC>>", "from": "Ossara", "into": "Drakkenne", "notes": "<<theft=GD>>", "to": []string{"Drakkenne"}})
			use("condition", m{"who": "Drakkenne", "condition": say("ill", "GD"), "notes": say("ill-notes", "GD")})
			use("condition", m{"who": "Drakkenne", "condition": say("marked", "G"), "notes": say("marked-notes", "G"), "unaware": true})
			use("condition", m{"who": "Drakkenne", "condition": say("lit", below), "notes": say("lit-notes", "GD"), "to": []string{"Lasinne", "Ossara", "Currodze"}})
			use("end_beat", m{"summary": say("summary", "G")})
			use("aim", m{"what": "<<aim-above=GV>>", "who": []string{"Verdakho"}})
			use("aim", m{"what": "<<aim-below=GDLO>>", "who": []string{"Drakkenne", "Lasinne", "Ossara"}})
			use("hand_over", handTo("Verdakho", "Drakkenne", "Lasinne", "Ossara")) // and is told who is waiting to hear what they found
			use("hand_over", handTo("Verdakho", "Drakkenne", "Lasinne", "Ossara"))
		case 3, 4:
			if turn == 3 {
				use("illustrate", m{"words": "<<above2=GV>>", "what": say("sketch", "G"), "who": []string{"Verdakho"}})
				use("arrive", m{"who": "Tsveri", "place": "<<TOWER=GVTM>>"})
				use("aim", m{"what": "<<aim-t=GT>>", "who": []string{"Tsveri"}})
				above = "GVTM"
			}
			for range 2 { // it may be too soon to cut away, and then it takes asking twice
				use("hand_over", handTo("Tsveri", "Verdakho")) // and is told who is waiting to hear what they found
				use("hand_over", handTo("Tsveri", "Verdakho"))
			}
		default:
			use("narrate", m{"text": say("reopening", "GL"), "to": []string{"Lasinne"}})
			use("cue", m{"who": "Currodze", "prompt": say("cue-c", "GC")})
			for range 2 {
				use("cue", m{"who": "Mardvex", "prompt": say("cue-m", "GM")})
			}
			if !strings.Contains(told, "Go on with your turn") { // or she's hit until she dies of it
				use("strike", m{"who": "Drakkenne", "by": "<<fist=" + below + ">>", "to_hit": 20, "mode": "advantage", "damage": "1", "to": []string{"Lasinne", "Ossara", "Currodze"}})
			}
			use("end_beat", m{"summary": say("summary", "G")})
			use("hand_over", handTo("Lasinne")) // and is told who is waiting to hear what they found
			use("hand_over", handTo("Lasinne"))
		}
		return nil
	}

	dir := planted(t)
	design, log := load(t, dir), openLog(t)
	for i, c := range design.Party {
		switch c.ID {
		case "ossara":
			design.Party[i].Sheet.Counts = append(c.Sheet.Counts, campaign.Counted{Name: "<<power=GO>>", Of: 9})
			design.Party[i].Sheet.Reactions = []campaign.Reaction{{Name: "<<knack=GO>>", Uses: "<<power=GO>>", Does: game.Reduce, Dice: "1d4", Others: true}}
			design.Party[i].Sheet.Cures = []campaign.Cure{{Name: "<<salve=GO>>", Dice: "1d4", Most: 1}}
		case "drakkenne":
			design.Party[i].Sheet.Counts = append(c.Sheet.Counts, campaign.Counted{Name: "<<fury=GD>>", Rises: true})
		}
	}
	gallery, err := art.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	moments := t.TempDir()
	draw := func(_ context.Context, of int, _ art.Moment) (string, error) {
		name := fmt.Sprintf("%d.webp", of)
		return name, os.WriteFile(filepath.Join(moments, name), []byte("<<plate=GV>>"), 0o600)
	}
	for range 2 { // the second session starts from the log alone
		table = New(Config{Campaign: design, Gallery: gallery, Log: log, Opener: fake, Roll: dice.Fair, TurnLimit: time.Minute,
			Settings: game.Settings{Beats: 2, Act: 1}, Recap: parrot, Weigh: echo, Tutor: marked, Tallies: counted, Search: anything, DrawMoment: draw, Answer: echoed})
		play(t, table)
	}
	return web.Config{Campaign: design, Gallery: gallery, Theme: theme(t), Events: log.Events, Moments: moments}, fake
}

func TestNobodyIsGivenWhatTheirCharacterDoesNotKnow(t *testing.T) {
	const everyone = everyoneHere
	shown, fake := plantedGame(t)
	for _, e := range shown.Events() {
		if e.Kind != game.Introduced && e.Kind != game.Aimed && e.Kind != game.Promised {
			continue
		}
		for _, found := range marker.FindAllStringSubmatch(e.Text+e.Here+e.Seems, -1) {
			for _, id := range e.SeenBy {
				who := id
				if c, ok := shown.Campaign.Character(id); ok {
					who, _, _ = strings.Cut(c.Name, " ")
				}
				if !allowed(who, found[1]) {
					t.Errorf("%s is down as knowing %s", who, found[1])
				}
			}
		}
	}
	openly, unnoticed := 0, 0
	for _, e := range shown.Events() {
		switch {
		case e.Cure == "":
		case strings.Contains(e.Text, "Ossara"):
			openly++
		default:
			unnoticed++
			if e.Witnessed("lasinne") || e.Witnessed("cast/currodze") || !e.Witnessed("drakkenne") {
				t.Errorf("%s was healed unnoticed, and it was known to %v", e.Actor, e.SeenBy)
			}
		}
	}
	if openly == 0 || unnoticed == 0 {
		t.Errorf("Ossara healed %d openly and %d unnoticed", openly, unnoticed)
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
		"Lasinne woman-here=GVDLO", "Ossara woman-more=GO", "Ossara woman-seems=GO", "Verdakho aim-all=GVDLO", "Tsveri aim-t=GT", "Ossara aim-below=GDLO", "Ossara file:party/ossara/sheet.md", "Ossara file:common/world.md", "Ossara file:party/opening.md", "Currodze file:common/world.md", "Ossara file:party/lasinne/appearance.md",
		"Tsveri file:party/verdakho/appearance.md", "Verdakho file:party/tsveri/appearance.md",
		"gm file:party/tsveri/gm.md", "gm file:gm/npcs/ayantu.md", "gm file:gm/story-arcs/act-1.md",
		"Ossara noticed1=GO", "Lasinne O-whisper1=GLO", "Verdakho V-journal1=V",
		"gm V-hidden1=GV", "Verdakho V-regard1=V", "Currodze C-regard1=GC", "gm C-regard1=GC", "gm M-record1=GM", "gm O-hope1=GO", "Ossara deed=GVDLOC", "Drakkenne deed=GDLOC", "Verdakho deed=GVM", "Drakkenne O-aloud1=" + everyone, "Verdakho T-aloud1=GVTM",
		"Currodze file:cast/currodze.md", "Currodze O-aloud1=" + everyone, "Drakkenne C-aloud1=" + everyone, "gm C-hidden1=GC",
		"Verdakho M-aloud1=GVM", "Verdakho sway2=GVM", "Mardvex sway2=GVM", "Mardvex sway-untold2=GM", "gm sway-untold2=GM", "Mardvex brief-m2=GM", "Mardvex look-m2=GVTM", "Mardvex T-aloud1=GVTM", "Lasinne C-whisper1=GLC",
		"Lasinne nudge-V1=L",
		"Drakkenne hurt2=GD", "Lasinne hurt-below2=GDLOC", "Drakkenne ill-notes2=GD", "Ossara lit2=GDLOC", "gm marked2=G",
		"Verdakho sent2=GV", "Verdakho plan-v1=GV", "Currodze square-first=" + everyone, "Ossara loose-stone=GO", "Tsveri bells=GVTM", "Tsveri roof=GVTM", "Tsveri street=GVTM", "Mardvex bells=GVTM", "Mardvex ledge=GM", "Lasinne square-later=GDLOC", "gm ledge=GM",
		"Tsveri rope-gone=GVTM", "Mardvex rope-cut=GM", "Lasinne square-lamp=GDLOC", "Drakkenne O-amid1=" + everyone, "Ossara O-bolt1=GO", "gm O-bolt1=GO", "gm O-seeks1=GO", "Ossara O-seeks1=GO", "gm O-makes1=GO", "Ossara O-makes1=GO",
		"Ossara O-kept1=GO", "gm O-what1=GO", "Ossara O-above1=GO", "Ossara power=GO", "gm power=GO", "gm asked=GO", "gm look=G", "Verdakho lent2=GV", "Drakkenne fury=GD",
		"Drakkenne due=GD", "gm due-gm=G", "Ossara due-below=GDLOC",
		"Drakkenne trinket=GD", "Drakkenne trinket-notes=GD", "Lasinne jewel=GDLOC", "Ossara jewel-notes=GO", "Drakkenne theft=GD",
		"Ossara way-O=O", "Ossara other-O=O", "Ossara gain-O=GO", "Tsveri way-T=T", "Ossara learnt=O",
		"Ossara knack=GO", "Lasinne brute=GDLO", "Ossara backed2=GDLO", "gm lurker=G", "gm knack=GO", "Drakkenne fist=GDLOC", "Lasinne O-react=GDLOC", "Currodze O-react=GDLOC",
		"Ossara garb-open=" + everyone, "Verdakho garb-secret=GVTM", "Mardvex garb-secret=GVTM", "Ossara clad2=GDLOC", "gm clad2=GDLOC",
	} {
		if !seen[want] {
			t.Errorf("never happened: %s", want)
		}
	}
	// Who goes first is down to the dice, so which of these anybody hears of isn't known.
	for _, where := range []string{"=GDLOC", "=GVTM"} {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(seen)), func(s string) bool {
			who, what, _ := strings.Cut(s, " ")
			return who != game.GM && strings.Contains(what, "-leaves") && strings.HasSuffix(what, where) && !strings.HasPrefix(what, initial(who))
		}) {
			t.Errorf("nobody else was told how somebody had left a place, of %s", where)
		}
	}
	for who, given := range fake.given {
		if who != game.GM && strings.Contains(given.String(), " DC ") {
			t.Errorf("%s was told a DC", who)
		}
	}
	// A storm is on whoever's in the square. Those in the tower see only that
	// Verdakho, who is with them, has been wet through.
	for who, given := range fake.given {
		out, dripping := strings.Contains(given.String(), "It's pouring"), regexp.MustCompile(`Wet through: [^.]*Verdakho`).MatchString(given.String())
		if want := who == game.GM || allowed(who, "x=GDLOC"); out != want {
			t.Errorf("%s being told of the storm: %v", who, out)
		}
		if dripping && !allowed(who, "x=GTM") || !dripping && who == "Mardvex" {
			t.Errorf("%s being told that Verdakho is wet: %v", who, dripping)
		}
	}
	for who, given := range fake.given {
		if who != game.GM && who != "Mardvex" && strings.Contains(given.String(), "Mardvex") {
			t.Errorf("%s was told a name nobody has given them", who)
		}
	}
	for who, given := range fake.given {
		if who != game.GM && strings.Contains(given.String(), "planted-") {
			t.Errorf("%s was told which picture is shown", who)
		}
		looked := 0
		for line := range strings.Lines(given.String()) {
			if !strings.Contains(line, "(hurt)") {
				continue
			}
			looked++
			if found := marker.FindStringSubmatch(line); found == nil || !allowed(who, found[1]) {
				t.Errorf("%s was told how someone unseen looked: %s", who, line)
			}
		}
		if who == game.GM && looked == 0 {
			t.Error("the GM was never told how anyone looked doing something")
		}
	}
	if regexp.MustCompile(`with a plan, \d`).MatchString(fake.given[game.GM].String()) {
		t.Error("the GM learnt of a private roll")
	}
}
