package campaign

import (
	"strings"
	"testing"

	"github.com/shhac/dnd-campaigner/internal/game"
)

const kept = `
## Secrets

### The map
- **What**: She burnt it
- **Why**: They'd never forgive her
- **Above all**: Lasinne, whose it was
- **Hold**: 17

### The debt
- **What**: Forty crowns
- **Why**: Shame

## Voice
`

func TestSecretsAreRead(t *testing.T) {
	all, err := parseSecrets(kept)
	if err != nil {
		t.Fatal(err)
	}
	want := game.Secret{Name: "The map", What: "She burnt it", Why: "They'd never forgive her", Above: "Lasinne, whose it was", Hold: 17}
	if len(all) != 2 || all[0] != want || all[1].Hold != DefaultHold {
		t.Errorf("read %+v", all)
	}
	if who, _ := Apart(kept); strings.Contains(who, "Hold") || !strings.Contains(who, "Lasinne, whose it was\n\n### The debt") {
		t.Errorf("a person playing her is shown %q", who)
	}
	for _, wrong := range []string{"- **Hold**: 21\n", "- **Whom**: her\n", "a stray line\n", "- **Why**: \n### The map\n- **What**: x\n- **Why**: y\n"} {
		if _, err := parseSecrets(strings.Replace(kept, "- **Hold**: 17\n", wrong, 1)); err == nil {
			t.Errorf("%q was let through", wrong)
		}
	}
	if _, err := parseSecrets(strings.Replace(kept, "- **Why**: Shame\n", "", 1)); err == nil {
		t.Error("a secret without a reason was let through")
	}
}
