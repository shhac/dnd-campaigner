package game

import "testing"

func TestSomethingLostCanComeBack(t *testing.T) {
	s := Begin()
	lost := Exchange{Thing: Thing{Name: "long file"}, From: "bo"}
	s.Apply(Event{Kind: Hand, Exchange: &lost})
	if !s.Parted("bo", "the file") || s.Parted("bo", "hammer") {
		t.Errorf("Bo has lost %v", s.Parting["bo"])
	}
	s.Apply(Event{Kind: Hand, Exchange: &Exchange{Thing: Thing{Name: "Long file"}, To: "bo"}})
	if _, has := s.Holds("bo", "his long file"); !has || s.Parted("bo", "long file") {
		t.Errorf("Bo has %v, and has lost %v", s.Things["bo"], s.Parting["bo"])
	}
}

func TestAnExchangeInWords(t *testing.T) {
	name := func(id string) string { return map[string]string{"bo": "Bo", "di": "Di"}[id] }
	key := Thing{Name: "brass key"}
	for _, c := range []struct {
		x       Exchange
		noticed bool
		want    string
	}{
		{Exchange{Thing: key, From: "bo", To: "di"}, true, "Bo gives Di the brass key"},
		{Exchange{Thing: key, From: "bo", To: "di"}, false, "Di takes the brass key from Bo"},
		{Exchange{Thing: key, To: "di"}, true, "Di gets the brass key"},
		{Exchange{Thing: Thing{Name: "2 crowns"}, Coin: "penny", From: "bo"}, true, "Bo parts with 2 crowns"},
		{Exchange{Thing: key, From: "bo", Missed: true}, true, "Bo finds the brass key gone"},
		{Exchange{Thing: Thing{Name: "money"}, Coin: "penny", From: "bo", Missed: true}, true, "Bo finds money gone"},
	} {
		if who, how := c.x.How(name, c.noticed); who+" "+how != c.want {
			t.Errorf("%q, not %q", who+" "+how, c.want)
		}
	}
}
