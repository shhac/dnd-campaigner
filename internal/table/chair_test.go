package table

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestSeatsCanBeCheckedBeforeThereIsAGame(t *testing.T) {
	c, err := campaign.Load("../../campaigns/the-ember-tithe")
	if err != nil {
		t.Fatal(err)
	}
	specs := New(Config{Campaign: c, Settings: game.DefaultSettings()}).Specs()
	if len(specs) != 3 {
		t.Errorf("%d kinds of seat, not three", len(specs))
	}
	for who, spec := range specs {
		if spec.Instructions == "" || len(spec.Tools) == 0 {
			t.Errorf("the seat for %s has no instructions or no tools", who)
		}
	}
}
