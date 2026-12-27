package web

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

func TestOnlySomebodyWatchingEveryoneCanChooseWherePlayIs(t *testing.T) {
	pair := []string{"ossara", "verdakho"}
	s := open(t, "the-ember-tithe",
		game.Event{Kind: game.Session, Who: pair, SeenBy: withGM(pair...)},
		game.Event{Kind: game.Arrival, Who: pair, Place: "the inn", SeenBy: withGM(pair...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Rain.", SeenBy: withGM(pair...)},
		game.Event{Kind: game.Move, Actor: "ossara", Who: pair[:1], Place: "the mill", SeenBy: withGM(pair...)},
		game.Event{Kind: game.Narration, Actor: game.GM, Text: "Wind.", SeenBy: withGM("verdakho")},
	)
	seats := &table{with: pair[:1]}
	s.Seat(seats)
	stay := func(from, who string) int {
		r, _ := http.NewRequest(http.MethodPost, s.URL()+"stay", strings.NewReader(fmt.Sprintf(`{"page":%q,"who":%q}`, from, who)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://"+s.host)
		answer, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		return answer.StatusCode
	}
	ossara, verdakho := s.look.handle("ossara"), s.look.handle("verdakho")

	his, done := visit(t, s, "as="+verdakho)
	defer done()
	for _, l := range his.Lines {
		if l.Stage != nil && len(l.Stage.Elsewhere) > 0 {
			t.Errorf("Verdakho's page has %v", l.Stage.Elsewhere)
		}
	}
	if len(his.Live.Staying) > 0 || stay(his.Page, ossara) != http.StatusForbidden {
		t.Errorf("Verdakho's page knows play stays with %v, or can choose", his.Live.Staying)
	}

	all, closed := visit(t, s, "private=false")
	defer closed()
	last := all.Lines[len(all.Lines)-1].Stage
	if last == nil || len(last.Elsewhere) != 1 || last.Elsewhere[0].Place != "the mill" || !slices.Equal(last.Elsewhere[0].Who, []string{ossara}) {
		t.Errorf("with Verdakho in the inn, the rest are %+v", last)
	}
	if !slices.Equal(all.Live.Staying, []string{ossara}) {
		t.Errorf("play stays with %v", all.Live.Staying)
	}
	if got := stay(all.Page, verdakho); got != http.StatusNoContent || !slices.Equal(seats.with, pair[1:]) {
		t.Errorf("choosing got %d, and play stays with %v", got, seats.with)
	}
	if got := stay(all.Page, "nobody"); got != http.StatusNotFound {
		t.Errorf("choosing nobody known got %d", got)
	}
}
