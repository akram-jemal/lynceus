// Package ui draws diagnoses for the terminal. The interactive app and the
// plain commands share it, so both look the same.
package ui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
	"github.com/akram-jemal/lynceus/internal/watch"
)

// Motto is the project's tagline.
const Motto = "See through the wall."

// Theme is a set of styles for a dark or light terminal.
type Theme struct {
	Brand, Good, Warn, Bad, Text, Muted, Faint lipgloss.Style
	brand, good, warn, bad, faint              color.Color
}

// NewTheme picks colors that stay readable on the terminal's background.
func NewTheme(dark bool) Theme {
	pick := lipgloss.LightDark(dark)
	c := func(light, dark string) color.Color { return pick(lipgloss.Color(light), lipgloss.Color(dark)) }
	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	t := Theme{
		brand: c("#000000", "#FFFFFF"), good: c("#0B8F68", "#5BE3B0"), warn: c("#9A6400", "#F4C86A"),
		bad: c("#C42B3F", "#FF7A85"), faint: c("#BDBDBD", "#4A4A4A"),
	}
	t.Brand, t.Good, t.Warn, t.Bad, t.Faint = fg(t.brand), fg(t.good), fg(t.warn), fg(t.bad), fg(t.faint)
	t.Text = fg(c("#1A1A1A", "#EDEDED"))
	t.Muted = fg(c("#666666", "#9A9A9A"))
	return t
}

// Logo is the watchman in his helmet, and the name.
func (t Theme) Logo(version string) string {
	name := t.Text.Bold(true).Render("Lynceus")
	if version != "" {
		name += t.Muted.Render("  " + version)
	}
	return strings.Join([]string{
		t.Brand.Render("  ▗▟█▙▖  "),
		t.Brand.Render("▄▄█████▄▄") + "   " + name,
		t.Brand.Render("  ▌● ●▐  ") + "   " + t.Muted.Render(Motto),
		t.Brand.Render("  ▝███▘  "),
	}, "\n")
}

// Group returns the style for a verdict group.
func (t Theme) Group(g diagnose.Group) lipgloss.Style {
	switch g {
	case diagnose.GroupOpen:
		return t.Good
	case diagnose.GroupBlocked:
		return t.Bad
	}
	return t.Warn
}

func (t Theme) groupColor(g diagnose.Group) color.Color {
	switch g {
	case diagnose.GroupOpen:
		return t.good
	case diagnose.GroupBlocked:
		return t.bad
	}
	return t.warn
}

var spinner = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

// Spin is the busy symbol for a frame of the animation.
func (t Theme) Spin(frame int) string { return t.Brand.Render(string(spinner[frame%len(spinner)])) }

// Mark is the symbol for a status. Symbols differ in shape as well as color.
func (t Theme) Mark(s diagnose.Status, frame int) string {
	switch s {
	case diagnose.Pass:
		return t.Good.Render("✓")
	case diagnose.Warn:
		return t.Warn.Render("!")
	case diagnose.Fail:
		return t.Bad.Render("✕")
	case diagnose.Running:
		return t.Spin(frame)
	case diagnose.Skip:
		return t.Muted.Render("–")
	}
	return t.Faint.Render("·")
}

func (t Theme) node(s diagnose.Step, frame int) string {
	if s.Status == diagnose.Running {
		return t.Spin(frame)
	}
	switch s.Status {
	case diagnose.Pass:
		if s.Outside {
			return t.Good.Render("◇")
		}
		return t.Good.Render("●")
	case diagnose.Warn:
		return t.Warn.Render("●")
	case diagnose.Fail:
		return t.Bad.Bold(true).Render("✕")
	}
	return t.Faint.Render("○")
}

// Path draws the route from this computer to the page.
func (t Theme) Path(steps []diagnose.Step, width, frame int) string {
	segment := max((width-4)/len(steps)-1, 5)
	var line, labels strings.Builder
	line.WriteString(" " + t.Text.Render("●"))
	labels.WriteString(t.Text.Render("You"))
	column := 3
	for i, s := range steps {
		line.WriteString(t.segment(s, segment, frame))
		line.WriteString(t.node(s, frame))
		label := s.ID.Label()
		center := 1 + (i+1)*(segment+1)
		start := center - len(label)/2
		labels.WriteString(strings.Repeat(" ", max(start-column, 1)))
		style := t.Muted
		if s.Status == diagnose.Fail {
			style = t.Bad.Bold(true)
		} else if s.Status == diagnose.Running {
			style = t.Brand.Bold(true)
		} else if s.Status == diagnose.Pass || s.Status == diagnose.Warn {
			style = t.Text
		}
		labels.WriteString(style.Render(label))
		column = start + len(label)
	}
	return line.String() + "\n" + labels.String()
}

func (t Theme) segment(s diagnose.Step, n, frame int) string {
	switch s.Status {
	case diagnose.Running:
		at := frame % n
		return t.Faint.Render(strings.Repeat("━", at)) + t.Brand.Bold(true).Render("━") +
			t.Faint.Render(strings.Repeat("━", n-at-1))
	case diagnose.Pass:
		if s.Outside {
			return t.Good.Render(strings.Repeat("╍", n))
		}
		return t.Good.Render(strings.Repeat("━", n))
	case diagnose.Warn:
		return t.Warn.Render(strings.Repeat("━", n))
	case diagnose.Fail:
		half := n / 2
		return t.Bad.Render(strings.Repeat("━", half) + strings.Repeat("╌", n-half))
	}
	return t.Faint.Render(strings.Repeat("┄", n))
}

// Dots is the compact path used in tables.
func (t Theme) Dots(steps []diagnose.Step, frame int) string {
	var parts []string
	for _, s := range steps {
		parts = append(parts, t.node(s, frame))
	}
	return strings.Join(parts, " ")
}

// Detail selects what is shown under each step.
type Detail struct{ Evidence, Learn bool }

// Steps lists each layer and what happened there.
func (t Theme) Steps(r diagnose.Result, width, frame int, d Detail) string {
	var lines []string
	outside := false
	for _, s := range r.Steps {
		summary := s.Summary
		switch s.Status {
		case diagnose.Pending:
			summary = ""
		case diagnose.Running:
			summary = "Checking"
		}
		took := ""
		if s.Status == diagnose.Pass || s.Status == diagnose.Warn || s.Status == diagnose.Fail {
			took = Took(s.MS)
		}
		outside = outside || s.Outside
		left := t.Mark(s.Status, frame) + " " + t.Text.Bold(true).Render(pad(s.ID.Label(), 6))
		if width >= 72 {
			left += t.Muted.Render(pad(s.ID.Question(), 21))
		}
		style := t.Text
		if s.Status == diagnose.Fail {
			style = t.Bad
		} else if s.Status == diagnose.Skip || s.Status == diagnose.Pending || s.Status == diagnose.Running {
			style = t.Muted
		}
		room := width - lipgloss.Width(left) - 9
		lines = append(lines, left+style.Render(pad(Cut(summary, room), room))+t.Muted.Render(fmt.Sprintf("%9s", took)))
		if d.Evidence {
			for _, e := range s.Evidence {
				lines = append(lines, t.indent(e, width, t.Muted))
			}
		}
		if d.Learn {
			lesson := diagnose.Learn(s.ID, r)
			lines = append(lines, t.indent(lesson.Layer, width, t.Brand), t.indent(lesson.Text, width, t.Muted))
			for _, c := range lesson.Commands {
				lines = append(lines, "        "+t.Text.Render("$ "+c))
			}
		}
		if d.Evidence || d.Learn {
			lines = append(lines, "")
		}
	}
	if outside {
		if !d.Evidence && !d.Learn {
			lines = append(lines, "")
		}
		lines = append(lines, t.Muted.Render(Wrap("◇ Works by the outside route, using the address from public DNS", width)))
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (t Theme) indent(s string, width int, style lipgloss.Style) string {
	return style.PaddingLeft(8).Width(width).Render(s)
}

// Verdict draws the conclusion.
func (t Theme) Verdict(v diagnose.Verdict, width int) string {
	g := v.Code.Group()
	head := t.Group(g).Bold(true).Render(v.Title)
	if c := Confidence(v.Confidence); c != "" {
		head += t.Muted.Render("  ·  " + c)
	}
	body := head + "\n" + t.Text.Render(Wrap(v.Why, width-4))
	if v.Next != "" {
		body += "\n\n" + t.Brand.Render("→ ") + t.Muted.Render(strings.ReplaceAll(Wrap(v.Next, width-6), "\n", "\n  "))
	}
	return lipgloss.NewStyle().Border(lipgloss.ThickBorder(), false, false, false, true).
		BorderForeground(t.groupColor(g)).PaddingLeft(2).Render(body)
}

// Confidence puts the strength of the evidence in words.
func Confidence(c diagnose.Confidence) string {
	switch c {
	case diagnose.Proven:
		return "Proven"
	case diagnose.Likely:
		return "Likely"
	case diagnose.Unsure:
		return "Not certain"
	}
	return ""
}

// Computer lists the checks of this computer.
func (t Theme) Computer(b diagnose.Baseline, compact bool) string {
	var parts []string
	for _, c := range b.Checks {
		if compact {
			parts = append(parts, t.Mark(c.Status, 0)+" "+t.Muted.Render(c.Name))
			continue
		}
		parts = append(parts, t.Mark(c.Status, 0)+" "+t.Text.Bold(true).Render(pad(c.Name, 16))+t.Muted.Render(c.Detail))
	}
	if compact {
		return strings.Join(parts, "   ")
	}
	return strings.Join(parts, "\n")
}

// ComputerProblem returns the first failed check, or an empty string.
func ComputerProblem(b diagnose.Baseline) string {
	for _, c := range b.Checks {
		if c.Status == diagnose.Fail {
			return c.Detail
		}
	}
	return ""
}

// Row is one line of a scan.
func (t Theme) Row(r diagnose.Result, done bool, width, frame int) string {
	const dots, took = 7, 8
	name := min(max(width/3, 16), 30)
	verdict, style, ms := "Waiting", t.Faint, ""
	if done {
		verdict, style, ms = r.Verdict.Title, t.Group(r.Verdict.Code.Group()), Took(r.MS)
	} else if len(r.Steps) > 0 && r.Steps[0].Status != diagnose.Pending {
		verdict, style = "Checking", t.Muted
	}
	room := max(width-name-dots-took-4, 8)
	return t.Text.Render(pad(Cut(r.Name, name), name)) + "  " + t.Dots(r.Steps, frame) + "  " +
		style.Render(pad(Cut(verdict, room), room)) + t.Muted.Render(fmt.Sprintf("%8s", ms))
}

// Summary is the totals and grade under a scan.
func (t Theme) Summary(results []diagnose.Result) string {
	n := report.Count(results)
	var parts []string
	add := func(count int, word string, style lipgloss.Style) {
		if count > 0 {
			parts = append(parts, style.Bold(true).Render(fmt.Sprint(count))+t.Muted.Render(" "+word))
		}
	}
	add(n.Open, "open", t.Good)
	add(n.Blocked, "blocked", t.Bad)
	add(n.Unclear, "unclear", t.Warn)
	add(n.Site, "site fault", t.Warn)
	add(n.Local, "problem on this computer", t.Warn)
	if by := report.Filters(results); len(by) > 0 {
		parts = append(parts, t.Muted.Render("filter: ")+t.Text.Render(strings.Join(by, ", ")))
	}
	return strings.Join(parts, t.Faint.Render("  ·  "))
}

// Grade is the network's letter grade, or an empty string without one.
func (t Theme) Grade(g report.Grade) string {
	if g.Letter == "" {
		return ""
	}
	style := t.Good
	switch g.Letter {
	case "C", "D":
		style = t.Warn
	case "F":
		style = t.Bad
	}
	return style.Bold(true).Reverse(true).Render(" "+g.Letter+" ") + " " + t.Text.Render("Network grade") +
		t.Muted.Render("  "+g.Why)
}

// Event is one line of a watch.
func (t Theme) Event(e watch.Event, width int) string {
	mark, style, text := "✕", t.Warn, e.Text
	switch e.Kind {
	case watch.Opened, watch.Normal, watch.Online:
		mark, style = "✓", t.Good
	case watch.Blocked, watch.Offline:
		style = t.Bad
	case watch.Slow:
		mark, text = "!", fmt.Sprintf("%s, %s instead of %s", e.Text, Took(e.MS), Took(e.UsualMS))
	case watch.First:
		style = t.Group(e.Group)
		if e.Group == diagnose.GroupOpen {
			mark = "✓"
		}
	}
	line := t.Muted.Render(e.Time.Format("15:04:05")) + "  " + style.Bold(true).Render(mark) + " "
	room := max(width-13, 10)
	if e.Site != "" {
		name := min(max(width/3, 16), 30)
		line += " " + t.Text.Render(pad(Cut(e.Site, name), name)) + "  "
		room = max(room-name-3, 10)
	} else {
		line += " "
	}
	return line + style.Render(Cut(text, room))
}

// Took formats a duration in milliseconds.
func Took(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%d ms", ms)
	}
	return fmt.Sprintf("%.1f s", float64(ms)/1000)
}

// Wrap breaks plain text at word boundaries.
func Wrap(s string, width int) string { return lipgloss.Wrap(s, max(width, 10), " ") }

// Cut shortens text to fit, marking the cut.
func Cut(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}

// Compare lists what differs between two networks, blocked sites first.
func (t Theme) Compare(a, b report.Report, changes []report.Change, width int) string {
	name := min(max(width/3, 16), 30)
	room := max((width-name-4)/2, 10)
	row := func(site, first, second string) string {
		return pad(Cut(site, name), name) + "  " + pad(first, room) + "  " + second
	}
	cell := func(v diagnose.Verdict) string {
		return t.Group(v.Code.Group()).Render(pad(Cut(v.Title, room), room))
	}
	var differ []string
	blocked, same := 0, 0
	for _, c := range changes {
		if c.Conclusion == "Open on both" || c.Conclusion == "Fails on both" {
			same++
			continue
		}
		if c.Blocked {
			blocked++
		}
		style := t.Muted
		if c.Blocked {
			style = t.Bad
		}
		differ = append(differ, row(c.Site, cell(c.Before), cell(c.After)), "  "+style.Render(c.Conclusion), "")
	}
	lines := []string{t.Text.Bold(true).Render(row("", Cut(a.Label, room), Cut(b.Label, room))), ""}
	lines = append(lines, differ...)
	total := t.Muted.Render(fmt.Sprintf("%d the same on both", same))
	if blocked > 0 {
		total = t.Bad.Bold(true).Render(fmt.Sprint(blocked)) + t.Muted.Render(" blocked on one network only  ·  ") + total
	}
	return strings.Join(append(lines, total), "\n")
}
