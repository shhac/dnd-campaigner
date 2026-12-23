package web

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const (
	away  = "den.example.ts.net:8443"
	owner = "owner@example.com"
)

// ask sends a request the way Tailscale passes one on.
func ask(t *testing.T, s *Server, method, address, body string, headers ...string) (*http.Response, string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, "http://"+s.Address()+address, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = away
	for i := 0; i < len(headers); i += 2 {
		if headers[i] == "Host" {
			r.Host = headers[i+1]
			continue
		}
		r.Header.Set(headers[i], headers[i+1])
	}
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	if strings.HasPrefix(answer.Header.Get("Content-Type"), "text/event-stream") {
		first := make([]byte, 64)
		n, _ := io.ReadFull(answer.Body, first)
		return answer, string(first[:n])
	}
	said, _ := io.ReadAll(answer.Body)
	return answer, string(said)
}

func shared(t *testing.T, as string) (*Server, string) {
	t.Helper()
	s := open(t, "the-dimming", game.Event{Kind: "narration", Text: "The secret is out."})
	return s, s.Share(away, as)
}

func knock(t *testing.T, s *Server, pin string, headers ...string) *http.Response {
	t.Helper()
	answer, _ := ask(t, s, "POST", "/door/pin", `{"pin":"`+pin+`"}`, append([]string{"Content-Type", "application/json", "Origin", "https://" + away}, headers...)...)
	return answer
}

func TestOnlyTheOwnerWalksStraightIn(t *testing.T) {
	s, _ := shared(t, owner)
	for name, c := range map[string]struct {
		headers []string
		in      bool
	}{
		"the owner":                         {[]string{personHeader, owner}, true},
		"the owner, in capitals":            {[]string{personHeader, "Owner@Example.com"}, true},
		"somebody else":                     {[]string{personHeader, "guest@example.com"}, false},
		"a device nobody owns":              {nil, false},
		"a made-up pass":                    {[]string{"Cookie", passCookie + "=x"}, false},
		"an empty pass":                     {[]string{"Cookie", passCookie + "="}, false},
		"the owner, from a website":         {[]string{personHeader, owner, "Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "no-cors"}, false},
		"the owner, at another address":     {[]string{personHeader, owner, "Host", "evil.example"}, false},
		"the owner's name, on the computer": {[]string{personHeader, owner, "Host", s.Address()}, false},
	} {
		for _, address := range []string{"/events", "/run", "/page.js"} {
			answer, said := ask(t, s, "GET", address, "", c.headers...)
			if in := answer.StatusCode == http.StatusOK; in != c.in {
				t.Errorf("%s got %s and %q for %s", name, answer.Status, said, address)
			}
		}
	}
	if answer, _ := ask(t, s, "GET", "/", "", personHeader, owner, "Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "navigate"); answer.StatusCode != http.StatusOK {
		t.Error("a link to the page doesn't open it")
	}
}

func TestAComputerWithNoOwnerLetsNobodyStraightIn(t *testing.T) {
	s, _ := shared(t, "")
	for _, headers := range [][]string{nil, {personHeader, ""}, {personHeader, owner}} {
		if answer, _ := ask(t, s, "GET", "/events", "", headers...); answer.StatusCode != http.StatusUnauthorized {
			t.Errorf("%v got %s", headers, answer.Status)
		}
	}
}

func TestThePINLetsSomebodyElseIn(t *testing.T) {
	s, pin := shared(t, owner)
	guest := []string{personHeader, "guest@example.com"}
	if _, said := ask(t, s, "GET", "/", "", guest...); !strings.Contains(said, "Type the PIN") {
		t.Fatalf("a guest is shown %q", said)
	}
	for _, asset := range []string{"/door/door.js", "/door/door.css"} {
		if answer, _ := ask(t, s, "GET", asset, "", guest...); answer.StatusCode != http.StatusOK {
			t.Errorf("%s for %s", answer.Status, asset)
		}
	}
	if answer := knock(t, s, pin, "Origin", "https://evil.example"); answer.StatusCode != http.StatusForbidden || len(answer.Cookies()) > 0 {
		t.Error("a website can sign people in")
	}
	answer := knock(t, s, pin, guest...)
	if answer.StatusCode != http.StatusNoContent || len(answer.Cookies()) != 1 {
		t.Fatalf("the PIN got %s", answer.Status)
	}
	pass := answer.Cookies()[0]
	if !pass.Secure || !pass.HttpOnly || pass.SameSite != http.SameSiteLaxMode {
		t.Errorf("the pass can leak: %+v", pass)
	}
	if answer, said := ask(t, s, "GET", "/events", "", "Cookie", pass.Name+"="+pass.Value); answer.StatusCode != http.StatusOK || !strings.HasPrefix(said, "event: hello") {
		t.Errorf("a guest with the PIN got %s and %q", answer.Status, said)
	}
	other, _ := shared(t, owner)
	if answer, _ := ask(t, other, "GET", "/events", "", "Cookie", pass.Name+"="+pass.Value); answer.StatusCode != http.StatusUnauthorized {
		t.Error("a pass to one game opens another")
	}
}

func TestThePINCannotBeGuessedAt(t *testing.T) {
	s, pin := shared(t, owner)
	d, clock := s.door.Load(), time.Now()
	d.now = func() time.Time { return clock }
	wrong := "000000"
	if pin == wrong {
		wrong = "000001"
	}
	for i := range guesses {
		if answer := knock(t, s, wrong); answer.StatusCode != http.StatusForbidden {
			t.Fatalf("wrong guess %d got %s", i+1, answer.Status)
		}
	}
	if answer := knock(t, s, pin); answer.StatusCode != http.StatusTooManyRequests || len(answer.Cookies()) > 0 {
		t.Errorf("after %d wrong guesses the PIN got %s", guesses, answer.Status)
	}
	clock = clock.Add(shutTime + time.Second)
	if answer := knock(t, s, pin); answer.StatusCode != http.StatusNoContent {
		t.Errorf("a minute later the PIN got %s", answer.Status)
	}
}

func TestAnUnsharedPageIsOnlyOnThisComputer(t *testing.T) {
	s := open(t, "the-dimming")
	if answer, _ := ask(t, s, "GET", "/", "", personHeader, owner); answer.StatusCode != http.StatusForbidden {
		t.Errorf("an address nobody shared got %s", answer.Status)
	}
}
