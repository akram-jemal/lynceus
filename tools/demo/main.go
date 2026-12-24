// Demo records the real app and writes the pictures used in the README.
//
//	go run ./tools/demo assets
//
// Every check runs against the live internet. To show a blocked site, the
// recorder makes this computer's DNS deny that reddit.com exists.
package main

import (
	"context"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/akram-jemal/lynceus/internal/card"
	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
	"github.com/akram-jemal/lynceus/internal/tui"
)

const (
	columns, lines = 88, 26
	cellW, cellH   = 9.0, 20.0
	pad            = 22.0
	blocked        = "reddit.com"
)

type frame struct {
	at      time.Duration
	content string
}

type recorder struct {
	tea.Model
	mu     *sync.Mutex
	start  time.Time
	frames *[]frame
}

func (r recorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := r.Model.Update(msg)
	r.Model = next
	return r, cmd
}

func (r recorder) View() tea.View {
	v := r.Model.View()
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := len(*r.frames); n == 0 || (*r.frames)[n-1].content != v.Content {
		*r.frames = append(*r.frames, frame{time.Since(r.start), v.Content})
	}
	return v
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: go run ./tools/demo FOLDER")
	}
	dir := os.Args[1]
	n := diagnose.SystemNetwork(true)
	lookup := n.LookupSystem
	n.LookupSystem = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if host == blocked || strings.HasSuffix(host, "."+blocked) {
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}
		return lookup(ctx, host)
	}

	site := record(n, func(send func(string), pause func(time.Duration)) {
		pause(1500 * time.Millisecond)
		for _, c := range blocked {
			send(string(c))
			pause(75 * time.Millisecond)
		}
		pause(350 * time.Millisecond)
		send("enter")
		pause(6 * time.Second)
	})
	write(filepath.Join(dir, "demo.svg"), animate(site))
	group := record(n, func(send func(string), pause func(time.Duration)) {
		pause(1200 * time.Millisecond)
		send("tab")
		send("right")
		send("enter")
		pause(7 * time.Second)
	})
	write(filepath.Join(dir, "scan.svg"), still(group[len(group)-1].content))

	base := diagnose.CheckBaseline(context.Background(), n)
	targets, err := tui.Targets([]string{blocked, "discord.com", "www.youtube.com", "github.com", "open.spotify.com", "www.netflix.com"})
	if err != nil {
		log.Fatal(err)
	}
	results := (&diagnose.Engine{Net: n, Base: base}).Scan(context.Background(), targets, nil, nil)
	f, err := os.Create(filepath.Join(dir, "sample-report.html"))
	if err != nil {
		log.Fatal(err)
	}
	if err := report.New("1.3.0", "Demo network", base, results).WriteHTML(f); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	picture, err := os.Create(filepath.Join(dir, "card.png"))
	if err != nil {
		log.Fatal(err)
	}
	if err := card.Write(picture, report.New("1.3.0", "", base, results[:1])); err != nil {
		log.Fatal(err)
	}
	if err := picture.Close(); err != nil {
		log.Fatal(err)
	}
}

func write(path, content string) {
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		log.Fatal(err)
	}
}

func record(n *diagnose.Network, script func(func(string), func(time.Duration))) []frame {
	var frames []frame
	r := recorder{tui.New(tui.Options{Version: "v1.3.0", Net: n}), &sync.Mutex{}, time.Now(), &frames}
	in, hold := io.Pipe()
	defer hold.Close()
	p := tea.NewProgram(r, tea.WithInput(in), tea.WithOutput(io.Discard), tea.WithWindowSize(columns, lines), tea.WithoutSignals())
	go func() {
		p.Send(tea.WindowSizeMsg{Width: columns, Height: lines})
		special := map[string]rune{"enter": tea.KeyEnter, "tab": tea.KeyTab, "right": tea.KeyRight}
		script(func(key string) {
			k := tea.Key{Text: key}
			if code, found := special[key]; found {
				k = tea.Key{Code: code}
			} else {
				k.Code = rune(key[0])
			}
			p.Send(tea.KeyPressMsg(k))
		}, time.Sleep)
		p.Quit()
	}()
	if _, err := p.Run(); err != nil {
		log.Fatal(err)
	}
	return frames
}

func size() (w, h float64) { return columns*cellW + 2*pad, lines*cellH + 2*pad + 24 }

func open(style string) string {
	w, h := size()
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g" role="img" aria-label="Lynceus running in a terminal">`+
		`<style>text{font:14.6px ui-monospace,"SF Mono",Menlo,"DejaVu Sans Mono",Consolas,monospace;white-space:pre}.b{font-weight:700}%s</style>`+
		`<rect width="%g" height="%g" rx="14" fill="#0b0b0b"/>`+
		`<g fill="#3a3a3a"><circle cx="24" cy="22" r="6"/><circle cx="44" cy="22" r="6"/><circle cx="64" cy="22" r="6"/></g>`, w, h, style, w, h)
}

func still(content string) string { return open("") + draw(content) + "</svg>\n" }

// animate keeps up to about twelve frames a second and loops.
func animate(frames []frame) string {
	const step, hold = 85 * time.Millisecond, 4500 * time.Millisecond
	kept := frames[:0:0]
	for _, f := range frames {
		if n := len(kept); n > 0 && f.at-kept[n-1].at < step {
			// Keep the slot and show the newer picture.
			kept[n-1].content = f.content
			continue
		}
		kept = append(kept, f)
	}
	kept = slices.CompactFunc(kept, func(a, b frame) bool { return a.content == b.content })
	total := kept[len(kept)-1].at + hold
	percent := func(d time.Duration) float64 { return 100 * float64(d) / float64(total) }
	var css, body strings.Builder
	for i, f := range kept {
		from, to := percent(f.at), 100.0
		if i == 0 {
			from = 0
		}
		if i+1 < len(kept) {
			to = percent(kept[i+1].at)
		}
		// With step-end timing, each keyframe holds until the next one.
		fmt.Fprintf(&css, `@keyframes k%d{`, i)
		if from > 0 {
			css.WriteString(`0%{visibility:hidden}`)
		}
		fmt.Fprintf(&css, `%.3f%%{visibility:visible}`, from)
		if to < 100 {
			fmt.Fprintf(&css, `%.3f%%{visibility:hidden}`, to)
		}
		css.WriteString("}")
		fmt.Fprintf(&body, `<g id="f%d" class="f" style="animation-name:k%d">%s</g>`, i, i, draw(f.content))
	}
	return open(fmt.Sprintf(`.f{visibility:hidden;animation:%.2fs step-end infinite}%s`+
		`@media(prefers-reduced-motion:reduce){.f{animation:none}#f%d{visibility:visible}}`, total.Seconds(), css.String(), len(kept)-1)) +
		body.String() + "</svg>\n"
}

var escape = regexp.MustCompile("\x1b\\[([0-9;:]*)m|\x1b\\[[0-9;?]*[A-Za-z]")

type style struct {
	fg, bg        string
	bold, reverse bool
}

func (s *style) apply(codes string) {
	parts := strings.Split(codes, ";")
	for i := 0; i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		switch {
		case n == 0:
			*s = style{}
		case n == 1:
			s.bold = true
		case n == 7:
			s.reverse = true
		case n == 22:
			s.bold = false
		case n == 27:
			s.reverse = false
		case n == 39:
			s.fg = ""
		case n == 49:
			s.bg = ""
		case (n == 38 || n == 48) && i+4 < len(parts) && parts[i+1] == "2":
			r, _ := strconv.Atoi(parts[i+2])
			g, _ := strconv.Atoi(parts[i+3])
			b, _ := strconv.Atoi(parts[i+4])
			color := fmt.Sprintf("#%02x%02x%02x", r, g, b)
			if n == 38 {
				s.fg = color
			} else {
				s.bg = color
			}
			i += 4
		}
	}
}

func draw(content string) string {
	var out strings.Builder
	for row, line := range strings.Split(content, "\n") {
		var s style
		column := 0
		emit := func(text string) {
			if text == "" {
				return
			}
			width := lipgloss.Width(text)
			x, y := pad+float64(column)*cellW, pad+24+float64(row)*cellH
			column += width
			fg, bg := s.fg, s.bg
			if fg == "" {
				fg = "#ededed"
			}
			if s.reverse {
				if bg == "" {
					bg = "#0b0b0b"
				}
				fg, bg = bg, fg
			}
			if bg != "" {
				fmt.Fprintf(&out, `<rect x="%g" y="%g" width="%g" height="%g" fill="%s"/>`, x, y, float64(width)*cellW, cellH, bg)
			}
			trimmed := strings.TrimLeft(text, " ")
			x += float64(len(text)-len(trimmed)) * cellW
			trimmed = strings.TrimRight(trimmed, " ")
			if trimmed == "" {
				return
			}
			class := ""
			if s.bold {
				class = ` class="b"`
			}
			fmt.Fprintf(&out, `<text x="%g" y="%g" fill="%s" textLength="%g" lengthAdjust="spacingAndGlyphs"%s>%s</text>`,
				x, y+14.5, fg, float64(lipgloss.Width(trimmed))*cellW, class, html.EscapeString(trimmed))
		}
		for {
			at := escape.FindStringSubmatchIndex(line)
			if at == nil {
				emit(line)
				break
			}
			emit(line[:at[0]])
			if at[2] >= 0 {
				s.apply(line[at[2]:at[3]])
			}
			line = line[at[1]:]
		}
	}
	return out.String()
}
