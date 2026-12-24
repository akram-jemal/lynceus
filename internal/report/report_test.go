package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

func result(name string, code diagnose.Code) diagnose.Result {
	r := diagnose.Result{Name: name, Host: name, Port: "443", Verdict: diagnose.Verdict{Code: code, Title: "Title of " + string(code), Confidence: diagnose.Proven}}
	for _, id := range diagnose.StepOrder {
		r.Steps = append(r.Steps, diagnose.Step{ID: id, Status: diagnose.Pass, Summary: "Fine"})
	}
	return r
}

func many(open, blocked int, extra ...diagnose.Code) []diagnose.Result {
	var rs []diagnose.Result
	for range open {
		rs = append(rs, result("open.example", diagnose.Reachable))
	}
	for range blocked {
		rs = append(rs, result("blocked.example", diagnose.BlockedDNS))
	}
	for _, c := range extra {
		rs = append(rs, result("extra.example", c))
	}
	return rs
}

func TestGrades(t *testing.T) {
	tests := []struct {
		results []diagnose.Result
		want    string
	}{
		{many(4, 0), ""},
		{many(5, 0), "A"},
		{many(20, 0, diagnose.SiteError, diagnose.NoAnswer), "A"},
		{many(19, 1), "B"},
		{many(8, 2), "C"},
		{many(5, 5), "D"},
		{many(1, 9), "F"},
		{many(2, 0, diagnose.NoAnswer, diagnose.NoAnswer, diagnose.NoAnswer), ""},
	}
	for _, tt := range tests {
		if got := GradeOf(tt.results); got.Letter != tt.want {
			t.Errorf("%+v graded %q, want %q", Count(tt.results), got.Letter, tt.want)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new folder")
	page, data, err := New("1.2.3", "School", diagnose.Baseline{Online: true}, many(5, 1)).Save(dir)
	if err != nil {
		t.Fatal(err)
	}
	if html, err := os.ReadFile(page); err != nil || !strings.Contains(string(html), "1 of 6 sites blocked") {
		t.Errorf("the page is missing its headline: %v", err)
	}
	r, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.Label != "School" || len(r.Results) != 6 || r.Results[5].Verdict.Code != diagnose.BlockedDNS || !r.Baseline.Online {
		t.Errorf("the report changed on the way: %+v", r)
	}
}

func TestLoadRejectsOtherFiles(t *testing.T) {
	for name, content := range map[string]string{"text": "hello", "json": "{}", "newer": `{"lynceus_report": 99}`} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestLoadReadsReportsFromBeforeTheRename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(path, []byte(`{"silentdrop_report": 1, "label": "School"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, err := Load(path); err != nil || r.Label != "School" {
		t.Errorf("got %+v, %v", r, err)
	}
}

func TestPageEscapesTextFromTheNetwork(t *testing.T) {
	r := result("evil.example", diagnose.Reachable)
	r.Steps[3].Evidence = []string{`Page title: “<script>alert(1)</script>”`}
	var page bytes.Buffer
	if err := New("dev", `<img src=x>`, diagnose.Baseline{}, []diagnose.Result{r}).WriteHTML(&page); err != nil {
		t.Fatal(err)
	}
	if s := page.String(); strings.Contains(s, "<script>") || strings.Contains(s, "<img") {
		t.Error("the page contains unescaped text")
	}
}

func TestCompare(t *testing.T) {
	home := Report{Label: "Home", Results: []diagnose.Result{
		result("a.example", diagnose.Reachable), result("b.example", diagnose.Reachable), result("c.example", diagnose.NoAnswer),
		result("d.example", diagnose.NoAnswer), result("e.example", diagnose.Reachable), result("only-home.example", diagnose.Reachable),
	}}
	school := Report{Label: "School", Results: []diagnose.Result{
		result("a.example", diagnose.LoginRequired), result("b.example", diagnose.NoAnswer), result("c.example", diagnose.Reachable),
		result("d.example", diagnose.NoAnswer), result("e.example", diagnose.SiteError),
	}}
	want := []struct {
		conclusion string
		blocked    bool
	}{{"Open on both", false}, {"Blocked on School", true}, {"Blocked on Home", true}, {"Fails on both", false}, {"Fails only on School", false}}
	got := Compare(home, school)
	if len(got) != len(want) {
		t.Fatalf("got %d changes, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Conclusion != w.conclusion || got[i].Blocked != w.blocked {
			t.Errorf("%s: got %q (%t), want %q (%t)", got[i].Site, got[i].Conclusion, got[i].Blocked, w.conclusion, w.blocked)
		}
	}
}
