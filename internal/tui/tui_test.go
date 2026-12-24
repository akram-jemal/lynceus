package tui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/akram-jemal/lynceus/internal/diagnose"
)

// unplugged is a network where every lookup and connection fails at once.
func unplugged() *diagnose.Network {
	return &diagnose.Network{
		LookupSystem: func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("unplugged") },
		Dial:         func(context.Context, string, string) (net.Conn, error) { return nil, syscall.ENETUNREACH },
	}
}

func app(t *testing.T, width, height int) Model {
	t.Helper()
	m := New(Options{Version: "v0", Net: unplugged(), SaveDir: t.TempDir()})
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return run(t, next.(Model), m.checkComputer())
}

// run executes a command and everything that follows from it.
func run(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		switch msg := msg.(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				m = run(t, m, c)
			}
		case baselineMsg, event, saved:
			next, cmd := m.Update(msg)
			return run(t, next.(Model), cmd)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a command did not finish")
	}
	return m
}

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	codes := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "down": tea.KeyDown, "up": tea.KeyUp, "right": tea.KeyRight}
	for _, k := range keys {
		msg := tea.KeyPressMsg{Text: k, Code: []rune(k)[0]}
		if code, special := codes[k]; special {
			msg = tea.KeyPressMsg{Code: code}
		}
		next, cmd := m.Update(msg)
		m = next.(Model)
		// Cursor blinking from the text field would only slow the test down.
		if k == "enter" || k == "r" || k == "s" || (k == "c" && m.screen != home) {
			m = run(t, m, cmd)
		}
	}
	return m
}

func typed(s string) []string { return append(strings.Split(s, ""), "enter") }

func text(m Model) string { return ansi.Strip(m.View().Content) }

func TestCheckOneSite(t *testing.T) {
	t.Parallel()
	m := press(t, app(t, 90, 30), typed("discord.com")...)
	if got := text(m); !strings.Contains(got, "discord.com") || !strings.Contains(got, "You are offline") {
		t.Errorf("unexpected screen:\n%s", got)
	}
	m = press(t, m, "l")
	if got := text(m); !strings.Contains(got, "dig +short discord.com") && !strings.Contains(got, "nslookup discord.com") {
		t.Errorf("learn mode shows no commands:\n%s", got)
	}
	if m = press(t, m, "esc"); m.screen != home || m.input.Value() != "" {
		t.Error("esc should return to an empty home screen")
	}
}

func TestInvalidSiteStaysOnHome(t *testing.T) {
	t.Parallel()
	m := press(t, app(t, 90, 30), typed("discord")...)
	if m.screen != home || !strings.Contains(text(m), "not a full website name") {
		t.Errorf("unexpected screen:\n%s", text(m))
	}
}

func TestSeveralSitesAndDetails(t *testing.T) {
	t.Parallel()
	m := press(t, app(t, 90, 30), typed("a.example, b.example a.example")...)
	if m.screen != scan || len(m.targets) != 2 || m.left != 0 {
		t.Fatalf("screen %d, %d targets, %d left", m.screen, len(m.targets), m.left)
	}
	m = press(t, m, "down", "enter")
	if m.screen != detail || !strings.Contains(text(m), "b.example") {
		t.Errorf("unexpected screen:\n%s", text(m))
	}
	if m = press(t, m, "esc"); m.screen != scan || m.cursor != 1 {
		t.Error("esc should return to the same row")
	}
}

func TestGroupAndReport(t *testing.T) {
	t.Parallel()
	m := press(t, app(t, 90, 30), "tab", "enter")
	if m.title != "Popular" || m.left != 0 {
		t.Fatalf("title %q, %d left", m.title, m.left)
	}
	m = press(t, m, "s")
	files, err := os.ReadDir(m.opts.SaveDir)
	if err != nil || len(files) != 2 {
		t.Errorf("got %d files, %v", len(files), err)
	}
	if !strings.Contains(text(m), "Report saved") {
		t.Errorf("no confirmation:\n%s", text(m))
	}
}

func TestCardKeySavesAPicture(t *testing.T) {
	t.Parallel()
	m := press(t, app(t, 90, 30), append(typed("a.example"), "c")...)
	files, err := os.ReadDir(m.opts.SaveDir)
	if err != nil || len(files) != 1 || !strings.HasSuffix(files[0].Name(), ".png") {
		t.Errorf("got %v, %v", files, err)
	}
	if !strings.Contains(text(m), "Picture saved") {
		t.Errorf("no confirmation:\n%s", text(m))
	}
}

func TestLateEventsAreIgnored(t *testing.T) {
	t.Parallel()
	m := press(t, app(t, 90, 30), typed("a.example")...)
	old := m.run
	m = press(t, m, "esc")
	next, _ := m.Update(event{run: old, index: 7, step: diagnose.Step{}})
	if next.(Model).screen != home {
		t.Error("an old event changed the screen")
	}
}

func TestEveryScreenFitsTheWindow(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{40, 12}, {60, 18}, {80, 24}, {200, 60}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			t.Parallel()
			m := app(t, size[0], size[1])
			screens := map[string]Model{
				"home":   m,
				"group":  press(t, m, "tab"),
				"scan":   press(t, m, "tab", "enter", "down", "down"),
				"detail": press(t, m, append(typed("a-rather-long-name.subdomain.example"), "l", "e", "down")...),
			}
			for name, m := range screens {
				lines := strings.Split(m.View().Content, "\n")
				if len(lines) > size[1] {
					t.Errorf("%s at %v is %d lines tall", name, size, len(lines))
				}
				for _, line := range lines {
					// Copyable commands may run past the edge of a narrow window.
					if w := lipgloss.Width(line); w > size[0] && !strings.Contains(line, "$ ") {
						t.Errorf("%s at %v is %d wide: %q", name, size, w, ansi.Strip(line))
					}
				}
			}
		})
	}
}
