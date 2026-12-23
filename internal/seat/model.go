package seat

import (
	"fmt"
	"strings"
)

// Model is which AI sits in a seat.
type Model struct{ Engine, Name string }

// ParseModel reads "engine:model", such as "claude:opus".
func ParseModel(text string) (Model, error) {
	engine, name, ok := strings.Cut(text, ":")
	if !ok || name == "" || (engine != "claude" && engine != "codex") {
		return Model{}, fmt.Errorf("%q isn't a model. Write it as claude:MODEL or codex:MODEL, such as claude:opus", text)
	}
	return Model{Engine: engine, Name: name}, nil
}

func (m Model) String() string { return m.Engine + ":" + m.Name }
