package web

import (
	"slices"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestALateReplySaysWhatItAnswers(t *testing.T) {
	all := []string{"verdakho", "drakkenne", "lasinne", "ossara"}
	keeper := game.CastID("currodze")
	everyone := withGM(append(slices.Clone(all), keeper)...)
	say := func(who, text string) game.Event {
		return game.Event{Kind: game.Speech, Actor: who, Text: text, SeenBy: everyone}
	}
	inn := func(text string) game.Event {
		e := say(keeper, text)
		e.Voice = "the innkeeper"
		return e
	}
	start := []game.Event{
		{Kind: game.Session, Who: all, SeenBy: withGM(all...)},
		{Kind: game.Arrival, Who: all, Place: "the inn", SeenBy: withGM(all...)},
		{Kind: game.Enter, Actor: game.GM, Who: []string{keeper}, Name: "Currodze", Voice: "the innkeeper", Place: "the inn", SeenBy: withGM(keeper)},
	}
	unheard := say("ossara", "Is it true, Lasinne?")
	unheard.SeenBy = withGM("ossara", "drakkenne", "verdakho")
	for why, c := range map[string]struct {
		said []game.Event
		want string
	}{
		"straight after":           {[]game.Event{say("ossara", "Is it true, Lasinne?"), say("lasinne", "Yes, Ossara.")}, ""},
		"after somebody else":      {[]game.Event{say("ossara", "I wonder, and I've wondered for some days now, all the way along the canal and up that hill. Is it true, Lasinne? Sorry."), say("drakkenne", "Cold."), say("lasinne", "Yes, Ossara.")}, "Is it true, Lasinne?"},
		"the part that names them": {[]game.Event{say("ossara", "I'd put a new rope on that well, Lasinne. It has frayed since the spring, and somebody will lose a bucket, or worse, before the week's out. Sorry, I'm shouting."), say("drakkenne", "Cold."), say("lasinne", "Don't be, Ossara.")}, "I'd put a new rope on that well, Lasinne."},
		"once in a turn":           {[]game.Event{say("ossara", "Is it true, Lasinne?"), say("drakkenne", "Cold."), say("lasinne", "Yes, Ossara."), say("lasinne", "Ossara, it is.")}, ""},
		"it was answered before":   {[]game.Event{say("ossara", "Is it true, Lasinne?"), say("lasinne", "Hm."), say("drakkenne", "Cold."), say("lasinne", "Yes, Ossara.")}, ""},
		"they never heard it":      {[]game.Event{unheard, say("drakkenne", "Cold."), say("lasinne", "Good evening, Ossara.")}, ""},
		"nobody was named":         {[]game.Event{say("ossara", "Is it true, Lasinne?"), say("drakkenne", "Cold."), say("lasinne", "Yes.")}, ""},
		"a name nobody has learnt": {[]game.Event{inn("We're shut, Lasinne."), say("drakkenne", "Cold."), say("lasinne", "Come now, Currodze.")}, ""},
		"it was said to another":   {[]game.Event{say("ossara", "Is it true, Verdakho?"), say("drakkenne", "Cold."), say("lasinne", "Yes, Ossara.")}, ""},
		"they've spoken since":     {[]game.Event{say("ossara", "Is it true, Lasinne?"), say("ossara", "What if she never meant it?"), say("drakkenne", "Cold."), say("lasinne", "Don't, Ossara.")}, ""},
		"a second person is named": {[]game.Event{say("ossara", "Is it true, Lasinne?"), say("drakkenne", "Cold."), say("lasinne", "Thank you, Verdakho. Later, Ossara.")}, ""},
		"they were only looked at": {[]game.Event{say("ossara", "Is it true? [She looks at Lasinne.] Well?"), say("drakkenne", "Cold."), say("lasinne", "Yes, Ossara.")}, ""},
		"all of it, if it's short": {[]game.Event{say("ossara", "Wait... Lasinne. Is it true?"), say("drakkenne", "Cold."), say("lasinne", "Yes, Ossara.")}, "Wait... Lasinne. Is it true?"},
	} {
		lines := through(open(t, "the-ember-tithe", append(slices.Clone(start), c.said...)...), "").catchUp()
		got := ""
		if a := lines[len(lines)-1].Answers; a != nil {
			got = a.Text
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", why, got, c.want)
		}
	}
}
