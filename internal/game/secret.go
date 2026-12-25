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
	Over   bool   `json:"over,omitempty"`   // it doesn't matter who knows any more
}

// Keeping is how often somebody outside the party has nearly told a secret.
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
	now.What = added(was.What, s.What)
	for _, f := range []struct{ now, was *string }{{&now.Learnt, &was.Learnt}, {&now.Why, &was.Why}, {&now.Above, &was.Above}, {&now.Knows, &was.Knows}, {&now.Would, &was.Would}} {
		if *f.now == "" {
			*f.now = *f.was
		}
	}
	changed := slices.Clone(all)
	changed[i] = now
	return changed
}

// added is a secret with more to it. Somebody who adds to one writes only what's
// new, and what they knew already has to stay.
func added(was, more string) string {
	was, more = strings.TrimSpace(was), strings.TrimSpace(more)
	if was == "" || strings.Contains(more, was) {
		return more
	}
	if strings.Contains(was, more) {
		return was
	}
	return was + " " + more
}

// SameSecret is whether two names are of one secret.
func SameSecret(a, b string) bool { return secretKey(a) == secretKey(b) }

func secretKey(name string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(name), "“”\"'."))
}

// Out is who has learnt one of somebody's secrets in play.
func (s State) Out(owner, name string) []string { return s.Told[owner][secretKey(name)] }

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

// loosen lets everybody try again to say what they couldn't.
func (s *State) loosen() {
	for id, was := range s.Keepings {
		s.Keepings[id] = Keeping{Failed: was.Failed}
	}
}

// Privately is what a private moment was: a roll, or something they decided.
func Privately(e Event) string {
	if e.Roll == nil {
		return "a private choice"
	}
	return "a private roll"
}
