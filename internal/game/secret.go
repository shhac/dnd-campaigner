package game

import (
	"slices"
	"strings"
)

// Secret is something a person keeps from others.
type Secret struct {
	Name   string `json:"name"`             // a few words they'd think of it by
	What   string `json:"what,omitempty"`   // the thing itself
	Learnt string `json:"learnt,omitempty"` // how they came by it
	Why    string `json:"why,omitempty"`    // why it's a secret
	Above  string `json:"above,omitempty"`  // who mustn't know it most of all, and why
	Knows  string `json:"knows,omitempty"`  // who knew it before play
	Would  string `json:"would,omitempty"`  // what might bring it out of them
	Hold   int    `json:"hold,omitempty"`   // what a d20 has to reach before they can tell it
	Over   bool   `json:"over,omitempty"`   // it doesn't matter who knows any more
}

// Keeping is how hard somebody has lately tried to tell a secret.
type Keeping struct {
	Failed int  // how many times they couldn't
	Shut   bool // they already couldn't in this scene
}

// With is a list of secrets with one added, or changed where it says something
// new about one that was there.
func With(all []Secret, s Secret) []Secret {
	i := slices.IndexFunc(all, func(k Secret) bool { return SameSecret(k.Name, s.Name) })
	if i < 0 {
		return append(slices.Clone(all), s)
	}
	was, now := all[i], s
	now.Name = was.Name
	for _, f := range []struct{ now, was *string }{{&now.What, &was.What}, {&now.Learnt, &was.Learnt}, {&now.Why, &was.Why}, {&now.Above, &was.Above}, {&now.Knows, &was.Knows}, {&now.Would, &was.Would}} {
		if *f.now == "" {
			*f.now = *f.was
		}
	}
	if now.Hold == 0 {
		now.Hold = was.Hold
	}
	changed := slices.Clone(all)
	changed[i] = now
	return changed
}

// SameSecret is whether two names are of one secret.
func SameSecret(a, b string) bool { return secretKey(a) == secretKey(b) }

func secretKey(name string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(name), "“”\"'."))
}

// Out is who has learnt one of somebody's secrets in play.
func (s State) Out(owner, name string) []string { return s.Told[owner][secretKey(name)] }

// Kept is how telling a secret has gone.
func (s State) Kept(owner, name string) Keeping { return s.Keepings[owner][secretKey(name)] }

func (s *State) learn(owner string, names, who []string) {
	if s.Told[owner] == nil {
		s.Told[owner] = map[string][]string{}
	}
	for _, name := range names {
		k := secretKey(name)
		for _, id := range who {
			if !slices.Contains(s.Told[owner][k], id) {
				s.Told[owner][k] = append(slices.Clone(s.Told[owner][k]), id)
			}
		}
	}
}

func (s *State) heldBack(owner string, names []string) {
	if s.Keepings[owner] == nil {
		s.Keepings[owner] = map[string]Keeping{}
	}
	for _, name := range names {
		was := s.Keepings[owner][secretKey(name)]
		s.Keepings[owner][secretKey(name)] = Keeping{Failed: was.Failed + 1, Shut: true}
	}
}

// loosen lets everybody try again to say what they couldn't.
func (s *State) loosen() {
	for _, theirs := range s.Keepings {
		for k, was := range theirs {
			theirs[k] = Keeping{Failed: was.Failed}
		}
	}
}
