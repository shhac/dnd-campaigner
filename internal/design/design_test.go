package design

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

type use func(tool string, arguments any) string

// fake plays the designer from a script and the fresh reader with a fixed guess.
type fake struct {
	t       *testing.T
	play    func(message string, use use) string
	mu      sync.Mutex
	readers []string // what each fresh reader was given
}

func (f *fake) Open(_ context.Context, spec seat.Spec) (seat.Seat, error) {
	return &fakeSeat{f, spec}, nil
}

type fakeSeat struct {
	f    *fake
	spec seat.Spec
}

func (s *fakeSeat) Close() {}

func (s *fakeSeat) Turn(ctx context.Context, message string) (string, error) {
	if strings.Contains(s.spec.Instructions, "sharp at guessing") {
		given, _ := s.spec.Context()
		s.f.mu.Lock()
		defer s.f.mu.Unlock()
		s.f.readers = append(s.f.readers, given)
		return "The innkeeper did it.", nil
	}
	return s.f.play(message, func(name string, arguments any) string {
		raw, _ := json.Marshal(arguments)
		for _, tool := range s.spec.Tools {
			if tool.Name == name {
				answer, _ := tool.Answer(ctx, raw)
				return answer
			}
		}
		s.f.t.Fatalf("no tool called %s", name)
		return ""
	}), nil
}

type owner struct {
	replies []string
	agrees  bool
	asked   []string
}

func (o *owner) Ask(message string) (string, error) {
	o.asked = append(o.asked, message)
	if len(o.replies) == 0 {
		return "", io.EOF
	}
	reply := o.replies[0]
	o.replies = o.replies[1:]
	return reply, nil
}

func (o *owner) Agree(q string) (bool, error) { o.asked = append(o.asked, q); return o.agrees, nil }
func (o *owner) Status(string)                {}

type m = map[string]string

func setup(t *testing.T, kind Kind, id string, f *fake, o *owner) Config {
	t.Helper()
	campaigns := filepath.Join(t.TempDir(), "campaigns")
	if err := os.CopyFS(filepath.Join(campaigns, "the-ember-tithe"), os.DirFS("../../campaigns/the-ember-tithe")); err != nil {
		t.Fatal(err)
	}
	return Config{Kind: kind, Campaigns: campaigns, ID: id, Draft: filepath.Join(t.TempDir(), "draft"), Opener: f, Owner: o, Roll: dice.Fair}
}

var campaignFiles = []string{"common/world.md", "party/opening.md", "gm/overview.md", "gm/opening.md", "gm/style.md", "gm/story-arcs/UNLOCK.md", "gm/story-arcs/act-1.md"}

func TestACampaignIsSavedOnlyOnceCheckedReadAndAgreed(t *testing.T) {
	var early, first, second string
	f := &fake{t: t}
	f.play = func(message string, use use) string {
		if message != "go" {
			return "What's it about?"
		}
		use("write", m{"file": "common/world.md", "text": "# World\n\n{Something}"})
		early = use("done", m{"summary": "A start."})
		for _, name := range campaignFiles {
			use("write", m{"file": name, "text": "# The Inn\n\nText of " + name})
		}
		if broken := use("write", m{"file": "campaign.json", "text": "{cover"}); !strings.Contains(broken, "valid JSON") {
			t.Errorf("broken settings got %q", broken)
		}
		use("write", m{"file": "campaign.json", "text": `{"cover": {"pitch": "It never stops raining.", "text": "It never stops raining."}}`})
		first = use("done", m{"summary": "An inn."})
		second = use("done", m{"summary": "An inn."})
		return "Goodbye."
	}
	c := setup(t, Campaign, "the-inn", f, &owner{replies: []string{"go"}, agrees: true})
	if err := Run(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(early, "gm/overview.md") {
		t.Errorf("an unfinished draft got %q", early)
	}
	if !strings.Contains(first, "innkeeper did it") || !strings.HasPrefix(second, "Saved") {
		t.Errorf("first %q\nsecond %q", first, second)
	}
	if len(f.readers) != 1 || !strings.Contains(f.readers[0], "common/world.md") || strings.Contains(f.readers[0], "gm/") {
		t.Errorf("the fresh reader was given %q", f.readers)
	}
	for _, name := range campaignFiles {
		if _, err := os.Stat(filepath.Join(c.Campaigns, "the-inn", name)); err != nil {
			t.Error(err)
		}
	}
}

func TestNothingIsSavedWithoutTheOwner(t *testing.T) {
	f := &fake{t: t}
	f.play = func(_ string, use use) string {
		for _, name := range campaignFiles {
			use("write", m{"file": name, "text": "# The Inn\n\nText."})
		}
		use("done", m{"summary": "An inn."})
		return use("done", m{"summary": "An inn."})
	}
	c := setup(t, Campaign, "the-inn", f, &owner{})
	if err := Run(t.Context(), c); err != io.EOF {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Campaigns, "the-inn")); err == nil {
		t.Error("saved without agreement")
	}
	if files, _ := os.ReadDir(c.Draft); len(files) == 0 {
		t.Error("the draft was lost")
	}
}

func TestACharacterIsReadWithTheirOwnSheetOnly(t *testing.T) {
	sheet, _ := os.ReadFile("../../campaigns/the-ember-tithe/party/lasinne/sheet.md")
	f := &fake{t: t}
	f.play = func(_ string, use use) string {
		use("write", m{"file": "party/bo/sheet.md", "text": strings.Replace(string(sheet), "# Lasinne", "# Bo", 1) + "\nBO-SECRET"})
		use("write", m{"file": "party/bo/appearance.md", "text": "# Bo\n\nTall."})
		use("write", m{"file": "party/bo/gm.md", "text": "# Bo: GM notes\n\nBO-TRUTH"})
		if got := use("check", m{}); got != "No problems." {
			t.Errorf("check: %s", got)
		}
		use("done", m{"summary": "Bo."})
		return use("done", m{"summary": "Bo."})
	}
	c := setup(t, Character, "the-ember-tithe", f, &owner{agrees: true})
	if err := Run(t.Context(), c); err != nil {
		t.Fatal(err)
	}
	if len(f.readers) != 1 || !strings.Contains(f.readers[0], "BO-SECRET") || strings.Contains(f.readers[0], "BO-TRUTH") {
		t.Errorf("%d readers, or the wrong files", len(f.readers))
	}
	if _, err := os.Stat(filepath.Join(c.Campaigns, "the-ember-tithe/party/bo/gm.md")); err != nil {
		t.Error(err)
	}
}

// Each page of a draft must be read by whoever will be played from it, and by
// nobody who won't be given it.
func TestEveryNewPersonHasAReaderOfTheirOwn(t *testing.T) {
	sheet, _ := os.ReadFile("../../campaigns/the-ember-tithe/party/lasinne/sheet.md")
	as := func(name string) string { // with coins that an inn takes
		return strings.NewReplacer("# Lasinne", "# "+name, "gold crowns", "gp", "silver marks", "sp").Replace(string(sheet))
	}
	f := &fake{t: t}
	var again, saved string
	f.play = func(_ string, use use) string {
		for _, name := range campaignFiles {
			use("write", m{"file": name, "text": "# The Inn\n\nTRUTH"})
		}
		use("write", m{"file": "common/world.md", "text": "# World\n\nWORLD"})
		use("write", m{"file": "party/opening.md", "text": "# Opening\n\nOPENING"})
		for _, name := range []string{"Bo", "Cy"} {
			folder := "party/" + strings.ToLower(name)
			use("write", m{"file": folder + "/sheet.md", "text": as(name) + "\n" + strings.ToUpper(name) + "-SHEET"})
			use("write", m{"file": folder + "/appearance.md", "text": "# " + name + "\n\n" + strings.ToUpper(name) + "-LOOKS"})
			use("write", m{"file": folder + "/gm.md", "text": "# " + name + ": GM notes\n\nTRUTH"})
		}
		for _, name := range []string{"Dee", "Eff"} {
			id := strings.ToLower(name)
			use("write", m{"file": "cast/" + id + ".md", "text": "# " + name + "\n\n" + strings.ToUpper(name) + "-PAGE"})
			use("write", m{"file": "gm/npcs/" + id + ".md", "text": "# " + name + "\n\nTRUTH"})
		}
		use("done", m{"summary": "An inn."})
		use("write", m{"file": "cast/dee.md", "text": "# Dee\n\nDEE-PAGE, put right"})
		again = use("done", m{"summary": "An inn."})
		saved = use("done", m{"summary": "An inn."})
		return "Goodbye."
	}
	if err := Run(t.Context(), setup(t, Campaign, "the-inn", f, &owner{agrees: true})); err != nil {
		t.Fatal(err)
	}
	marks := []string{"WORLD", "OPENING", "BO-SHEET", "CY-SHEET", "BO-LOOKS", "CY-LOOKS", "DEE-PAGE", "EFF-PAGE", "TRUTH", "put right"}
	var got []string
	for _, given := range f.readers {
		got = append(got, strings.Join(slices.DeleteFunc(slices.Clone(marks), func(m string) bool { return !strings.Contains(given, m) }), " "))
	}
	slices.Sort(got)
	want := []string{
		"WORLD DEE-PAGE", "WORLD DEE-PAGE put right", "WORLD EFF-PAGE",
		"WORLD OPENING BO-SHEET BO-LOOKS CY-LOOKS", "WORLD OPENING CY-SHEET BO-LOOKS CY-LOOKS",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the readers were given\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(again, "## As Dee") || strings.Contains(again, "## As Eff") || !strings.HasPrefix(saved, "Saved") {
		t.Errorf("after a fix, done said %q and then %q", again, saved)
	}
}

func TestADesignStaysInItsPlace(t *testing.T) {
	campaigns := "../../campaigns"
	d, err := newDesk(Character, campaigns, "the-ember-tithe", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"../escape.md", "/etc/x.md", "party/bo/../lasinne/sheet.md", "party/lasinne/sheet.md", "gm/npcs/ayantu.md",
		"common/world.md", "gm/overview.md", "party/bo/notes.md", "gm/npcs/bo.txt", "campaign.json", "",
	} {
		if err := d.write(name, "x"); err == nil {
			t.Errorf("wrote %q", name)
		}
	}
	for _, id := range []string{"the-ember-tithe", "../x", "The Inn", ""} {
		if _, err := newDesk(Campaign, campaigns, id, t.TempDir()); err == nil {
			t.Errorf("a new campaign could be called %q", id)
		}
	}
	reader := &designer{Config: Config{Campaigns: campaigns, Draft: t.TempDir()}, desk: d}
	for _, name := range []string{"campaigns/../go.mod", "campaigns/../README.md", "/etc/passwd", "guides", "draft/../../x.md"} {
		if text, err := reader.read(t.Context(), fileArgs{File: name}); err == nil {
			t.Errorf("read %q: %.40s", name, text)
		}
	}
	for _, name := range []string{"guides/campaign.md", "guides/character-templates/sheet.md", "campaigns/the-ember-tithe/common/world.md"} {
		if _, err := reader.read(t.Context(), fileArgs{File: name}); err != nil {
			t.Error(err)
		}
	}
}
