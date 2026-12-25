package remember

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

type says struct {
	answer, told string
	refused      bool
	tools        []seat.Tool
}

func (s *says) Open(_ context.Context, spec seat.Spec) (seat.Seat, error) {
	s.tools = spec.Tools
	return s, nil
}
func (s *says) Turn(ctx context.Context, told string) (string, error) {
	s.told = told
	_, err := s.tools[0].Run(ctx, json.RawMessage(s.answer))
	s.refused = err != nil
	return "", nil
}
func (s *says) Close() {}

func TestOnlyWhatCanBeCountedIsTaken(t *testing.T) {
	scene := Scene{Lines: []Line{{Text: "Rain."}, {N: 7, Text: "Ossara: I kiss her."}}, People: []string{"Ossara", "Lasinne"}, Words: Common}
	for answer, want := range map[string]bool{
		`{"deeds":[{"line":7,"by":"Ossara","to":["Lasinne"],"what":"kissed","together":true}]}`: true,
		`{"deeds":[]}`: true,
		`{"deeds":[{"line":8,"by":"Ossara","to":["Lasinne"],"what":"kissed"}]}`:             false,
		`{"deeds":[{"line":0,"by":"Ossara","to":["Lasinne"],"what":"kissed"}]}`:             false,
		`{"deeds":[{"line":7,"by":"Ossara","to":["Verdakho"],"what":"kissed"}]}`:            false,
		`{"deeds":[{"line":7,"by":"Ossara","to":["Ossara"],"what":"kissed"}]}`:              false,
		`{"deeds":[{"line":7,"by":"Ossara","to":[],"what":"kissed Lasinne"}]}`:              false,
		`{"deeds":[{"line":7,"by":"Ossara","to":["Lasinne"],"what":"told about Takkele"}]}`: false,
		`{"deeds":[{"line":7,"by":"Ossara","to":["Lasinne"],"what":" "}]}`:                  false,
	} {
		model := &says{answer: answer}
		deeds, err := (Reader{Opener: model}).Deeds(t.Context(), scene)
		if err != nil || model.refused == want || (!want && len(deeds) > 0) {
			t.Errorf("%s: refused %v, %v, %v", answer, model.refused, deeds, err)
		}
		if !strings.Contains(model.told, "\nRain.\n[7] Ossara") {
			t.Errorf("a line that isn't theirs to count had a number: %s", model.told)
		}
	}
}

func TestASearchOnlyPointsAtLinesThatAreThere(t *testing.T) {
	lines := []Line{{N: 3, Text: "a"}, {N: 9, Text: "b"}}
	for answer, want := range map[string][]int{`{"lines":[9,3,9]}`: {3, 9}, `{"lines":[4]}`: nil, `{"lines":[]}`: {}} {
		if found, err := (Reader{Opener: &says{answer: answer}}).Search(t.Context(), "How often?", lines); err != nil || !slices.Equal(found, want) {
			t.Errorf("%s: %v %v", answer, found, err)
		}
	}
}
