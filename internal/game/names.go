package game

import "slices"

// Names is what people call someone outside the party: what everybody would, and
// what anyone who has been told a name would instead. Being called something new
// by the GM, as someone in disguise might be, starts that again.
func Names(events []Event, id string) (called string, told map[string]string) {
	told = map[string]string{}
	for _, e := range events {
		switch {
		case e.Kind == Enter && slices.Contains(e.Who, id):
			if e.Voice != called {
				clear(told)
			}
			called = e.Voice
		case e.Kind == Speech && e.Actor == id && e.Name != "":
			for _, listener := range e.SeenBy {
				told[listener] = e.Name
			}
		}
	}
	return called, told
}

// Called is what a witness knows whoever did this as, if they are outside the
// party.
func (e Event) Called(by string) string {
	if name := e.Told[by]; name != "" {
		return name
	}
	return e.Voice
}

// What a name can be the name of.
const (
	Person = "person"
	Place  = "place"
)

// Name is a name and what it names. Is is empty when that is neither a person nor
// a place.
type Name struct {
	Name string `json:"name"`
	Is   string `json:"is,omitempty"`
}
