package tutor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// hands is a model that hands these in one after another, and keeps what it's told.
type hands struct {
	answers []string
	says    []string
	told    string
	tools   []seat.Tool
}

func (h *hands) Open(_ context.Context, s seat.Spec) (seat.Seat, error) {
	h.tools = s.Tools
	return h, nil
}

func (h *hands) Turn(ctx context.Context, text string) (string, error) {
	h.told = text
	for _, a := range h.answers {
		says, _ := h.tools[0].Answer(ctx, json.RawMessage(a))
		h.says = append(h.says, says)
	}
	return "", nil
}

func (h *hands) Close() {}

func wenna(t *testing.T) campaign.Character {
	t.Helper()
	c, err := campaign.Load("../../campaigns/banked-fires")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := c.Character("wenna-carthew")
	return m
}

const wiser = `{"name":"Wiser","abilities":[{"ability":"WIS","by":2}]}`

func TestWhatDoesNotFitIsHandedBack(t *testing.T) {
	m := wenna(t)
	next, _ := m.Next()
	for name, c := range map[string]struct{ hands, says string }{
		"no ways":          {`{"ways":[]}`, "two or three ways"},
		"one way":          {`{"ways":[` + wiser + `]}`, "two or three ways"},
		"the same name":    {`{"ways":[` + wiser + `,` + wiser + `]}`, "two ways are called"},
		"nothing in it":    {`{"ways":[` + wiser + `,{"name":"Rest"}]}`, "changes nothing"},
		"too much":         {`{"ways":[` + wiser + `,{"name":"Best","abilities":[{"ability":"WIS","by":2},{"ability":"DEX","by":2}]}]}`, "2 in all"},
		"spell slots":      {`{"comes_with":{"runs_out":[{"what":"2nd-level spell slots","how_many":9,"back_after":"long rest"}]},"ways":[]}`, "leave those out"},
		"a long story":     {`{"comes_with":{"gains":[{"name":"Tale","what_it_does":"` + strings.Repeat("on and ", 60) + `"}]},"ways":[]}`, "one or two sentences"},
		"nothing to swap":  {`{"comes_with":{"gains":[{"name":"New","what_it_does":"It helps.","replaces":"Wild Shape"}]},"ways":[]}`, "take its place"},
		"an unnamed way":   {`{"ways":[` + wiser + `,{"name":" ","skills":["Nature"]}]}`, "a name of a few words"},
		"a sheet to break": {`{"ways":[` + wiser + `,{"name":"Odd","skills":["Plumbing"]}]}`, "isn't a skill"},
	} {
		model := &hands{answers: []string{c.hands}}
		ways, err := Tutor{Opener: model}.Ways(t.Context(), m, next)
		if err == nil || !strings.Contains(model.says[0], c.says) {
			t.Errorf("%s: %d ways, and it was told %q", name, len(ways), model.says[0])
		}
	}
}

func TestEveryWayHasAllThatComesWithTheLevel(t *testing.T) {
	m := wenna(t)
	next, _ := m.Next()
	model := &hands{answers: []string{`{"ways":[]}`, `{"comes_with":{"gains":[{"name":"Second breath","what_it_does":"Once a day, she can go on."}],"runs_out":[{"what":"Second breath","how_many":1,"back_after":"long rest"}]},"ways":[` + wiser + `,{"name":"Herb lore","skills":["Nature"]}]}`}}
	ways, err := Tutor{Opener: model}.Ways(t.Context(), m, next)
	if err != nil || len(ways) != 2 {
		t.Fatalf("%v, %v, told %q", ways, err, model.says)
	}
	for _, w := range ways {
		grown, err := m.Grow(w.Growth)
		if err != nil || grown.Level() != m.Level()+1 || !strings.Contains(grown.Page(), "Second breath") || w.Growth.HitPoints != next.HitPoints {
			t.Errorf("%s: %v", w.Name, err)
		}
	}
	if !strings.Contains(model.told, m.Page()) || !strings.Contains(model.told, "their spell slots") {
		t.Error("the tutor isn't told what it needs")
	}
}

func TestALevelWithNothingToChooseIsOneWay(t *testing.T) {
	m := wenna(t)
	next, _ := m.Next()
	four, err := m.Grow(next)
	if err != nil {
		t.Fatal(err)
	}
	next, _ = four.Next()
	ways, err := Tutor{Opener: &hands{answers: []string{`{}`}}}.Ways(t.Context(), four, next)
	if err != nil || len(ways) != 1 || ways[0].Growth.Level != 5 {
		t.Errorf("%v, %v", ways, err)
	}
}
