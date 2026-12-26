package fitting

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

func TestAPictureIsPickedByItsNumber(t *testing.T) {
	for answer, want := range map[string]int{`{"number":2}`: 1, `{"number":0}`: -1, `{"number":3}`: -1, `{"number":-1}`: -1, "": -1} {
		if got, err := (Reader{Opener: &says{answer: answer}}).Pick(t.Context(), "a shawl", []string{"a coat", "a blue shawl"}); err != nil || got != want {
			t.Errorf("%s: %d, %v", answer, got, err)
		}
	}
	if _, err := (Reader{Opener: &says{fault: errors.New("gone")}}).Pick(t.Context(), "a shawl", []string{"a coat"}); err == nil {
		t.Error("nobody would know that it failed")
	}
}
