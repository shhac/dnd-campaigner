package campaign

import (
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestTheHourInWords(t *testing.T) {
	when := Time{Weekday: "Saturday", Day: 3, Hour: "7:05"}
	if err := when.settle(); err != nil {
		t.Fatal(err)
	}
	if said := when.Say(when.Opens()); said != "Saturday, 7:05" {
		t.Errorf("said %q", said)
	}
	if said := when.Dated(when.Opens() + 2*game.DayLong + 14*game.Hour); said != "Monday, day 5, 21:05" {
		t.Errorf("said %q", said)
	}
}

func TestNightFallsWhereItDoes(t *testing.T) {
	for _, c := range []struct {
		dark  []string
		hour  int
		light string
	}{
		{nil, 12, game.Day}, {nil, 19, game.Night}, {nil, 5, game.Night}, {nil, 6, game.Day},
		{[]string{"1:00", "3:00"}, 0, game.Day}, {[]string{"1:00", "3:00"}, 2, game.Night}, {[]string{"1:00", "3:00"}, 3, game.Day},
	} {
		when := Time{Dark: c.dark}
		if err := when.settle(); err != nil {
			t.Fatal(err)
		}
		if light := when.Light(5*game.DayLong + c.hour*game.Hour); light != c.light {
			t.Errorf("at %d with %v it's %s", c.hour, c.dark, light)
		}
	}
}

func TestTimesThatMakeNoSense(t *testing.T) {
	for _, when := range []Time{
		{Hour: "24:00"}, {Hour: "noon"}, {Dark: []string{"19:00"}}, {Dark: []string{"19:00", "dawn"}}, {Weekday: "Someday"}, {Day: -1},
		{Coming: []Coming{{What: "x", Day: 1, Hour: "8:00"}}}, {Coming: []Coming{{Day: 2, Hour: "8:00"}}}, {Coming: []Coming{{What: "x", Day: 2}}},
	} {
		if when.settle() == nil {
			t.Errorf("%+v was allowed", when)
		}
	}
}
