package continuity

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/seat"
)

type says struct {
	answer string
	fault  error
	tools  []seat.Tool
}

func (s *says) Open(_ context.Context, spec seat.Spec) (seat.Seat, error) {
	s.tools = spec.Tools
	return s, nil
}
func (s *says) Turn(ctx context.Context, _ string) (string, error) {
	if s.answer != "" {
		_, _ = s.tools[0].Run(ctx, json.RawMessage(s.answer))
	}
	return "", s.fault
}
func (s *says) Close() {}

func TestOnlyWordsFromTheStoryCount(t *testing.T) {
	story := []string{"The shutters “swing” open.", "A cat looks in."}
	for _, c := range []struct {
		answer string
		fault  error
		want   int
	}{
		{`{"wrong":[{"about":"place","where":"the long room","words":"The shutters swing open.","still":"they're closed"}]}`, nil, 1},
		{`{"wrong":[{"about":"place","where":"the long room","words":"The door opens","still":"they're closed"}]}`, nil, 0},
		{`{"wrong":[{"about":"place","where":"the long room","words":"","still":"they're closed"}]}`, nil, 0},
		{`{"wrong":[]}`, nil, 0},
		{"", errors.New("gone"), 0},
	} {
		if got := (Reader{Opener: &says{answer: c.answer, fault: c.fault}}).Read(t.Context(), "The long room.", story); len(got) != c.want {
			t.Errorf("%s: %+v", c.answer, got)
		}
	}
}
