package game

import "strings"

// Fitting is what the picture of somebody in some clothes is kept by.
func Fitting(id, clad string) string { return id + "\n" + strings.ToLower(clad) }

// fitted has people shown in clothes that have been drawn, if they still have
// them on, and whenever they put them on again.
func (s *State) fitted(e Event) {
	for _, id := range e.Who {
		s.Fitted[Fitting(id, e.Clad)] = e.Look
		if strings.EqualFold(s.Clad[id], e.Clad) {
			s.Wearing[id] = e.Look
		}
	}
}
