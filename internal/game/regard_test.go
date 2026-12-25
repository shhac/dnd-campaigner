package game

import (
	"slices"
	"testing"
)

func TestAddingToASecretKeepsWhatWasThere(t *testing.T) {
	all := With(nil, Secret{Name: "The ring", What: "It isn't his.", Why: "He'd want it back."})
	all = With(all, Secret{Name: "the ring", What: "It was a gift."})
	if want := (Secret{Name: "The ring", What: "It isn't his. It was a gift.", Why: "He'd want it back."}); len(all) != 1 || all[0] != want {
		t.Errorf("%+v", all)
	}
	all = With(all, Secret{Name: "The ring", What: "It isn't his.", Why: "He asked me."})
	if all[0].What != "It isn't his. It was a gift." || all[0].Why != "He asked me." {
		t.Errorf("%+v", all)
	}
}

func TestThingsAreCountedBetweenPeopleWhoeverBeganThem(t *testing.T) {
	s := Begin()
	for i, e := range []Event{
		{Who: []string{"ossara"}, To: []string{"lasinne"}, Text: "kissed", Together: true, When: 10},
		{Who: []string{"lasinne"}, To: []string{"ossara"}, Text: "kissed", Together: true, When: 30},
		{Who: []string{"ossara"}, To: []string{"lasinne"}, Text: "lied to"},
		{Who: []string{"lasinne"}, To: []string{"ossara"}, Text: "lied to"},
		{Who: []string{"lasinne"}, Text: "sang"},
		{Who: []string{"ossara"}, To: []string{"verdakho"}, Text: "kissed", Together: true},
		{Closed: true, Settle: 40},
	} {
		e.Seq, e.Kind = i+1, Counted
		s.Apply(e)
	}
	call := func(id string) string {
		return map[string]string{"ossara": "you"}[id] + map[string]string{"lasinne": "Lasinne"}[id]
	}
	var said []string
	for _, r := range s.Between("ossara", "lasinne") {
		said = append(said, r.Says(call))
	}
	slices.Sort(said)
	if want := []string{"Lasinne lied to you, once", "Lasinne sang, once", "You kissed Lasinne, twice", "You lied to Lasinne, once"}; !slices.Equal(said, want) {
		t.Errorf("%q", said)
	}
	if alone := s.Between("lasinne", "lasinne"); len(alone) != 1 || alone[0].What != "sang" {
		t.Errorf("alone: %+v", alone)
	}
	for me, want := range map[string]int{"verdakho": 2, "": 2} { // who only watched
		seen := s.Between(me, "lasinne")
		if i := slices.IndexFunc(seen, func(r Repeated) bool { return r.What == "kissed" }); i < 0 || seen[i].Times != want || seen[i].By != "lasinne" {
			t.Errorf("%q saw %+v", me, seen)
		}
	}
	if s.Counted != 40 {
		t.Errorf("counted up to %d", s.Counted)
	}
}
