// Package cli reads the command line.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"

	"github.com/akram-jemal/lynceus/internal/card"
	"github.com/akram-jemal/lynceus/internal/catalog"
	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
	"github.com/akram-jemal/lynceus/internal/tui"
	"github.com/akram-jemal/lynceus/internal/ui"
)

// Exit codes, so scripts can tell results apart.
const (
	exitOK      = 0
	exitProblem = 1 // at least one site is blocked, faulty or unclear
	exitUsage   = 2
	exitLocal   = 3 // this computer or its connection has a problem
	exitStopped = 130
)

// version is set when a release is built.
var version = ""

const usage = `Lynceus finds out why a website will not open.

Usage:
  lynceus                         open the app
  lynceus discord.com             check one website
  lynceus x.com reddit.com        check several
  lynceus scan popular            check a group
  lynceus scan -f sites.txt       check your own list
  lynceus watch discord.com       tell me when it is blocked, back or slow
  lynceus compare a.json b.json   compare two saved reports
  lynceus doctor                  check this computer only

Groups:
  %s

Options:
  -e, --evidence     show the evidence behind each step
  -l, --learn        show the commands an engineer would use
  -o, --open         save a report and open it in the browser
  -c, --card         save a picture of the result to post, and open it
      --save DIR     save a report (HTML and JSON) to a folder
      --json         print the result as JSON
      --label NAME   name this network in reports, for example "School"
      --no-outside   do not compare with public DNS
  -f, --file FILE    read websites from a file, one per line
      --every TIME   time between checks when watching, such as 5m (usual: 1m)
      --quiet        watch without desktop notifications
      --version      print the version
  -h, --help         print this help
`

type options struct {
	evidence, learn, open, json, noOutside, version, quiet, card bool
	save, label, file                                            string
	every                                                        time.Duration
}

type app struct {
	in       *os.File
	out, err io.Writer
	terminal bool
	theme    ui.Theme
	width    int
	opts     options
}

// Main runs one command and returns its exit code.
func Main(args []string, in, out, errOut *os.File) int {
	a := &app{in: in, width: 80, terminal: term.IsTerminal(out.Fd())}
	// The writers remove color for files, pipes and NO_COLOR.
	a.out, a.err = colorprofile.NewWriter(out, os.Environ()), colorprofile.NewWriter(errOut, os.Environ())
	interactive := a.terminal && term.IsTerminal(in.Fd())
	if a.terminal {
		if w, _, err := term.GetSize(out.Fd()); err == nil && w > 0 {
			a.width = min(max(w-1, 40), 88)
		}
	}
	rest, err := a.parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		a.help(a.out)
		return exitOK
	case err != nil:
		return a.fail(err)
	case a.opts.version:
		fmt.Fprintln(a.out, "lynceus "+buildVersion())
		return exitOK
	}
	if len(rest) == 0 && a.opts.file == "" {
		if !interactive {
			a.help(a.out)
			return exitOK
		}
		if err := tui.Run(tui.Options{Version: displayVersion(), Label: a.opts.label,
			Net: diagnose.SystemNetwork(!a.opts.noOutside), SaveDir: a.saveDir(), Open: tui.OpenFile}); err != nil {
			return a.fail(err)
		}
		return exitOK
	}

	dark := true
	if interactive && !a.opts.json {
		dark = lipgloss.HasDarkBackground(in, out)
	}
	a.theme = ui.NewTheme(dark)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	command := ""
	if len(rest) > 0 {
		command = rest[0]
	}
	switch command {
	case "help":
		a.help(a.out)
		return exitOK
	case "doctor":
		return a.doctor(ctx)
	case "watch":
		return a.watch(ctx, rest[1:])
	case "compare":
		return a.compare(rest[1:])
	case "scan":
		rest = rest[1:]
		if len(rest) == 0 && a.opts.file == "" {
			return a.fail(errors.New("name a group, such as popular, or a list with -f sites.txt"))
		}
	}
	return a.check(ctx, rest)
}

func (a *app) help(w io.Writer) {
	var groups []string
	for _, g := range catalog.Groups() {
		groups = append(groups, g.Slug)
	}
	fmt.Fprintf(w, usage, strings.Join(groups, ", "))
}

func (a *app) fail(err error) int {
	fmt.Fprintln(a.err, "lynceus: "+err.Error())
	return exitUsage
}

// parse accepts options before and after the arguments.
func (a *app) parse(args []string) ([]string, error) {
	f := flag.NewFlagSet("lynceus", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	o := &a.opts
	toggle := func(p *bool, names ...string) {
		for _, n := range names {
			f.BoolVar(p, n, false, "")
		}
	}
	toggle(&o.evidence, "e", "evidence")
	toggle(&o.learn, "l", "learn")
	toggle(&o.open, "o", "open")
	toggle(&o.json, "json")
	toggle(&o.noOutside, "no-outside")
	toggle(&o.version, "version")
	toggle(&o.card, "c", "card")
	toggle(&o.quiet, "quiet")
	f.DurationVar(&o.every, "every", 0, "")
	f.StringVar(&o.save, "save", "", "")
	f.StringVar(&o.label, "label", "", "")
	f.StringVar(&o.file, "file", "", "")
	f.StringVar(&o.file, "f", "", "")
	var rest []string
	for {
		if err := f.Parse(args); err != nil {
			return nil, err
		}
		if f.NArg() == 0 {
			return rest, nil
		}
		rest, args = append(rest, f.Arg(0)), f.Args()[1:]
	}
}

func (a *app) saveDir() string {
	if a.opts.save != "" {
		return a.opts.save
	}
	return tui.DefaultSaveDir()
}

// sites expands group names and adds the sites listed in the file.
func (a *app) sites(args []string) ([]diagnose.Target, error) {
	var names []string
	for _, arg := range args {
		if g, found := catalog.Find(strings.ToLower(arg)); found {
			names = append(names, g.Sites...)
		} else {
			names = append(names, arg)
		}
	}
	if a.opts.file != "" {
		data, err := os.ReadFile(a.opts.file)
		if err != nil {
			return nil, err
		}
		for line := range strings.Lines(string(data)) {
			line, _, _ = strings.Cut(line, "#")
			names = append(names, strings.Fields(line)...)
		}
	}
	return tui.Targets(names)
}

func (a *app) check(ctx context.Context, args []string) int {
	targets, err := a.sites(args)
	if err != nil {
		return a.fail(err)
	}
	progress := func(string) {}
	if a.terminal && !a.opts.json {
		progress = func(s string) { fmt.Fprint(a.err, "\r\x1b[K"+s) }
	}
	progress(a.theme.Muted.Render("Checking this computer"))
	n := diagnose.SystemNetwork(!a.opts.noOutside)
	engine := &diagnose.Engine{Net: n, Base: diagnose.CheckBaseline(ctx, n)}

	finished := make(chan struct{}, len(targets))
	done := make(chan []diagnose.Result, 1)
	go func() {
		done <- engine.Scan(ctx, targets, nil, func(int, diagnose.Result) { finished <- struct{}{} })
	}()
	var results []diagnose.Result
	for count := 0; results == nil; {
		if len(targets) == 1 {
			progress(a.theme.Muted.Render("Checking " + targets[0].Addr()))
		} else {
			progress(a.theme.Muted.Render(fmt.Sprintf("Checked %d of %d", count, len(targets))))
		}
		select {
		case <-finished:
			count++
		case results = <-done:
		}
	}
	progress("")
	if ctx.Err() != nil {
		fmt.Fprintln(a.err, "Stopped.")
		return exitStopped
	}

	r := report.New(buildVersion(), a.opts.label, engine.Base, results)
	if a.opts.json {
		if err := r.WriteJSON(a.out); err != nil {
			return a.fail(err)
		}
	} else {
		a.print(r)
	}
	if a.opts.open || a.opts.save != "" {
		page, data, err := r.Save(a.saveDir())
		if err != nil {
			return a.fail(err)
		}
		fmt.Fprintln(a.err, a.theme.Muted.Render("Report  "+page+"\nData    "+data))
		if a.opts.open {
			if err := tui.OpenFile(page); err != nil {
				fmt.Fprintln(a.err, "The report was saved but could not be opened: "+err.Error())
			}
		}
	}
	if a.opts.card {
		picture, err := card.Save(a.saveDir(), r)
		if err != nil {
			return a.fail(err)
		}
		fmt.Fprintln(a.err, a.theme.Muted.Render("Picture  "+picture))
		if a.terminal {
			_ = tui.OpenFile(picture) // The path is printed either way.
		}
	}
	return exitCode(results)
}

func (a *app) print(r report.Report) {
	t := a.theme
	fmt.Fprintln(a.out)
	if problem := ui.ComputerProblem(r.Baseline); problem != "" {
		fmt.Fprintln(a.out, t.Bad.Render("✕ "+problem)+"\n")
	}
	if len(r.Results) == 1 {
		one := r.Results[0]
		fmt.Fprintln(a.out, t.Text.Bold(true).Render(diagnose.Target{Host: one.Host, Port: one.Port}.Addr())+"\n")
		fmt.Fprintln(a.out, t.Path(one.Steps, a.width, 0)+"\n")
		fmt.Fprintln(a.out, t.Verdict(one.Verdict, a.width)+"\n")
		fmt.Fprintln(a.out, t.Steps(one, a.width, 0, ui.Detail{Evidence: a.opts.evidence, Learn: a.opts.learn})+"\n")
		return
	}
	for _, one := range r.Results {
		fmt.Fprintln(a.out, t.Row(one, true, a.width, 0))
		if a.opts.evidence || a.opts.learn {
			fmt.Fprintln(a.out, "\n"+t.Steps(one, a.width, 0, ui.Detail{Evidence: a.opts.evidence, Learn: a.opts.learn})+"\n")
		}
	}
	fmt.Fprintln(a.out, "\n"+t.Summary(r.Results))
	if g := t.Grade(r.Grade); g != "" {
		fmt.Fprintln(a.out, "\n"+g)
	}
	fmt.Fprintln(a.out)
}

func exitCode(results []diagnose.Result) int {
	t := report.Count(results)
	switch {
	case t.Local > 0:
		return exitLocal
	case t.Open < len(results):
		return exitProblem
	}
	return exitOK
}

func (a *app) doctor(ctx context.Context) int {
	base := diagnose.CheckBaseline(ctx, diagnose.SystemNetwork(!a.opts.noOutside))
	if a.opts.json {
		if err := report.New(buildVersion(), a.opts.label, base, nil).WriteJSON(a.out); err != nil {
			return a.fail(err)
		}
	} else {
		fmt.Fprintln(a.out, "\n"+a.theme.Computer(base, false)+"\n")
	}
	if ui.ComputerProblem(base) != "" {
		return exitLocal
	}
	return exitOK
}

func (a *app) compare(paths []string) int {
	if len(paths) != 2 {
		return a.fail(errors.New("compare needs two saved reports, for example: lynceus compare home.json school.json"))
	}
	first, err := report.Load(paths[0])
	if err != nil {
		return a.fail(err)
	}
	second, err := report.Load(paths[1])
	if err != nil {
		return a.fail(err)
	}
	if first.Label == second.Label {
		first.Label += " (first)"
		second.Label += " (second)"
	}
	changes := report.Compare(first, second)
	if len(changes) == 0 {
		return a.fail(errors.New("the reports have no websites in common"))
	}
	fmt.Fprintln(a.out, "\n"+a.theme.Compare(first, second, changes, a.width)+"\n")
	return exitOK
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, found := debug.ReadBuildInfo(); found && strings.HasPrefix(info.Main.Version, "v") &&
		!strings.ContainsAny(info.Main.Version, "-+") { // Untagged builds carry a suffix.
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "dev"
}

func displayVersion() string {
	if v := buildVersion(); v != "dev" {
		return "v" + v
	}
	return "dev"
}
