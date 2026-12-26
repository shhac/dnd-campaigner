package seat

import "strings"

var marks = strings.NewReplacer("“", "", "”", "", "\"", "", "’", "'", "‘", "'", "…", "", "...", "")

// Quotes is whether words that a model says are in a text really are, whatever it
// did with the quotation marks, the spaces and the stops at either end.
func Quotes(text, words string) bool {
	words = strings.Trim(bare(words), ".,;:!? ")
	return words != "" && strings.Contains(bare(text), words)
}

func bare(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(marks.Replace(text)), " "))
}
