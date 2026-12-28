package table

import (
	"strings"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/seat"
)

// This file has what people make be theirs, so that somebody who has written something
// out can hand it over.

func makingField() seat.Field {
	return seat.Maybe(seat.Brief("makes", maxThing, "Only when this finishes making something that could be kept or handed over, such as \"the painted sign\": what it is. It's yours from then on."))
}

// making is what somebody has just made, or says why it can't be that.
func (t *Table) making(id, what string) (*game.Exchange, error) {
	name := game.Bare(what)
	if name == "" {
		return nil, nil
	}
	if tooLong(name, maxThing) {
		return nil, seat.Refuse("Say in makes what it is, in a few words.")
	}
	if _, money := t.Campaign.Money.Read(name); money {
		return nil, seat.Refuse("Nobody can make money. Leave out makes, and if it's false, say so in its name.")
	}
	if had, has := t.state().Holds(id, name); has && strings.EqualFold(had.Name, name) {
		return nil, nil // they've gone on with what they had
	}
	return &game.Exchange{To: id, Thing: game.Thing{Name: name}, Made: true}, nil
}

// made has whoever saw it made know who has it.
func (t *Table) made(id string, x *game.Exchange, seen []string) error {
	if x == nil {
		return nil
	}
	_, err := t.write(t.voiced(game.Event{Kind: game.Hand, Actor: id, Exchange: x, SeenBy: seen}))
	return err
}
