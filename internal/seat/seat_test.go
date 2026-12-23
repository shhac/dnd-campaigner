package seat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type whisper struct {
	Text string   `json:"text"`
	To   []string `json:"to"`
	Mood string   `json:"mood"`
}

func TestAnswer(t *testing.T) {
	fault := errors.New("disk full at /Users/someone/games")
	tool := NewTool("say", "", Object(Text("text", ""), Maybe(OneOf("mood", "", "angry", "sad"))), func(_ context.Context, w whisper) (string, error) {
		switch w.Text {
		case "":
			return "", Refuse("Say something.")
		case "crash":
			return "", fault
		}
		return "Said to " + strings.Join(w.To, ","), nil
	})
	for _, c := range []struct {
		raw, want string
		failed    bool
	}{
		{`{"text":"hi","to":["Bo"]}`, "Said to Bo", false},
		{`{"text":"hi","mood":"sad"}`, "Said to", false},
		{`{"text":"hi","mood":null}`, "Said to", false},
		{`{"text":"hi","mood":"sad, and he is the killer"}`, "mood has to be one of: angry; sad", true},
		{``, "Say something.", true},
		{`{"text":"hi","too":["Bo"]}`, "wasn't called correctly", true},
		{`{"text":"crash"}`, "That didn't work.", true},
	} {
		got, failed := tool.Answer(t.Context(), json.RawMessage(c.raw))
		if !strings.Contains(got, c.want) || failed != c.failed || strings.Contains(got, "/Users") {
			t.Errorf("%s answered %q, %v", c.raw, got, failed)
		}
	}
}

func TestParseModel(t *testing.T) {
	if m, err := ParseModel("claude:opus"); err != nil || m != (Model{"claude", "opus"}) {
		t.Errorf("%v, %v", m, err)
	}
	for _, bad := range []string{"", "opus", "claude:", "gemini:pro"} {
		if _, err := ParseModel(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestJudge(t *testing.T) {
	given := []string{"mcp__table__say"}
	for body, want := range map[string]string{
		`{"tools":[{"name":"mcp__table__say"}],"messages":[]}`:                  "",
		`{"tools":[{"name":"mcp__table__say"},{"name":"Bash"}]}`:                "Bash",
		`{"tools":[],"messages":["` + planted + `"]}`:                           "instruction file",
		`{"tools":[],"messages":["# userEmail"]}`:                               "email",
		`{"tools":[],"system":"Contents of /x/memory/MEMORY.md (auto-memory)"}`: "memory",
	} {
		err := judge([]byte(body), given)
		if (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", body, err)
		}
	}
}
