package campaign

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const secretsHeading = "Secrets"

// Secrets is what one of the party keeps to themselves as play begins. In the
// prologue it's too early for whatever their sheet says.
func (c *Campaign) Secrets(id string, past game.Past) []game.Secret {
	m, ok := c.Character(id)
	if !ok || c.inPrologue(id, past) {
		return nil
	}
	return m.Sheet.Secrets
}

// parseSecrets reads the Secrets section, which has a heading for each.
func parseSecrets(text string) ([]game.Secret, error) {
	var all []game.Secret
	for i, part := range strings.Split("\n"+section(text, secretsHeading), "\n### ") {
		if i == 0 {
			continue
		}
		name, body, _ := strings.Cut(part, "\n")
		s, err := parseSecret(strings.TrimSpace(name), body)
		if err != nil {
			return nil, fmt.Errorf("in %s, %q %w", secretsHeading, s.Name, err)
		}
		if slices.ContainsFunc(all, func(other game.Secret) bool { return game.SameSecret(other.Name, s.Name) }) {
			return nil, fmt.Errorf("in %s, %q is there twice", secretsHeading, s.Name)
		}
		all = append(all, s)
	}
	return all, nil
}

func parseSecret(name, body string) (game.Secret, error) {
	s := game.Secret{Name: name}
	fields := map[string]*string{"What": &s.What, "Learnt": &s.Learnt, "Why": &s.Why, "Above all": &s.Above, "Knows": &s.Knows, "Would tell": &s.Would}
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		field, value, ok := strings.Cut(strings.TrimPrefix(line, "- **"), "**: ")
		switch {
		case !ok:
			return s, fmt.Errorf("has a line that isn't like \"- **Why**: …\": %s", line)
		case fields[field] == nil:
			return s, fmt.Errorf("has %s, which isn't one of What, Learnt, Why, Above all, Knows and Would tell", field)
		default:
			*fields[field] = value
		}
	}
	if s.What == "" || s.Why == "" {
		return s, fmt.Errorf("needs What it is, and Why it's a secret")
	}
	return s, nil
}
