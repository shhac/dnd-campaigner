package table

import (
	"embed"
	"strings"
	"text/template"
)

//go:embed prompts/*.md
var promptFiles embed.FS

var prompts = template.Must(template.ParseFS(promptFiles, "prompts/*.md"))

type promptData struct {
	Title, Name string
	FadeToBlack bool
	Uses, Heals bool // whether they have anything that runs out, or that heals
}

func prompt(name string, data promptData) string {
	var b strings.Builder
	if err := prompts.ExecuteTemplate(&b, name, data); err != nil {
		panic(err) // the templates are embedded, so only a mistake in one gets here
	}
	return strings.TrimSpace(b.String())
}
