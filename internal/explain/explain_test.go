package explain

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

// helper answers with each of these in turn, and keeps what it was told.
type helper struct {
	answers []Answer
	tool    seat.Tool
	told    []string
	failed  error
}

func (h *helper) Open(_ context.Context, s seat.Spec) (seat.Seat, error) {
	h.tool = s.Tools[0]
	return h, nil
}

func (h *helper) Turn(ctx context.Context, _ string) (string, error) {
	for _, a := range h.answers {
		raw, _ := json.Marshal(a)
		said, _ := h.tool.Answer(ctx, raw)
		h.told = append(h.told, said)
	}
	return "", h.failed
}

func (h *helper) Close() {}

var why = Question{For: "Ossara", Asked: "Why didn't that work?", Seen: "You fell.", Now: []string{"It's noon."}, Earlier: []Exchange{{"Who is she?", "Your aunt."}}}

func TestAnAnswerIsShortAndSaysWhatToPutRight(t *testing.T) {
	long := func(n int) string { return strings.Repeat("é", n) }
	for name, c := range map[string]struct {
		answers []Answer
		want    Answer
		told    string // what the last of them was told
	}{
		"an answer":                 {[]Answer{{Text: " It's dark. "}}, Answer{Text: "It's dark."}, "That's all"},
		"as long as it can be":      {[]Answer{{Text: long(MaxAnswer), Look: long(maxLook)}}, Answer{Text: long(MaxAnswer), Look: long(maxLook)}, "That's all"},
		"one that's cut down":       {[]Answer{{Text: long(MaxAnswer + 1)}, {Text: "Short.", Look: " A rest. "}}, Answer{Text: "Short.", Look: "A rest."}, "That's all"},
		"nothing at all":            {[]Answer{{Text: " "}}, Answer{}, "0 letters"},
		"too much for the GM":       {[]Answer{{Text: "Yes.", Look: long(maxLook + 1)}}, Answer{}, "Keep for_the_gm"},
		"nobody uses the tool":      {nil, Answer{}, ""},
		"a second, after one is in": {[]Answer{{Text: "One."}, {Text: " "}}, Answer{Text: "One."}, "0 letters"},
	} {
		h := &helper{answers: c.answers}
		got, err := Helper{Opener: h}.Answer(t.Context(), why)
		if got != c.want || (err == nil) != (c.want.Text != "") {
			t.Errorf("%s: %.40q, %v", name, got.Text, err)
		}
		if c.told != "" && !strings.Contains(h.told[len(h.told)-1], c.told) {
			t.Errorf("%s: it was told %q", name, h.told)
		}
	}
}

func TestAnAnswerCountsEvenIfTheSessionThenBreaks(t *testing.T) {
	h := &helper{answers: []Answer{{Text: "Yes."}}, failed: context.DeadlineExceeded}
	if got, err := (Helper{Opener: h}).Answer(t.Context(), why); err != nil || got.Text != "Yes." {
		t.Errorf("%+v, %v", got, err)
	}
	h.answers = nil
	if _, err := (Helper{Opener: h}).Answer(t.Context(), why); err == nil {
		t.Error("a broken session gave an answer")
	}
}

func TestAQuestionComesWithWhatTheyHaveSeen(t *testing.T) {
	asked := why.String()
	at := 0
	for _, part := range []string{"You fell.", "It's noon.", "Who is she?", "Your aunt.", "the eyes of Ossara", "Why didn't that work?"} {
		i := strings.Index(asked[at:], part)
		if i < 0 {
			t.Fatalf("%q isn't there, or is out of order: %s", part, asked)
		}
		at += i
	}
	if watching := (Question{Asked: "Why?"}).String(); !strings.Contains(watching, "play nobody") || strings.Contains(watching, "how-things-stand") {
		t.Errorf("%s", watching)
	}
}
