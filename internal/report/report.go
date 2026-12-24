// Package report grades, saves and compares diagnoses.
package report

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

const format = 1

// Report is a saved set of diagnoses from one network.
type Report struct {
	Format   int               `json:"lynceus_report"`
	Version  string            `json:"version"`
	Label    string            `json:"label"`
	Created  time.Time         `json:"created"`
	Grade    Grade             `json:"grade"`
	Baseline diagnose.Baseline `json:"computer"`
	Results  []diagnose.Result `json:"results"`
}

// New builds a report. An empty label becomes "This network".
func New(version, label string, base diagnose.Baseline, results []diagnose.Result) Report {
	if label == "" {
		label = "This network"
	}
	return Report{format, version, label, time.Now().Truncate(time.Second), GradeOf(results), base, results}
}

// Totals counts results by group.
type Totals struct {
	Open, Blocked, Site, Unclear, Local int
}

// Count totals the results.
func Count(results []diagnose.Result) Totals {
	var t Totals
	for _, r := range results {
		switch r.Verdict.Code.Group() {
		case diagnose.GroupOpen:
			t.Open++
		case diagnose.GroupBlocked:
			t.Blocked++
		case diagnose.GroupSite:
			t.Site++
		case diagnose.GroupLocal:
			t.Local++
		default:
			t.Unclear++
		}
	}
	return t
}

// Grade says how open a network is.
type Grade struct {
	Letter string `json:"letter,omitempty"`
	Why    string `json:"why"`
}

const minimumForGrade = 5

// GradeOf grades the share of sites that the network blocks. Site faults and
// unclear results never count against it.
func GradeOf(results []diagnose.Result) Grade {
	t := Count(results)
	judged := t.Open + t.Blocked
	if judged < minimumForGrade {
		return Grade{"", fmt.Sprintf("A grade needs at least %d sites with a clear result", minimumForGrade)}
	}
	share := float64(t.Blocked) / float64(judged)
	why := fmt.Sprintf("%d of %d sites blocked", t.Blocked, judged)
	switch {
	case t.Blocked == 0:
		return Grade{"A", "No blocking found"}
	case share <= 0.10:
		return Grade{"B", why}
	case share <= 0.25:
		return Grade{"C", why}
	case share <= 0.50:
		return Grade{"D", why}
	}
	return Grade{"F", why}
}

// WriteJSON writes the machine-readable report.
func (r Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(r)
}

// Load reads a report saved as JSON.
func Load(path string) (Report, error) {
	var r Report
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	err = json.Unmarshal(data, &r)
	if err == nil && r.Format == 0 {
		// Version 1.0.0 had another name and used it for this field.
		var old struct {
			Format int `json:"silentdrop_report"`
		}
		err = json.Unmarshal(data, &old)
		r.Format = old.Format
	}
	if err != nil || r.Format == 0 {
		return r, fmt.Errorf("%s is not a Lynceus report", path)
	}
	if r.Format > format {
		return r, errors.New(path + " was saved by a newer version of Lynceus")
	}
	return r, nil
}

// Save writes the page and its data side by side and returns both paths.
func (r Report) Save(dir string) (page, data string, err error) {
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	base := filepath.Join(dir, "lynceus-"+r.Created.Format("2006-01-02-150405"))
	page, data = base+".html", base+".json"
	if err = writeFile(page, r.WriteHTML); err != nil {
		return "", "", err
	}
	return page, data, writeFile(data, r.WriteJSON)
}

func writeFile(path string, write func(io.Writer) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(write(f), f.Close())
}

// Filters names every filter that identified itself, in order of appearance.
func Filters(results []diagnose.Result) []string {
	var names []string
	for _, r := range results {
		if r.By != "" && !slices.Contains(names, r.By) {
			names = append(names, r.By)
		}
	}
	return names
}

// Change is one site's difference between two reports.
type Change struct {
	Site          string
	Before, After diagnose.Verdict
	Conclusion    string
	Blocked       bool
}

// Compare lists the sites that both reports contain, in the order of the first.
func Compare(a, b Report) []Change {
	after := map[string]diagnose.Verdict{}
	for _, r := range b.Results {
		after[r.Name+":"+r.Port] = r.Verdict
	}
	var changes []Change
	for _, r := range a.Results {
		v, found := after[r.Name+":"+r.Port]
		if !found {
			continue
		}
		c := Change{Site: r.Name, Before: r.Verdict, After: v}
		openA, openB := r.Verdict.Code.Group() == diagnose.GroupOpen, v.Code.Group() == diagnose.GroupOpen
		switch {
		case openA && openB:
			c.Conclusion = "Open on both"
		case openA:
			c.Conclusion, c.Blocked = blame(b.Label, v)
		case openB:
			c.Conclusion, c.Blocked = blame(a.Label, r.Verdict)
		case r.Verdict.Code == v.Code:
			c.Conclusion = "Fails on both"
		default:
			c.Conclusion = "Fails on both, differently"
		}
		changes = append(changes, c)
	}
	return changes
}

// blame uses the working network as proof that the site itself is up.
func blame(label string, v diagnose.Verdict) (string, bool) {
	switch v.Code.Group() {
	case diagnose.GroupBlocked, diagnose.GroupUnclear:
		return "Blocked on " + label, true
	case diagnose.GroupLocal:
		return "Problem on the computer at " + label, false
	}
	return "Fails only on " + label, false
}
