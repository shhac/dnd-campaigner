package art

// Moment is something that happened in a game and is worth a picture: what could
// be seen of it, by the people it's drawn for.
type Moment struct {
	What  string
	Who   []Sitter
	Place string // a picture of where it was, if there is one
	Like  string // what it's like there, for when there isn't
	Light string
}

// Sitter is somebody in it.
type Sitter struct {
	Name    string // whatever What calls them
	Picture string // how they looked, if they have been drawn
	Looks   string // the same in words
	Clad    string // what they had on, if the picture doesn't show it
}
