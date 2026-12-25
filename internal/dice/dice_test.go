package dice

import "testing"

func fixed(values ...int) Roller {
	i := -1
	return func(int) int { i++; return values[i%len(values)] }
}

func TestRoll(t *testing.T) {
	for _, c := range []struct {
		expr  string
		dice  []int
		total int
		shown string
	}{
		{"2d6+3", []int{4, 5}, 12, "2d6+3"},
		{"d8", []int{7}, 7, "1d8"},
		{"4d6kh3", []int{1, 6, 5, 4}, 15, "4d6kh3"},
		{"4d6k3", []int{1, 6, 5, 4}, 15, "4d6kh3"},
		{"2d20kl1 - 1", []int{18, 3}, 2, "2d20kl1-1"},
	} {
		got, err := fixed(c.dice...).Roll(c.expr)
		if err != nil || got.Total != c.total || got.Expr != c.shown {
			t.Errorf("%s = %v, %v; want %s: %d", c.expr, got, err, c.shown, c.total)
		}
	}
}

func TestRollRefusesNonsense(t *testing.T) {
	for _, expr := range []string{"", "20", "d1", "0d6", "101d6", "2d6kh3", "1d6+1d4", "99999999999999999999d6"} {
		if got, err := Roller(Fair).Roll(expr); err == nil {
			t.Errorf("%q rolled %v", expr, got)
		}
	}
}

func TestD20Modes(t *testing.T) {
	for mode, want := range map[Mode]int{Normal: 7, Advantage: 20, Disadvantage: 7} {
		if got := fixed(5, 18).D20(2, mode); got.Total != want {
			t.Errorf("%s: %v, want %d", mode, got, want)
		}
	}
}

func TestFairCoversTheDie(t *testing.T) {
	seen := map[int]bool{}
	for range 5000 {
		seen[Fair(20)] = true
	}
	if len(seen) != 20 || !seen[1] || !seen[20] {
		t.Errorf("saw %d faces", len(seen))
	}
}

func TestAnAttackThatIsHindered(t *testing.T) {
	next := func(all ...int) Roller {
		return func(int) int { n := all[0]; all = all[1:]; return n }
	}
	for why, c := range map[string]struct {
		mode  Mode
		dice  []int
		total int
		after Mode
	}{
		"a second one is thrown, and it's worse":   {Normal, []int{15, 4}, 7, Disadvantage},
		"a second one is thrown, and it's better":  {Normal, []int{4, 15}, 7, Disadvantage},
		"an advantage is lost, and with it a 19":   {Advantage, []int{3, 19}, 6, Normal},
		"an advantage is lost, and it was no help": {Advantage, []int{19, 3}, 22, Normal},
	} {
		r := next(c.dice...)
		got := r.Hinder(r.D20(3, c.mode))
		if got.Total != c.total || got.Mode() != c.after || got.Modifier != 3 {
			t.Errorf("%s: %+v", why, got)
		}
	}
	less := next(12).D20(3, Normal).Plus(-5)
	if less.Total != 10 || less.Expr != "1d20-2" {
		t.Errorf("five less: %+v", less)
	}
	for text, want := range map[string]string{"1d6+2": "2d6+2", "d8": "2d8", "4d6kh3": "8d6kh6", "4": "4"} {
		if got := Twice(text); got != want {
			t.Errorf("%s twice is %s, want %s", text, got, want)
		}
	}
	if Most("1d10+2") != 12 || Most("4d6kh3") != 18 {
		t.Error("the most a roll can come to")
	}
}
