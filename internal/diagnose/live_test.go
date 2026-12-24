//go:build live

package diagnose

import (
	"context"
	"os"
	"strings"
	"testing"
)

// Run with: SITES="discord.com x.com" go test -tags live -run Live -v ./internal/diagnose
func TestLive(t *testing.T) {
	n := SystemNetwork(true)
	b := CheckBaseline(context.Background(), n)
	for _, c := range b.Checks {
		t.Logf("%-14s %-5s %s", c.Name, c.Status, c.Detail)
	}
	var targets []Target
	for _, s := range strings.Fields(os.Getenv("SITES")) {
		target, err := ParseTarget(s)
		if err != nil {
			t.Fatal(err)
		}
		targets = append(targets, target)
	}
	e := &Engine{Net: n, Base: b}
	for _, r := range e.Scan(context.Background(), targets, nil, nil) {
		t.Logf("%-26s %-20s %-7s %5dms  %s", r.Name, r.Verdict.Code, r.Verdict.Confidence, r.MS, r.Verdict.Title)
		if r.Verdict.Code != Reachable {
			for _, s := range r.Steps {
				t.Logf("      %-4s %-5s %s | %s", s.ID, s.Status, s.Summary, strings.Join(s.Evidence, " | "))
			}
		}
	}
}
