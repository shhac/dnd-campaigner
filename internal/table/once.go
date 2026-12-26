package table

// lastTold is what each conversation was last told in full of things that stay the
// same from turn to turn, so that they needn't be told again. A conversation that's
// begun afresh, or that has grown too long, has them in what it starts from.
type lastTold map[string]map[string]string

// again is whether somebody was last told just this about something. It counts as
// told from now on.
func (l lastTold) again(id, about, text string) bool {
	if l[id][about] == text {
		return true
	}
	if l[id] == nil {
		l[id] = map[string]string{}
	}
	l[id][about] = text
	return false
}
