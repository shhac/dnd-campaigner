package campaign

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const (
	secretsHeading = "Secrets"
	// DefaultHold is what a d20 has to reach before somebody can tell a secret.
	DefaultHold = 15
)

// Secrets is what somebody keeps to themselves as play begins. In the prologue
// it's too early for whatever their page says.
func (c *Campaign) Secrets(id string, past game.Past) []game.Secret {
	if m, ok := c.Character(id); ok {
		if c.inPrologue(id, past) {
			return nil
		}
		return m.Sheet.Secrets
	}
	inner, _ := game.InCast(id)
	i := slices.IndexFunc(c.Cast, func(p Person) bool { return p.ID == inner })
	if i < 0 || past == game.Telling {
		return nil
	}
	return c.Cast[i].secrets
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
	s := game.Secret{Name: name, Hold: DefaultHold}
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
		case field == "Hold":
			hold, err := strconv.Atoi(value)
			if err != nil || hold < 1 || hold > 20 {
				return s, fmt.Errorf("needs a Hold from 1 to 20, not %q", value)
			}
			s.Hold = hold
		case fields[field] == nil:
			return s, fmt.Errorf("has %s, which isn't one of What, Learnt, Why, Above all, Knows, Would tell and Hold", field)
		default:
			*fields[field] = value
		}
	}
	if s.What == "" || s.Why == "" {
		return s, fmt.Errorf("needs What it is, and Why it's a secret")
	}
	return s, nil
}
