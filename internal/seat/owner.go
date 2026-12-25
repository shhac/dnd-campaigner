package seat

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync/atomic"
)

// owner is whoever's account a session runs on. Claude Code tells every model
// their email address, and has no way to stop it, so what comes back is searched
// for it instead. The address is only known once the session is open.
type owner struct{ address atomic.Pointer[regexp.Regexp] }

const (
	unmentionable = Refusal("That has the email address of whoever owns this computer in it. They aren't in the game and nobody in it knows it, so nothing was done. Leave it out.")
	leftOut       = "[an email address, left out]"
)

// known sets the address to look for, if the account has one. It's also found in
// the words that somebody would say it in.
func (o *owner) known(email string) {
	name, domain, ok := strings.Cut(strings.TrimSpace(email), "@")
	if !ok || name == "" || domain == "" {
		return
	}
	spoken := func(part string) string {
		return strings.ReplaceAll(regexp.QuoteMeta(part), `\.`, `(?:\s*\.\s*|\s+dot\s+)`)
	}
	address, err := regexp.Compile(`(?i)` + spoken(name) + `(?:\s*@\s*|\s+at\s+)` + spoken(domain))
	if err != nil {
		return // whatever it is, it isn't an address, and no reason to stop a game
	}
	o.address.Store(address)
}

// named is whether the address is anywhere in what a tool was called with. It's
// decoded first, because JSON can spell any letter as a number.
func (o *owner) named(arguments json.RawMessage) bool {
	address := o.address.Load()
	if address == nil {
		return false
	}
	var given any
	if json.Unmarshal(arguments, &given) != nil {
		return address.Match(arguments)
	}
	return mentions(address, given)
}

func mentions(address *regexp.Regexp, given any) bool {
	switch v := given.(type) {
	case string:
		return address.MatchString(v)
	case []any:
		for _, each := range v {
			if mentions(address, each) {
				return true
			}
		}
	case map[string]any:
		for key, each := range v {
			if address.MatchString(key) || mentions(address, each) {
				return true
			}
		}
	}
	return false
}

func (o *owner) without(text string) string {
	address := o.address.Load()
	if address == nil {
		return text
	}
	return address.ReplaceAllLiteralString(text, leftOut)
}
