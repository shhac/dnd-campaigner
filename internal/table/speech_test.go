package table

import (
	"slices"
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
	"github.com/shhac/dnd-campaigner/internal/web"
)

func TestWordsForNobodySayWhatTheyWereFor(t *testing.T) {
	var refused []string
	fake := newFake(t, func(who string, turn int, told string, use call) error {
		switch {
		case closing(told):
		case who == game.GM && turn == 1:
			use("hand_over", handTo("Ossara"))
		case who == game.GM:
			use("end_beat", m{"summary": "Done."})
		case who == "Ossara":
			refused = append(refused,
				use("say", m{"text": "Easy.", "to": []string{"Lasinne"}, "talking_to": "the mule"}),
				use("say", m{"text": "Easy.", "talking_to": strings.Repeat("the mule ", 10)}))
			use("say", m{"text": "Easy, girl.", "talking_to": "the mule"})
			use("say", m{"text": "Oh, the barley.", "sung": true})
		}
		return nil
	})
	log := openLog(t)
	if err := ember(t, log, 1, fake).Play(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(refused[0], "not both") || !strings.Contains(refused[1], "few words") {
		t.Errorf("mistakes were answered with %q", refused)
	}
	if gm := fake.given[game.GM].String(); !strings.Contains(gm, "Ossara, to the mule: “Easy, girl.”") || !strings.Contains(gm, "Ossara, singing: “Oh, the barley.”") {
		t.Error("the GM wasn't told how it was said")
	}

	page, err := web.Start(web.Config{Campaign: straightIn(t), Theme: theme(t), Events: log.Events, Finished: true})
	if err != nil {
		t.Fatal(err)
	}
	defer page.Close()
	raw, all := look(t, page.URL()+"events")
	i := slices.IndexFunc(all.Lines, func(l pageLine) bool { return l.How == "to the mule" })
	if i < 0 || !strings.Contains(raw, `"sung":true`) {
		t.Error("the page doesn't show what the words were for, or that they were sung")
	}
}
