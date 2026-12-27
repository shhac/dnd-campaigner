package campaign

import "testing"

func TestMoneyInWords(t *testing.T) {
	kerrow := Money{{"crown": 100, "bit": 10, "penny": 1}, {"trade token": 1}}
	for words, want := range map[string]Sum{
		"2 crowns, 3 bits and a penny": {"penny", 231}, "Three Bits": {"penny", 30}, "an old bit": {}, "12 pennies": {"penny", 12},
		"4 trade tokens": {"trade token", 4}, "a crown and a trade token": {}, "the brass key": {}, "0 bits": {}, "crown": {}, "": {},
		"the forty bits": {"penny", 400}, "Twenty-one pennies Wren left on the step": {"penny", 21}, "ten bits of string": {}, "3 crown jewels": {}, "a bit part": {},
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

func TestHowMuchMoneySomebodyIsToldOf(t *testing.T) {
	kerrow := Money{{"crown": 100, "bit": 10, "penny": 1}, {"trade token": 1}}
	for text, enough := range map[string]bool{
		"Forty bits lie on the step.": true, "She counts out 4 crowns.": true, "There's 3 crowns, 10 bits there.": true, "Three crowns and ten bits.": true,
		"Thirty-nine bits.": false, "Thirty bits for you. Ten bits for me.": false, "Forty trade tokens.": false, "Forty bitter men.": false, "A purse.": false,
	} {
		if got := kerrow.Telling(Sum{"penny", 400})(text); got != enough {
			t.Errorf("%q speaks of 4 crowns or more: %v", text, got)
		}
	}
}
