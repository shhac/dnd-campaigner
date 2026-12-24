package campaign

import "testing"

func TestMoneyInWords(t *testing.T) {
	kerrow := Money{{"crown": 100, "bit": 10, "penny": 1}, {"trade token": 1}}
	for words, want := range map[string]Sum{
		"2 crowns, 3 bits and a penny": {"penny", 231}, "Three Bits": {"penny", 30}, "an old bit": {}, "12 pennies": {"penny", 12},
		"4 trade tokens": {"trade token", 4}, "a crown and a trade token": {}, "the brass key": {}, "0 bits": {}, "crown": {}, "": {},
	} {
		got, ok := kerrow.Read(words)
		if ok != (want != Sum{}) || (ok && got != want) {
			t.Errorf("%q is %+v, %v", words, got, ok)
		}
	}
	if said := kerrow.Say(Sum{"penny", 211}); said != "2 crowns, 1 bit, 1 penny" {
		t.Errorf("said %q", said)
	}
}

func TestASheetSaysWhatMoneyTheyStartWith(t *testing.T) {
	for line, want := range map[string]int{
		"5 gp, 3 sp (hidden in a boot). She had more once": 530, "None. He's broke.": 0, "": 0,
	} {
		purse, err := ordinary.begins("# X\n\n### Currency\n" + line + "\n")
		if err != nil || purse["cp"] != want {
			t.Errorf("%q gives %v, %v", line, purse, err)
		}
	}
	if _, err := ordinary.begins("# X\n\n### Currency\nA few coins\n"); err == nil {
		t.Error("nobody said the money couldn't be counted")
	}
}
