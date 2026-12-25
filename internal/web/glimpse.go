package web

import (
	"slices"
	"strings"
	"time"

	"github.com/shhac/dnd-campaigner/internal/art"
	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

// This file says where a saved game was left. It's worked out as the page itself
// would be, for the same eyes and no further than they had read, so a menu can't
// say more than the page did.

// maxWords is how much of the last thing told fits on a card.
const maxWords = 180

// Saved is a game that could be picked up again.
type Saved struct {
	game.Game
	Events []game.Event
	// Left is where it was left, if that's known.
	Left *game.Bookmark
}

// card is a saved game, as a menu is told of it.
type card struct {
	ID       string    `json:"id"`
	Sessions int       `json:"sessions"`
	Between  bool      `json:"between,omitempty"` // the last session is over
	Played   time.Time `json:"played"`
	Away     bool      `json:"away,omitempty"`
	Copy     bool      `json:"copy,omitempty"` // it went back to an earlier session of another
	// As is whoever was looked through, and Playing whether they were played.
	As      string `json:"as,omitempty"`
	Colour  string `json:"colour,omitempty"`
	Playing bool   `json:"playing,omitempty"`
	stop
	Drawn bool   `json:"drawn,omitempty"` // there's a picture of the place
	Said  string `json:"said,omitempty"`
	// Ends is where each earlier session stopped, to go back to.
	Ends     []stop        `json:"ends,omitempty"`
	Settings game.Settings `json:"settings"`

	picture string
}

// stop is where and when somebody stopped.
type stop struct {
	Place string `json:"place,omitempty"`
	Hour  string `json:"hour,omitempty"`
}

func glimpse(s Saved, c *campaign.Campaign, l *look) card {
	k := card{ID: s.ID, Away: s.Away, Copy: s.From != "", Settings: s.Settings, Played: s.Created}
	if n := len(s.Events); n > 0 {
		k.Played = s.Events[n-1].At
	}
	ends := game.Ends(s.Events)
	if s.Left == nil { // nobody knows what they've seen
		k.Sessions, k.Ends = len(ends)+1, make([]stop, len(ends))
		return k
	}
	read := s.Events[:min(s.Left.Read, len(s.Events))]
	v := newView(Viewer{As: s.Left.As, Private: s.Left.Private}, c, l)
	if who, ok := c.Character(s.Left.As); ok {
		k.As, k.Colour, k.Playing = who.Name, l.party[who.ID], s.Left.Playing
	}
	for _, e := range read {
		v.take(e)
		if slices.Contains(ends, e.Seq) {
			k.Ends = append(k.Ends, v.stops())
		}
	}
	k.Sessions, k.Between = v.state.Sessions, v.state.Sessions > 0 && !v.state.Open
	k.stop, k.Said = v.stops(), v.lastTold()
	k.picture = v.backdrops[v.stage.Picture]
	k.Drawn = k.picture != ""
	return k
}

func (v *view) stops() stop {
	place := []rune(v.placeName(v.stage.Place))
	if len(place) > 0 {
		place[0] = []rune(strings.ToUpper(string(place[:1])))[0]
	}
	return stop{Place: string(place), Hour: v.stage.Hour}
}

// lastTold is the end of the last thing the GM told this viewer of the story.
func (v *view) lastTold() string {
	for _, l := range slices.Backward(v.lines) {
		if l.Kind != game.Narration {
			continue
		}
		var all strings.Builder
		for _, s := range l.Text {
			all.WriteString(s.Text)
		}
		return tail(strings.Join(strings.Fields(all.String()), " "), maxWords)
	}
	return ""
}

// tail is as many of a text's last sentences as fit, or its end if none does.
func tail(text string, room int) string {
	all := []rune(text)
	if len(all) <= room {
		return text
	}
	end := string(all[len(all)-room:])
	for i, r := range end {
		if strings.ContainsRune(".!?”", r) && strings.HasPrefix(end[i+len(string(r)):], " ") {
			return strings.TrimSpace(end[i+len(string(r)):])
		}
	}
	_, rest, _ := strings.Cut(end, " ")
	return "…" + rest
}

// introduced is one of those a story starts with, before anybody has read any.
type introduced struct {
	Name   string    `json:"name"`
	Line   string    `json:"line,omitempty"`
	Colour string    `json:"colour"`
	Head   *art.Head `json:"head,omitempty"` // if they've been drawn

	picture string
}

func introduce(c *campaign.Campaign, l *look) []introduced {
	var all []introduced
	for _, id := range c.Starting {
		who, ok := c.Character(id)
		if !ok {
			continue
		}
		one := introduced{Name: who.Name, Line: c.Cover.Lines[id], Colour: l.party[id]}
		if drawn, ok := l.gallery.Of(id, art.Usual, art.Neutral); ok {
			one.Head, one.picture = &drawn.Head, drawn.File
		}
		all = append(all, one)
	}
	return all
}
