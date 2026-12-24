package campaign

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"

	"github.com/shhac/dnd-campaigner/internal/game"
)

// Time is when a story opens, when it gets dark there, and what is already on
// its way.
type Time struct {
	Day     int      `json:"day"`     // the number of the day it opens, usually 1
	Weekday string   `json:"weekday"` // which one that is, if the world has weeks like ours
	Hour    string   `json:"hour"`
	Dark    []string `json:"dark"` // when night falls, and when it ends
	Coming  []Coming `json:"coming"`

	opens, dusk, dawn int
}

// Coming is something that will happen unless somebody stops it, or that has to
// be done by then.
type Coming struct {
	What  string `json:"what"`
	Day   int    `json:"day"`
	Hour  string `json:"hour"`
	Known bool   `json:"known"` // whether the party has been told

	due int
}

// Due is when, on the clock that a game counts.
func (c Coming) Due() int { return c.due }

var (
	week     = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	onAClock = regexp.MustCompile(`^(\d{1,2})(?::([0-5]\d))?$`)
)

// ReadHour is how many minutes into a day an hour such as "18:30" is.
func ReadHour(text string) (int, error) {
	found := onAClock.FindStringSubmatch(text)
	if found == nil {
		return 0, fmt.Errorf("%q isn't an hour, such as 18:30", text)
	}
	hours, _ := strconv.Atoi(found[1])
	minutes, _ := strconv.Atoi(found[2])
	if hours > 23 {
		return 0, fmt.Errorf("%q isn't an hour, such as 18:30", text)
	}
	return hours*game.Hour + minutes, nil
}

func (t *Time) settle() error {
	if t.Day == 0 {
		t.Day = 1
	}
	if t.Hour == "" {
		t.Hour = "9:00"
	}
	if len(t.Dark) == 0 {
		t.Dark = []string{"19:00", "6:00"}
	}
	if len(t.Dark) != 2 {
		return fmt.Errorf("campaign.json needs two hours in dark: when night falls, and when it ends")
	}
	if t.Day < 1 || (t.Weekday != "" && !slices.Contains(week, t.Weekday)) {
		return fmt.Errorf("campaign.json opens on a day that isn't one: %d, %q", t.Day, t.Weekday)
	}
	hour, err := ReadHour(t.Hour)
	if err != nil {
		return fmt.Errorf("campaign.json: %w", err)
	}
	t.opens = t.Day*game.DayLong + hour
	for i, into := range []*int{&t.dusk, &t.dawn} {
		if *into, err = ReadHour(t.Dark[i]); err != nil {
			return fmt.Errorf("campaign.json: %w", err)
		}
	}
	for i, c := range t.Coming {
		hour, err := ReadHour(c.Hour)
		if err != nil {
			return fmt.Errorf("campaign.json: %w", err)
		}
		t.Coming[i].due = c.Day*game.DayLong + hour
		if c.What == "" || t.Coming[i].due <= t.opens {
			return fmt.Errorf("campaign.json has something coming that says nothing, or is over before the story opens: %q", c.What)
		}
	}
	return nil
}

// Opens is what the clock says as the story opens.
func (t Time) Opens() int { return t.opens }

// Light is day or night at some time.
func (t Time) Light(clock int) string {
	hour := clock % game.DayLong
	dark := hour >= t.dusk || hour < t.dawn
	if t.dusk < t.dawn { // night falls after midnight
		dark = hour >= t.dusk && hour < t.dawn
	}
	if dark {
		return game.Night
	}
	return game.Day
}

// Say is a time as people there would say it.
func (t Time) Say(clock int) string {
	return fmt.Sprintf("%s, %s", t.day(clock), hours(clock))
}

// Dated is the same with the number of the day, which campaigns are written by.
func (t Time) Dated(clock int) string {
	if t.Weekday == "" {
		return t.Say(clock)
	}
	return fmt.Sprintf("%s, day %d, %s", t.day(clock), clock/game.DayLong, hours(clock))
}

func (t Time) day(clock int) string {
	day := clock / game.DayLong
	if t.Weekday == "" {
		return fmt.Sprintf("Day %d", day)
	}
	return week[(slices.Index(week, t.Weekday)+day-t.Day)%len(week)]
}

func hours(clock int) string {
	return fmt.Sprintf("%d:%02d", clock%game.DayLong/game.Hour, clock%game.Hour)
}
