package table

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// atOnce is what the GM sends in one message after another, to tools that refuse
// what they're told to and note what else they're asked.
type atOnce struct {
	table *Table
	tools []seat.Tool
	ran   []string
	// refuses is what each tool says no to, and cautions what it does only once.
	refuses, cautions map[string]bool
}

func sending(t *testing.T, events ...game.Event) *atOnce {
	t.Helper()
	s := &atOnce{table: opened(t, events...), refuses: map[string]bool{}, cautions: map[string]bool{}}
	s.table.turn, s.table.Reflex = &turn{who: game.GM}, time.Hour
	var tools []seat.Tool
	for _, name := range []string{"move", "narrate", "cue", "pass_time", "hand_over"} {
		tools = append(tools, seat.Tool{Name: name, Run: func(_ context.Context, arguments json.RawMessage) (string, error) {
			if s.refuses[name] || (s.cautions[name] && s.table.turn.once(name)) {
				return "", seat.Refuse("No.")
			}
			var a struct{ Who, To []string }
			_ = json.Unmarshal(arguments, &a)
			s.ran = append(s.ran, strings.Join(append(append([]string{name}, a.Who...), a.To...), " "))
			return "Done.", nil
		}})
	}
	s.tools = s.table.inOrder(tools)
	return s
}

func (s *atOnce) use(t *testing.T, message int, name string, arguments m) string {
	t.Helper()
	raw, _ := json.Marshal(arguments)
	i := slices.IndexFunc(s.tools, func(t seat.Tool) bool { return t.Name == name })
	answer, _ := s.tools[i].Answer(seat.InMessage(t.Context(), message), raw)
	return answer
}

func (s *atOnce) did(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.ran, want) {
		t.Errorf("these were done: %q, not %q", s.ran, want)
	}
}

func to(names ...string) m  { return m{"to": names} }
func who(names ...string) m { return m{"who": names} }

func TestWhatIsForPeopleElsewhereIsntHeldUp(t *testing.T) {
	apart := placedAt("lasinne", "the well")
	s := sending(t, apart)
	s.refuses["narrate"] = true
	s.use(t, 1, "narrate", to("Ossara"))
	s.refuses["narrate"] = false
	s.use(t, 1, "narrate", to("Lasinne"))
	s.use(t, 1, "narrate", to("Drakkenne")) // who is with Ossara
	s.use(t, 1, "narrate", to("Lasinne", "Drakkenne"))
	s.use(t, 1, "narrate", to("everyone"))
	s.use(t, 1, "narrate", to("Lasinne")) // which comes after something she's told as well
	s.use(t, 1, "hand_over", m{})
	s.did(t, "narrate Lasinne")
	s = sending(t, apart)
	s.refuses["move"] = true
	s.use(t, 1, "move", m{"who": []string{"Ossara"}, "place": "the well"})
	s.use(t, 1, "narrate", to("Lasinne")) // who would see her come
	s.did(t)
	s = sending(t, apart)
	s.refuses["pass_time"] = true
	s.use(t, 1, "pass_time", m{"minutes": 5})
	s.use(t, 1, "narrate", to("Lasinne"))
	s.did(t)
}

func TestWhatTheyMeantIsDoneWithoutWritingItOutAgain(t *testing.T) {
	s := sending(t)
	s.cautions["move"] = true
	if got := s.use(t, 1, "move", who("Ossara")); !strings.Contains(got, "anyway") {
		t.Errorf("nobody told the GM that it could insist: %q", got)
	}
	s.use(t, 1, "narrate", to("Ossara"))
	s.use(t, 1, "hand_over", m{})
	if got := s.use(t, 2, "go_on", m{"anyway": true}); strings.Contains(got, "still not done") {
		t.Errorf("insisting answered %q", got)
	}
	s.did(t, "move Ossara", "narrate Ossara", "hand_over")
}

// Something for people elsewhere goes ahead without what was refused being forgotten.
func TestWhatWasRefusedIsntForgottenForWhatIsDoneElsewhere(t *testing.T) {
	s := sending(t, placedAt("lasinne", "the well"))
	s.cautions["narrate"] = true
	s.use(t, 1, "narrate", to("Ossara"))
	s.use(t, 1, "narrate", to("Lasinne"))
	s.use(t, 1, "cue", who("Lasinne"))
	s.use(t, 1, "hand_over", m{})
	if !s.table.turn.unsaid {
		t.Error("nothing remembers that Ossara heard nothing")
	}
	s.did(t, "narrate Lasinne")
	s.use(t, 2, "go_on", m{"anyway": true})
	s.did(t, "narrate Lasinne", "narrate Ossara", "cue Lasinne", "hand_over")
}

func TestWhatWasRefusedForGoodCantBeInsistedOn(t *testing.T) {
	s := sending(t)
	s.refuses["move"] = true
	if got := s.use(t, 1, "move", who("Ossara")); strings.Contains(got, "anyway") {
		t.Errorf("the GM was told that it could insist: %q", got)
	}
	s.use(t, 1, "narrate", to("Ossara"))
	if got := s.use(t, 2, "go_on", m{"anyway": true}); !strings.Contains(got, "move (Ossara) can't be done as it was") {
		t.Errorf("insisting answered %q", got)
	}
	if got := s.use(t, 3, "go_on", m{}); !strings.Contains(got, "move (Ossara): still not done") || !strings.Contains(got, "narrate (Ossara): Done.") {
		t.Errorf("going on without it answered %q", got)
	}
	s.did(t, "narrate Ossara")
}
