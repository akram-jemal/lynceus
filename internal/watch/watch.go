// Package watch checks websites again and again and reports what changes.
package watch

import (
	"context"
	"slices"
	"time"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

// Kind is what happened.
type Kind string

const (
	First   Kind = "first" // the first result for a site
	Opened  Kind = "opened"
	Blocked Kind = "blocked"
	Failed  Kind = "failed"
	Slow    Kind = "slow"
	Normal  Kind = "normal"
	Offline Kind = "offline"
	Online  Kind = "online"
)

// Event is one change worth telling.
type Event struct {
	Time    time.Time      `json:"time"`
	Kind    Kind           `json:"event"`
	Site    string         `json:"site,omitempty"`
	Code    diagnose.Code  `json:"code,omitempty"`
	Group   diagnose.Group `json:"group,omitempty"`
	Text    string         `json:"text"`
	MS      int64          `json:"ms,omitempty"`
	UsualMS int64          `json:"usual_ms,omitempty"`
}

const (
	// Confirm is the pause before a change is checked a second time.
	Confirm = 10 * time.Second
	// A site is slow when it takes this many times longer than usual, and at
	// least slowBy longer. Both rules keep ordinary variation quiet.
	slowTimes = 3
	slowBy    = 1500
	samples   = 5  // needed before a usual time is known
	remember  = 20 // how many open times the usual one is drawn from
)

type site struct {
	known   bool
	group   diagnose.Group
	pending diagnose.Group // a change seen once and not yet confirmed
	times   []int64
	slow    bool
	late    bool // slow once, not yet confirmed
}

// Tracker turns rounds of results into events. One odd result is never
// reported: a change has to show up twice in a row.
type Tracker struct {
	sites   map[string]*site
	offline bool
}

// Observe takes one round. Unsure means that a change needs confirming, so the
// next round should follow soon.
func (t *Tracker) Observe(now time.Time, base diagnose.Baseline, results []diagnose.Result) (events []Event, unsure bool) {
	if t.sites == nil {
		t.sites = map[string]*site{}
	}
	if down := !base.Online || base.Captive; down != t.offline {
		t.offline = down
		e := Event{Time: now, Kind: Online, Text: "Your connection is back"}
		if down {
			e.Kind, e.Text = Offline, "Your own connection is down"
			if base.Captive {
				e.Text = "This Wi-Fi wants you to sign in"
			}
		}
		events = append(events, e)
	}
	if t.offline {
		return events, false // The sites are not to blame.
	}
	for _, r := range results {
		name := diagnose.Target{Host: r.Host, Port: r.Port}.Addr()
		s := t.sites[name]
		if s == nil {
			s = &site{}
			t.sites[name] = s
		}
		group := r.Verdict.Code.Group()
		e := Event{Time: now, Site: name, Code: r.Verdict.Code, Group: group, Text: r.Verdict.Title, MS: r.MS}
		switch {
		case !s.known:
			s.known, s.group, e.Kind = true, group, First
			events = append(events, e)
		case group == s.group:
			s.pending = ""
		case s.pending != group:
			s.pending, unsure = group, true
			continue
		default:
			s.group, s.pending, s.slow, s.late = group, "", false, false
			e.Kind = map[diagnose.Group]Kind{diagnose.GroupOpen: Opened, diagnose.GroupBlocked: Blocked}[group]
			if e.Kind == "" {
				e.Kind = Failed
			}
			events = append(events, e)
		}
		if group == diagnose.GroupOpen {
			changed, maybe := s.speed(r.MS)
			unsure = unsure || maybe
			if changed {
				e.Kind, e.Text, e.UsualMS = Normal, "Back to its usual speed", s.usual()
				if s.slow {
					e.Kind, e.Text = Slow, "Much slower than usual"
				}
				events = append(events, e)
			}
		}
	}
	return events, unsure
}

// speed notes how long an open site took and reports a confirmed change.
func (s *site) speed(ms int64) (changed, unsure bool) {
	usual := s.usual()
	late := usual > 0 && ms > slowTimes*usual && ms > usual+slowBy
	switch {
	case late && !s.slow && !s.late:
		s.late = true
		return false, true
	case late && !s.slow:
		s.slow = true
		return true, false
	case late:
		return false, false
	}
	s.late = false
	// Slow times are left out, so that a slow evening does not become usual.
	if s.times = append(s.times, ms); len(s.times) > remember {
		s.times = s.times[1:]
	}
	changed, s.slow = s.slow, false
	return changed, false
}

// usual is the median time, or 0 while too little is known.
func (s *site) usual() int64 {
	if len(s.times) < samples {
		return 0
	}
	sorted := slices.Clone(s.times)
	slices.Sort(sorted)
	return sorted[len(sorted)/2]
}

// Loop runs rounds until the context ends. After each it calls report with the
// events and the pause before the next round.
func Loop(ctx context.Context, every time.Duration, round func(context.Context) (diagnose.Baseline, []diagnose.Result),
	report func(events []Event, pause time.Duration)) {
	var t Tracker
	for {
		base, results := round(ctx)
		if ctx.Err() != nil {
			return // An interrupted round looks like a failure.
		}
		events, unsure := t.Observe(time.Now(), base, results)
		pause := every
		if unsure {
			pause = min(every, Confirm)
		}
		report(events, pause)
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}
