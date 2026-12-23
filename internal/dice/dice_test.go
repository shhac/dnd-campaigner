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
