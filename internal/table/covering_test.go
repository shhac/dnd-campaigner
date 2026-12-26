package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/campaign"
	"github.com/shhac/dnd-campaigner/internal/dice"
	"github.com/shhac/dnd-campaigner/internal/game"
)

func rolled(t *testing.T, total int) *dice.Result {
	t.Helper()
	r, err := dice.Roller(func(int) int { return total }).Roll("1d20")
	if err != nil {
		t.Fatal(err)
	}
	return &r
}

func fallen(use call) {
	use("hurt", m{"who": "Drakkenne", "dice": "1", "from": "a fall", "to": []string{"everyone"}})
}

// Ossara has an armour class of 10, and Drakkenne of 13.
func TestAnybodyCanStepInTheWay(t *testing.T) {
	for why, c := range map[string]struct {
		rolls    []int
		reaction map[string]campaign.Reaction
		need     int
		hurt     []int
		says     string
	}{
		"it lands on them instead":         {[]int{9, 3}, nil, 10, []int{-1, -5}, "It catches Ossara."},
		"their friend's guard is no help":  {[]int{12, 3}, map[string]campaign.Reaction{"drakkenne": {Name: "Ward", Does: game.Raise, Plus: 4, Own: true}}, 10, []int{-1, -5}, "It catches Ossara."},
		"nor is their friend's thick skin": {[]int{12, 3}, map[string]campaign.Reaction{"drakkenne": softened}, 10, []int{-1, -5}, "It catches Ossara."},
	} {
		var asked []string
		p := fight{reactions: c.reaction, rolls: append([]int{}, c.rolls...), next: []string{"Lasinne"}, until: 2,
			brace: func(who, told string, use call) {
				asked = append(asked, who)
				if who == "Ossara" {
					use("react", m{"with": "step in the way", "how": "Ossara gets between them."})
					return
				}
				use("pass", m{})
			},
			gm: onThe(1, func(use call) { fallen(use); use("strike", strike("Drakkenne", nil)) })}.play(t)
		rolls, hurt := p.thrown()
		if len(rolls) != 1 || !slices.Equal(rolls[0].Who, []string{"ossara"}) || rolls[0].Need != c.need || rolls[0].Outcome != c.says || !slices.Equal(hurt, c.hurt) {
			t.Errorf("%s: asked %q, %+v, %v", why, asked, rolls, hurt)
		}
		if p.state().Bodies["ossara"].Points.Change != -5 {
			t.Errorf("%s: the harm isn't Ossara's: %+v", why, p.state().Bodies)
		}
		if again := p.told[game.GM][1]; !strings.Contains(again, "It catches Ossara") {
			t.Errorf("%s: the GM was told %q", why, again)
		}
	}
}

// What the one it was for did for themselves is spent, and protects nobody else.
func TestAGuardDoesNotGoToWhoeverStepsIn(t *testing.T) {
	coming := game.Event{Seq: 1, Kind: game.Struck, Actor: game.GM, Who: []string{"ana"}, Need: 13, Attack: true, Roll: rolled(t, 15), Strike: &game.Strike{}}
	s := game.Replay([]game.Event{coming,
		{Kind: game.Reacted, Actor: "ana", Effect: game.Raise, Need: 5, Of: 1},
		{Kind: game.Reacted, Actor: "ana", Effect: game.Reduce, Roll: rolled(t, 4), Of: 1},
		{Kind: game.Reacted, Actor: "cy", Effect: game.Lower, Roll: rolled(t, 2), Of: 1},
		{Kind: game.Reacted, Actor: "bo", Effect: game.Cover, Who: []string{"bo"}, Need: 12, Of: 1},
		{Kind: game.Reacted, Actor: "di", Effect: game.Reduce, Roll: rolled(t, 3), Of: 1}})
	after, less := s.Blow.Comes()
	if !slices.Equal(after.Who, []string{"bo"}) || after.Need != 12 || after.Roll.Total != 13 || less != 3 || !after.Made() {
		t.Errorf("it comes at %q, needing %d with %d, for %d less", after.Who, after.Need, after.Roll.Total, less)
	}
}

func TestNobodyIsAskedToStepInWhoCouldNot(t *testing.T) {
	for why, first := range map[string]func(use call){
		"nobody looks hurt": func(call) {},
		"they're held fast": func(use call) {
			fallen(use)
			for _, who := range []string{"Ossara", "Lasinne", "Verdakho"} {
				use("condition", m{"who": who, "condition": game.Restrained, "turns": 9})
			}
		},
	} {
		fight{next: []string{"Lasinne"}, until: 2,
			brace: func(who, _ string, _ call) { t.Errorf("%s: %s was asked", why, who) },
			gm: onThe(1, func(use call) {
				first(use)
				if got := use("strike", strike("Drakkenne", nil)); !strings.Contains(got, "needing") {
					t.Errorf("%s: %s", why, got)
				}
			})}.play(t)
	}
}

// One attack goes for one person, and only two in a row wait for anybody who isn't
// trained to do something about them.
func TestSteppingInDoesNotGoOnForEver(t *testing.T) {
	asked := map[string]int{}
	p := fight{next: []string{"Lasinne"}, until: 4,
		brace: func(who, _ string, use call) {
			asked[who]++
			if who != "Ossara" || !strings.HasPrefix(use("react", m{"with": "Step in the way"}), "Done.") {
				use("pass", m{})
			}
		},
		gm: func(turn int, _ string, use call) {
			if turn == 1 {
				fallen(use)
			}
			if turn < 4 {
				use("strike", strike("Drakkenne", m{"damage": "1"}))
			}
		}}.play(t)
	rolls, _ := p.thrown()
	if len(rolls) != 3 || !slices.Equal(rolls[0].Who, []string{"ossara"}) || !slices.Equal(rolls[1].Who, []string{"drakkenne"}) || asked["Ossara"] != 1 || asked["Lasinne"] > 2 {
		t.Errorf("asked %v, and %+v", asked, rolls)
	}
}
