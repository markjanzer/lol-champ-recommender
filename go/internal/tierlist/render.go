package tierlist

import (
	_ "embed"
	"fmt"
	"html/template"
	"io"
	"time"
)

//go:embed template.html
var pageTemplate string

var funcs = template.FuncMap{
	"pct": func(v float64) string { return fmt.Sprintf("%.1f%%", v*100) },
	"signed": func(v float64) string {
		return fmt.Sprintf("%+.1f", v*100)
	},
	"deltaClass": func(v float64) string {
		switch {
		case v >= 0.01:
			return "pos"
		case v <= -0.01:
			return "neg"
		}
		return ""
	},
	"mins": func(v float64) string {
		if v <= 0 {
			return "–"
		}
		m := int(v)
		return fmt.Sprintf("%d:%02d", m, int((v-float64(m))*60))
	},
	"roleName": func(role string) string {
		switch role {
		case "MIDDLE":
			return "Mid"
		case "BOTTOM":
			return "Bot"
		case "UTILITY":
			return "Support"
		case "JUNGLE":
			return "Jungle"
		case "TOP":
			return "Top"
		}
		return role
	},
}

var tmpl = template.Must(template.New("page").Funcs(funcs).Parse(pageTemplate))

// RenderHTML writes the report as a single static HTML page.
func RenderHTML(w io.Writer, r Report) error {
	return tmpl.Execute(w, struct {
		Report
		Roles     []string
		Generated string
	}{r, Roles, time.Now().Format("2006-01-02 15:04 MST")})
}
