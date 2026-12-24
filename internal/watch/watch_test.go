package watch

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

var good = diagnose.Baseline{Online: true}

func result(code diagnose.Code, ms int64) []diagnose.Result {
	return []diagnose.Result{{Name: "a.example", Host: "a.example", Port: "443", MS: ms, Verdict: diagnose.Verdict{Code: code, Title: string(code)}}}
}

func TestTracker(t *testing.T) {
	type round struct {
		base   diagnose.Baseline
		code   diagnose.Code
		ms     int64
		want   []Kind
		unsure bool
	}
	open := func(ms int64, want ...Kind) round { return round{good, diagnose.Reachable, ms, want, false} }
	steady := []round{open(200, First), open(210), open(190), open(200), open(205)}
	tests := []struct {
		name   string
		rounds []round
	}{
		{"steady site stays quiet", steady},
		{"a single failure is ignored", []round{open(200, First), {good, diagnose.NoAnswer, 9, nil, true}, open(200)}},
		{"a block is confirmed, then lifted", []round{open(200, First),
			{good, diagnose.BlockedTLS, 9, nil, true}, {good, diagnose.BlockedPage, 9, []Kind{Blocked}, false}, {good, diagnose.BlockedPage, 9, nil, false},
			{good, diagnose.Reachable, 9, nil, true}, open(200, Opened)}},
		{"a fault at the site", []round{open(200, First), {good, diagnose.SiteError, 9, nil, true}, {good, diagnose.SiteError, 9, []Kind{Failed}, false}}},
		{"two different failures are not a confirmation", []round{open(200, First),
			{good, diagnose.SiteError, 9, nil, true}, {good, diagnose.BlockedDNS, 9, nil, true}, {good, diagnose.BlockedDNS, 9, []Kind{Blocked}, false}}},
		{"offline is told once and blames no site", []round{open(200, First),
			{diagnose.Baseline{}, diagnose.Offline, 9, []Kind{Offline}, false}, {diagnose.Baseline{}, diagnose.Offline, 9, nil, false}, open(200, Online)}},
		{"slow, then normal", append(slices.Clone(steady),
			round{good, diagnose.Reachable, 4000, nil, true}, open(4000, Slow), open(4000), open(200, Normal), open(200))},
		{"one slow answer is ignored", append(slices.Clone(steady), round{good, diagnose.Reachable, 4000, nil, true}, open(200))},
		{"three times a tiny delay is not slow", append(slices.Clone(steady), open(900))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tr Tracker
			for i, r := range tt.rounds {
				events, unsure := tr.Observe(time.Now(), r.base, result(r.code, r.ms))
				var got []Kind
				for _, e := range events {
					got = append(got, e.Kind)
				}
				if !slices.Equal(got, r.want) || unsure != r.unsure {
					t.Fatalf("round %d: got %v (unsure %v), want %v (unsure %v)", i+1, got, unsure, r.want, r.unsure)
				}
			}
		})
	}
}

func TestLoopStopsWithoutReportingAnInterruptedRound(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	rounds, reports := 0, 0
	Loop(ctx, time.Millisecond, func(context.Context) (diagnose.Baseline, []diagnose.Result) {
		if rounds++; rounds == 3 {
			cancel()
		}
		return good, result(diagnose.Reachable, 5)
	}, func([]Event, time.Duration) { reports++ })
	if rounds != 3 || reports != 2 {
		t.Errorf("got %d rounds and %d reports", rounds, reports)
	}
}

func TestNotificationTextIsNeverCode(t *testing.T) {
	const text = `"; do shell script "id" & '$(id)`
	for _, system := range []string{"darwin", "linux", "windows"} {
		cmd := notifyCommand(context.Background(), system, "Lynceus", text)
		if system == "windows" {
			if strings.Contains(strings.Join(cmd.Args, " "), text) || !slices.Contains(cmd.Env, "LYNCEUS_TEXT="+text) {
				t.Error("windows: the text must only be in the environment")
			}
		} else if cmd.Args[len(cmd.Args)-1] != text {
			t.Errorf("%s: the text must be its own argument: %q", system, cmd.Args)
		}
	}
}
