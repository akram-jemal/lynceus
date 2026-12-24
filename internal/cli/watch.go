package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/ui"
	"github.com/akram-jemal/lynceus/internal/watch"
)

const (
	usualEvery    = time.Minute
	shortestEvery = 15 * time.Second // kind to the websites
)

func (a *app) watch(ctx context.Context, args []string) int {
	if len(args) == 0 && a.opts.file == "" {
		return a.fail(errors.New("name the websites to watch, for example: lynceus watch discord.com"))
	}
	every := a.opts.every
	if every == 0 {
		every = usualEvery
	}
	if every < shortestEvery {
		return a.fail(fmt.Errorf("the shortest time between checks is %s", shortestEvery))
	}
	targets, err := a.sites(args)
	if err != nil {
		return a.fail(err)
	}
	t, live := a.theme, a.terminal && !a.opts.json
	status := func(s string) {
		if live {
			fmt.Fprint(a.err, "\r\x1b[K"+t.Muted.Render(ui.Cut(s, a.width-1)))
		}
	}
	if live {
		fmt.Fprintf(a.out, "\n%s\n\n", t.Text.Bold(true).Render("Watching "+count(len(targets), "website"))+
			t.Muted.Render(fmt.Sprintf("  every %s  ·  ctrl+c to stop", short(every))))
	}
	status("Checking")
	muted := a.opts.quiet
	n := diagnose.SystemNetwork(!a.opts.noOutside)
	watch.Loop(ctx, every, func(ctx context.Context) (diagnose.Baseline, []diagnose.Result) {
		engine := &diagnose.Engine{Net: n, Base: diagnose.CheckBaseline(ctx, n)}
		if !engine.Base.Online || engine.Base.Captive {
			return engine.Base, nil
		}
		return engine.Base, engine.Scan(ctx, targets, nil, nil)
	}, func(events []watch.Event, pause time.Duration) {
		status("")
		if live {
			fmt.Fprint(a.err, "\r")
		}
		for _, e := range events {
			if a.opts.json {
				_ = json.NewEncoder(a.out).Encode(e)
			} else {
				fmt.Fprintln(a.out, t.Event(e, a.width))
			}
			if e.Kind == watch.First || muted {
				continue
			}
			if err := watch.Notify(notice(e)); err != nil {
				muted = true // Say it once, then carry on without them.
				fmt.Fprintln(a.err, t.Muted.Render("Desktop notifications do not work here, so changes are only shown in this window."))
			}
		}
		status(fmt.Sprintf("Last check %s  ·  next in %s", time.Now().Format("15:04:05"), short(pause)))
	})
	status("")
	if live {
		fmt.Fprintln(a.err, "\r"+t.Muted.Render("Stopped watching."))
	}
	return exitOK
}

// notice is the title and text of a desktop notification.
func notice(e watch.Event) (title, text string) {
	switch e.Kind {
	case watch.Opened:
		return e.Site + " is open again", e.Text
	case watch.Blocked:
		return e.Site + " is blocked", e.Text
	case watch.Failed:
		return e.Site + " stopped working", e.Text
	case watch.Slow:
		return e.Site + " is slow", fmt.Sprintf("%s instead of the usual %s", ui.Took(e.MS), ui.Took(e.UsualMS))
	case watch.Normal:
		return e.Site + " is fast again", e.Text
	}
	return "Lynceus", e.Text
}

func count(n int, word string) string {
	if n != 1 {
		word += "s"
	}
	return fmt.Sprintf("%d %s", n, word)
}

// short writes 1m0s as 1m.
func short(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
