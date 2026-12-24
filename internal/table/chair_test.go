package table

import (
	"strings"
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

func TestTheOwnerDecidesWhetherToFadeToBlack(t *testing.T) {
	for _, fade := range []bool{true, false} {
		settings := game.DefaultSettings()
		settings.FadeToBlack = fade
		for who, spec := range New(Config{Campaign: straightIn(t), Settings: settings}).Specs() {
			if strings.Contains(strings.ToLower(spec.Instructions), "fade to black in this session") != fade {
				t.Errorf("fade to black is %v, and %s wasn't told so", fade, who)
			}
		}
	}
}
