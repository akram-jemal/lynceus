package report

import (
	_ "embed"
	"html/template"
	"io"
	"strings"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

//go:embed report.html
var pageSource string

var pageTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"group":  func(c diagnose.Code) string { return string(c.Group()) },
	"lesson": diagnose.Learn,
	"lower":  strings.ToLower,
	"sure": func(c diagnose.Confidence) string {
		return map[diagnose.Confidence]string{diagnose.Proven: "Proven", diagnose.Likely: "Likely", diagnose.Unsure: "Not certain"}[c]
	},
	"icon": func(s diagnose.Status) string {
		return map[diagnose.Status]string{diagnose.Pass: "✓", diagnose.Warn: "!", diagnose.Fail: "✕", diagnose.Skip: "–"}[s]
	},
	"outside": func(r diagnose.Result) bool {
		for _, s := range r.Steps {
			if s.Outside {
				return true
			}
		}
		return false
	},
}).Parse(pageSource))

// WriteHTML writes a self-contained page: no scripts, fonts or links to load.
func (r Report) WriteHTML(w io.Writer) error {
	return pageTemplate.Execute(w, struct {
		Report
		Totals  Totals
		Filters []string
		Single  bool
	}{r, Count(r.Results), Filters(r.Results), len(r.Results) == 1})
}
