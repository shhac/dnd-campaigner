package overhear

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

func TestOnlyWordsThatAreThereAreASlip(t *testing.T) {
	const passage = "Her glove hides “two wooden fingers” from you."
	for _, c := range []struct {
		answer string
		fault  error
		want   bool
	}{
		{`{"fine":false,"who":"Wren","words":"\"Two wooden fingers\""}`, nil, true},
		{`{"fine":false,"who":"Wren","words":"a wooden leg"}`, nil, false},
		{`{"fine":false,"who":"Wren"}`, nil, false},
		{`{"fine":true}`, nil, false},
		{"", nil, false},
		{"", errors.New("gone"), false},
	} {
		if _, found := (Reader{Opener: &says{answer: c.answer, fault: c.fault}}).Read(t.Context(), nil, "Wren", passage); found != c.want {
			t.Errorf("%s: %v", c.answer, found)
		}
	}
}
