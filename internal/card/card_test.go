package card

import (
	"bytes"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
)

func result(host string, code diagnose.Code, title, by string) diagnose.Result {
	r := diagnose.Result{Name: host, Host: host, Port: "443", By: by,
		Verdict: diagnose.Verdict{Code: code, Title: title, Confidence: diagnose.Proven}}
	broken := code.Group() != diagnose.GroupOpen
	for _, id := range diagnose.StepOrder {
		s := diagnose.Step{ID: id, Status: diagnose.Pass}
		if broken && id == diagnose.StepTLS {
			s.Status = diagnose.Fail
		} else if broken && id == diagnose.StepHTTP {
			s.Status = diagnose.Skip
		}
		r.Steps = append(r.Steps, s)
	}
	return r
}

// Set CARDS to a folder to look at the pictures.
func TestCards(t *testing.T) {
	long := strings.Repeat("a-very-long-name.", 6) + "example"
	var many []diagnose.Result
	for _, h := range []string{"a.example", "b.example", "c.example", "d.example", "e.example", long, "g.example"} {
		many = append(many, result(h, diagnose.BlockedPage, "Blocked by FortiGate", "Fortinet FortiGate"))
	}
	open := []diagnose.Result{}
	for range 6 {
		open = append(open, result("a.example", diagnose.Reachable, "Reachable", ""))
	}
	tests := map[string][]diagnose.Result{
		"blocked": {result("quizlet.com", diagnose.BlockedPage, "Blocked by Fortinet FortiGate", "Fortinet FortiGate")},
		"open":    {result("discord.com", diagnose.Reachable, "Reachable", "")},
		"long":    {result(long, diagnose.NoAnswer, "This computer cannot verify secure sites, and the title goes on and on", "")},
		"network": many, "allopen": open, "few": many[4:6], "none": nil,
	}
	for name, results := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var b bytes.Buffer
			if err := Write(&b, report.New("0", "School", diagnose.Baseline{}, results)); err != nil {
				t.Fatal(err)
			}
			if dir := os.Getenv("CARDS"); dir != "" {
				if err := os.WriteFile(dir+"/card-"+name+".png", b.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			img, err := png.Decode(&b)
			if err != nil || img.Bounds().Dx() != width || img.Bounds().Dy() != height {
				t.Fatalf("got %v, %v", img, err)
			}
			// Nothing may reach the right margin, whatever the length of a name.
			for y := range height {
				for x := right + 4; x < width; x++ {
					if r, g, b, _ := img.At(x, y).RGBA(); r>>8 != 0x0b || g>>8 != 0x0b || b>>8 != 0x0b {
						t.Fatalf("text runs into the margin at %d, %d", x, y)
					}
				}
			}
		})
	}
}
