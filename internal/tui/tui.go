// Package tui is the interactive app.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/akram-jemal/lynceus/internal/card"
	"github.com/akram-jemal/lynceus/internal/catalog"
	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
	"github.com/akram-jemal/lynceus/internal/ui"
)

const (
	maxWidth  = 84
	frameRate = 60 * time.Millisecond
)

type screen int

const (
	home screen = iota
	scan
	detail
)

// Options configure the app.
type Options struct {
	Version string
	Label   string
	Net     *diagnose.Network
	// SaveDir is where reports go. Open shows a saved report.
	SaveDir string
	Open    func(path string) error
}

// Model is the whole app.
type Model struct {
	opts   Options
	theme  ui.Theme
	width  int
	height int
	frame  int
	screen screen

	input  textinput.Model
	groups []catalog.Group
	group  int // -1 while the text field has focus
	err    string

	base     *diagnose.Baseline
	baseline func() diagnose.Baseline

	run     int
	title   string
	targets []diagnose.Target
	results []diagnose.Result
	done    []bool
	left    int
	cancel  context.CancelFunc
	events  chan event

	cursor int
	top    int // first visible row or line
	single bool
	show   ui.Detail
	toast  string
}

type (
	tick        time.Time
	baselineMsg diagnose.Baseline
	event       struct {
		run    int
		index  int
		step   diagnose.Step
		result *diagnose.Result
	}
	finished int
	saved    struct {
		what, path string
		err        error
	}
)

// New creates the app on its home screen.
func New(opts Options) Model {
	m := Model{opts: opts, groups: catalog.Groups(), group: -1, width: 80, height: 24}
	m.input = textinput.New()
	m.input.Prompt = "› "
	m.input.Placeholder = "Type any website, like discord.com"
	m.input.CharLimit = 4000
	m.setTheme(true)
	m.input.Focus()
	m.baseline = checkOnce(opts.Net)
	return m
}

// Run opens the app and blocks until it closes.
func Run(opts Options) error {
	_, err := tea.NewProgram(New(opts)).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	return err
}

func checkOnce(n *diagnose.Network) func() diagnose.Baseline {
	return sync.OnceValue(func() diagnose.Baseline { return diagnose.CheckBaseline(context.Background(), n) })
}

func (m *Model) setTheme(dark bool) {
	m.theme = ui.NewTheme(dark)
	styles := textinput.DefaultStyles(dark)
	for _, s := range []*textinput.StyleState{&styles.Focused, &styles.Blurred} {
		s.Prompt, s.Text, s.Placeholder = m.theme.Brand.Bold(true), m.theme.Text, m.theme.Muted
	}
	styles.Cursor.Color = m.theme.Brand.GetForeground()
	m.input.SetStyles(styles)
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, textinput.Blink, m.checkComputer(), nextFrame())
}

func nextFrame() tea.Cmd { return tea.Tick(frameRate, func(t time.Time) tea.Msg { return tick(t) }) }

func (m Model) checkComputer() tea.Cmd {
	check := m.baseline
	return func() tea.Msg { return baselineMsg(check()) }
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.input.SetWidth(m.column() - 8)
		m.follow()
		return m, nil
	case tea.BackgroundColorMsg:
		m.setTheme(msg.IsDark())
		return m, nil
	case tick:
		m.frame++
		return m, nextFrame()
	case baselineMsg:
		base := diagnose.Baseline(msg)
		m.base = &base
		return m, nil
	case event:
		if msg.run != m.run {
			return m, nil
		}
		if msg.result != nil {
			m.results[msg.index], m.done[msg.index] = *msg.result, true
			m.left--
		} else {
			for i := range m.results[msg.index].Steps {
				if m.results[msg.index].Steps[i].ID == msg.step.ID {
					m.results[msg.index].Steps[i] = msg.step
				}
			}
		}
		return m, wait(m.events, m.run)
	case finished:
		return m, nil
	case saved:
		m.toast = msg.what + " saved to " + msg.path
		if msg.err != nil {
			m.toast = msg.what + " could not be saved: " + msg.err.Error()
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.key(msg)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) key(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if k.String() == "ctrl+c" {
		m.stop()
		return m, tea.Quit
	}
	if m.screen == home {
		return m.homeKey(k)
	}
	m.toast = ""
	switch k.String() {
	case "q":
		m.stop()
		return m, tea.Quit
	case "esc", "backspace":
		if m.screen == detail && !m.single {
			m.screen, m.top = scan, 0
			m.follow()
			return m, nil
		}
		m.stop()
		m.screen, m.group, m.top, m.err = home, -1, 0, ""
		m.input.Reset()
		return m, m.input.Focus()
	case "r":
		m.baseline = checkOnce(m.opts.Net)
		cmd := m.start(m.title, m.targets)
		return m, tea.Batch(m.checkComputer(), cmd)
	case "s", "c":
		if m.left == 0 && m.base != nil {
			return m, m.save(k.String() == "c")
		}
		m.toast = "This is ready when every check has finished"
		return m, nil
	}
	if m.screen == scan {
		switch k.String() {
		case "up", "k":
			m.cursor--
		case "down", "j":
			m.cursor++
		case "pgup":
			m.cursor -= m.rows()
		case "pgdown", "space":
			m.cursor += m.rows()
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			m.cursor = len(m.targets) - 1
		case "enter", "right", "l":
			m.screen, m.top = detail, 0
			return m, nil
		}
		m.follow()
		return m, nil
	}
	switch k.String() {
	case "e":
		m.show.Evidence = !m.show.Evidence
	case "l":
		m.show.Learn = !m.show.Learn
	case "up", "k":
		m.top--
	case "down", "j":
		m.top++
	case "pgup":
		m.top -= m.height / 2
	case "pgdown", "space":
		m.top += m.height / 2
	}
	m.top = min(max(m.top, 0), max(m.detailHeight()-m.bodyHeight(), 0))
	return m, nil
}

func (m Model) homeKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		if m.input.Value() == "" && m.group < 0 {
			return m, tea.Quit
		}
		m.input.Reset()
		m.group, m.err = -1, ""
		return m, m.input.Focus()
	case "tab", "down":
		m.group = (m.group+2)%(len(m.groups)+1) - 1
	case "shift+tab", "up":
		m.group = (m.group+len(m.groups)+1)%(len(m.groups)+1) - 1
	case "right":
		if m.group >= 0 {
			m.group = (m.group + 1) % len(m.groups)
		}
	case "left":
		if m.group >= 0 {
			m.group = (m.group + len(m.groups) - 1) % len(m.groups)
		}
	case "enter":
		if m.group >= 0 {
			g := m.groups[m.group]
			targets, _ := Targets(g.Sites)
			return m, m.start(g.Name, targets)
		}
		targets, err := Targets(strings.FieldsFunc(m.input.Value(), func(r rune) bool { return r == ' ' || r == ',' }))
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		title := targets[0].Addr()
		if len(targets) > 1 {
			title = "Your list"
		}
		return m, m.start(title, targets)
	default:
		if m.group >= 0 && k.Text == "" {
			return m, nil
		}
		// Typing always goes to the text field.
		m.group, m.err = -1, ""
		focus := m.input.Focus()
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		return m, tea.Batch(focus, cmd)
	}
	m.err = ""
	if m.group >= 0 {
		m.input.Blur()
		return m, nil
	}
	if k.String() == "left" || k.String() == "right" {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(k)
		return m, cmd
	}
	return m, m.input.Focus()
}

// Targets parses a list of websites and drops repeats.
func Targets(inputs []string) ([]diagnose.Target, error) {
	var targets []diagnose.Target
	seen := map[diagnose.Target]bool{}
	for _, in := range inputs {
		t, err := diagnose.ParseTarget(in)
		if err != nil {
			return nil, err
		}
		if !seen[t] {
			seen[t] = true
			targets = append(targets, t)
		}
	}
	if len(targets) == 0 {
		_, err := diagnose.ParseTarget("")
		return nil, err
	}
	return targets, nil
}

func (m *Model) stop() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.run++ // Late events from the old run are ignored.
}

func (m *Model) start(title string, targets []diagnose.Target) tea.Cmd {
	m.stop()
	m.title, m.targets, m.toast = title, targets, ""
	m.single = len(targets) == 1
	m.screen = scan
	if m.single {
		m.screen = detail
	}
	m.cursor, m.top, m.left = 0, 0, len(targets)
	m.results = make([]diagnose.Result, len(targets))
	m.done = make([]bool, len(targets))
	for i, t := range targets {
		m.results[i] = diagnose.Result{Name: t.Name, Host: t.Host, Port: t.Port}
		for _, id := range diagnose.StepOrder {
			m.results[i].Steps = append(m.results[i].Steps, diagnose.Step{ID: id, Status: diagnose.Pending})
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	// Each site sends far fewer events than this, so a sender never blocks
	// after the reader has moved on to another run.
	events := make(chan event, 32*len(targets))
	m.events = events
	run, check, network := m.run, m.baseline, m.opts.Net
	go func() {
		defer close(events)
		engine := &diagnose.Engine{Net: network, Base: check()}
		engine.Scan(ctx, targets,
			func(i int, s diagnose.Step) { events <- event{run: run, index: i, step: s} },
			func(i int, r diagnose.Result) { events <- event{run: run, index: i, result: &r} })
	}()
	return wait(events, run)
}

func wait(events chan event, run int) tea.Cmd {
	return func() tea.Msg {
		if e, ok := <-events; ok {
			return e
		}
		return finished(run)
	}
}

// save writes the results as a report page, or as a picture to post.
func (m Model) save(picture bool) tea.Cmd {
	results := m.results
	if m.screen == detail {
		results = results[m.cursor : m.cursor+1]
	}
	r, opts := report.New(m.opts.Version, m.opts.Label, *m.base, results), m.opts
	return func() tea.Msg {
		what := "Report"
		var path string
		var err error
		if picture {
			what = "Picture"
			path, err = card.Save(opts.SaveDir, r)
		} else {
			path, _, err = r.Save(opts.SaveDir)
		}
		if err == nil && opts.Open != nil {
			// A saved file is still useful when nothing can open it here.
			_ = opts.Open(path)
		}
		return saved{what, path, err}
	}
}

// OpenFile shows a file in the default application.
func OpenFile(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// DefaultSaveDir is a visible folder in the user's home.
func DefaultSaveDir() string {
	if dir, err := os.UserHomeDir(); err == nil {
		return filepath.Join(dir, "lynceus-reports")
	}
	return "lynceus-reports"
}

func (m Model) column() int { return max(min(m.width-4, maxWidth), 24) }

func (m Model) View() tea.View {
	var body, help string
	switch m.screen {
	case home:
		body, help = m.homeView(), m.keys("enter", "check", "tab", "groups", "esc", "quit")
		if m.group >= 0 {
			help = m.keys("enter", "check group", "←→", "choose", "esc", "back")
		}
	case scan:
		body, help = m.scanView(), m.keys("↑↓", "move", "enter", "details", "s", "report", "c", "card", "r", "again", "esc", "back")
	case detail:
		body, help = m.detailView(), m.keys("e", "evidence", "l", "learn", "s", "report", "c", "card", "r", "again", "esc", "back")
	}
	foot := help
	if m.toast != "" {
		foot = m.theme.Brand.Render(ui.Cut(m.toast, m.column()))
	}
	lines := strings.Split(body, "\n")
	room := m.bodyHeight()
	if m.screen == detail && len(lines) > room {
		top := min(m.top, len(lines)-room)
		lines = lines[top:]
	}
	lines = lines[:min(len(lines), room)]
	for len(lines) < room {
		lines = append(lines, "")
	}
	content := strings.Join(lines, "\n") + "\n\n" + foot
	block := lipgloss.NewStyle().Width(m.column()).Render(content)
	margin := strings.Repeat(" ", max((m.width-m.column())/2, 0))
	block = margin + strings.ReplaceAll(block, "\n", "\n"+margin)
	v := tea.NewView("\n" + block)
	v.AltScreen = true
	v.WindowTitle = "Lynceus"
	return v
}

// bodyHeight leaves room for the top margin, a gap and the key hints.
func (m Model) bodyHeight() int { return max(m.height-4, 3) }

func (m Model) keys(pairs ...string) string {
	var parts []string
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, m.theme.Text.Bold(true).Render(pairs[i])+" "+m.theme.Muted.Render(pairs[i+1]))
	}
	line := strings.Join(parts, "   ")
	for lipgloss.Width(line) > m.column() && len(parts) > 1 {
		parts = append(parts[:len(parts)-2], parts[len(parts)-1])
		line = strings.Join(parts, "   ")
	}
	return line
}

func (m Model) homeView() string {
	t, width := m.theme, m.column()
	border := t.Brand
	if m.group >= 0 {
		border = t.Faint
	}
	field := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border.GetForeground()).
		Padding(0, 1).Width(width).Render(m.input.View())
	hint := t.Muted.Render("Paste several to check them together")
	if m.err != "" {
		hint = t.Bad.Render(ui.Cut(m.err, width-2))
	}

	var chips, line []string
	used := 0
	for i, g := range m.groups {
		label := fmt.Sprintf("%s %d", g.Name, len(g.Sites))
		chip := t.Text.Render(g.Name) + t.Muted.Render(fmt.Sprintf(" %d", len(g.Sites)))
		if i == m.group {
			chip = t.Brand.Bold(true).Reverse(true).Render(" " + label + " ")
		} else {
			chip = " " + chip + " "
		}
		if used+len(label)+3 > width && len(line) > 0 {
			chips, line, used = append(chips, strings.Join(line, " ")), nil, 0
		}
		line, used = append(line, chip), used+len(label)+3
	}
	chips = append(chips, strings.Join(line, " "))

	computer := t.Spin(m.frame) + " " + t.Muted.Render("Checking this computer")
	if m.base != nil {
		computer = t.Computer(*m.base, true)
		if problem := ui.ComputerProblem(*m.base); problem != "" {
			computer += "\n" + t.Bad.Render(problem)
		}
	}
	parts := []string{t.Logo(m.opts.Version), "", field, " " + hint, "",
		t.Muted.Render("Or check a group"), strings.Join(chips, "\n"), ""}
	if m.height >= 21 {
		parts = append(parts, t.Muted.Render("This computer"))
	}
	return strings.Join(append(parts, lipgloss.NewStyle().Width(width).Render(computer)), "\n")
}

func (m Model) rows() int { return max(m.bodyHeight()-7, 1) }

// follow keeps the selected row in view.
func (m *Model) follow() {
	if m.screen != scan {
		return
	}
	m.cursor = min(max(m.cursor, 0), max(len(m.targets)-1, 0))
	rows := m.rows()
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+rows {
		m.top = m.cursor - rows + 1
	}
	m.top = min(m.top, max(len(m.targets)-rows, 0))
}

func (m Model) scanView() string {
	t, width := m.theme, m.column()
	total, complete := len(m.targets), len(m.targets)-m.left
	count := fmt.Sprintf("%d of %d", complete, total)
	head := t.Text.Bold(true).Render(m.title)
	head += strings.Repeat(" ", max(width-lipgloss.Width(head)-len(count), 1)) + t.Muted.Render(count)
	filled := width * complete / total
	bar := t.Brand.Render(strings.Repeat("━", filled)) + t.Faint.Render(strings.Repeat("━", width-filled))
	lines := []string{head, bar, ""}

	rows := m.rows()
	for i := m.top; i < min(m.top+rows, total); i++ {
		pointer := "  "
		if i == m.cursor {
			pointer = t.Brand.Bold(true).Render("▌ ")
		}
		lines = append(lines, pointer+t.Row(m.results[i], m.done[i], width-2, m.frame))
	}
	var finished []diagnose.Result
	for i, r := range m.results {
		if m.done[i] {
			finished = append(finished, r)
		}
	}
	lines = append(lines, "", ansi.Truncate(t.Summary(finished), width, "…"))
	if m.left == 0 {
		if g := t.Grade(report.GradeOf(m.results)); g != "" {
			lines = append(lines, "", g)
		}
	}
	return strings.Join(lines, "\n")
}

func (m Model) detailView() string {
	t, width := m.theme, m.column()
	r := m.results[m.cursor]
	target := m.targets[m.cursor]
	head := t.Text.Bold(true).Render(ui.Cut(target.Addr(), width-10))
	took := ""
	if m.done[m.cursor] {
		took = ui.Took(r.MS)
	}
	head += strings.Repeat(" ", max(width-lipgloss.Width(head)-len(took), 1)) + t.Muted.Render(took)
	parts := []string{head, "", t.Path(r.Steps, width, m.frame), "", ""}
	conclusion := t.Muted.Render("Following the connection, one layer at a time")
	if m.base == nil {
		conclusion = t.Muted.Render("Checking this computer first")
	}
	if m.done[m.cursor] {
		conclusion = t.Verdict(r.Verdict, width)
	}
	return strings.Join(append(parts, conclusion, "", t.Steps(r, width, m.frame, m.show)), "\n")
}

func (m Model) detailHeight() int { return lipgloss.Height(m.detailView()) }
