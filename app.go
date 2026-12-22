package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	minWidth  = 80
	minHeight = 18
	maxWidth  = 110
)

// screen is one full-window view. Screens are stacked; esc goes back.
type screen interface {
	title() string
	help() string // "key action" pairs separated by two spaces
	update(a *App, msg tea.Msg) tea.Cmd
	view(a *App, w, h int) string
}

type App struct {
	data     *Data
	progress *Progress
	theme    theme
	stack    []screen
	voice    *Voice
	history  *History
	tutor    *Tutor
	w, h     int
	notice   string // one-off message in the footer
	err      error  // reported after leaving the full-screen view
}

func newApp(d *Data, p *Progress) *App {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	voice := &Voice{dir: filepath.Join(filepath.Dir(p.path), "voice"), cache: filepath.Join(cache, "german")}
	dir := filepath.Dir(p.path)
	return &App{
		history: &History{path: filepath.Join(dir, "history.jsonl")},
		tutor:   &Tutor{path: filepath.Join(dir, "tutor.json"), ask: askClaude},
		voice:   voice, data: d, progress: p, theme: newTheme(true), stack: []screen{&home{}},
	}
}

func (a *App) top() screen { return a.stack[len(a.stack)-1] }

func (a *App) push(s screen) { a.stack = append(a.stack, s) }

func (a *App) pop() tea.Cmd {
	if len(a.stack) == 1 {
		return tea.Quit
	}
	a.stack = a.stack[:len(a.stack)-1]
	return nil
}

// save stores progress; losing it silently would be worse than stopping.
func (a *App) save() tea.Cmd {
	if err := a.progress.Save(); err != nil {
		a.err = fmt.Errorf("could not save progress: %w", err)
		return tea.Quit
	}
	return nil
}

// typing reports whether letters belong to an answer rather than being shortcuts.
func (a *App) typing() bool {
	t, ok := a.top().(interface{ typing() bool })
	return ok && t.typing()
}

// listen pronounces what is on the screen, unless that would give it away.
func (a *App) listen() tea.Cmd {
	s, ok := a.top().(speaker)
	if !ok {
		return nil
	}
	text := s.speech()
	if text == "" {
		if s, ok := s.(*session); ok {
			a.notice = "Answer first, then you can listen to it."
			if s.exam {
				a.notice = "There is no listening in a test."
			}
		}
		return nil
	}
	return a.voice.speak(text)
}

func (a *App) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		return a, nil
	case tea.BackgroundColorMsg:
		a.theme = newTheme(msg.IsDark())
		return a, nil
	case reviewMsg:
		return a, a.receiveReview(msg)
	case openedMsg:
		if msg.err != nil {
			a.notice = "Couldn't open a browser. The address is " + msg.link
		}
		return a, nil
	case spokenMsg:
		if msg.gen == a.voice.gen {
			a.voice.busy = false
			if msg.err != nil {
				a.notice = "Can't play audio: " + msg.err.Error()
			}
		}
		return a, nil
	case tea.KeyPressMsg:
		a.notice = ""
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}
		if k := msg.String(); k == "ctrl+p" || (k == "p" && !a.typing()) {
			return a, a.listen()
		}
		if k := msg.String(); k == "ctrl+l" || (k == "w" && !a.typing()) {
			return a, a.openLookup()
		}
	}
	return a, a.top().update(a, msg)
}

func (a *App) View() tea.View {
	v := tea.NewView(a.render())
	v.AltScreen = true
	v.WindowTitle = "german"
	return v
}

func (a *App) render() string {
	if a.w == 0 {
		return ""
	}
	if a.w < minWidth || a.h < minHeight {
		msg := fmt.Sprintf("Please enlarge the window\nto at least %d × %d", minWidth, minHeight)
		return lipgloss.Place(a.w, a.h, lipgloss.Center, lipgloss.Center, msg)
	}
	w := min(a.w, maxWidth)
	body := a.top().view(a, w, a.h-2)
	body = lipgloss.Place(a.w, a.h-2, lipgloss.Center, lipgloss.Top, body)
	return a.header() + "\n" + body + "\n" + a.footer()
}

func (a *App) header() string {
	t := a.theme
	bar := lipgloss.NewStyle().Background(t.bar)
	stripe := func(c string) string {
		return bar.Foreground(lipgloss.Color(c)).Render("██")
	}
	left := bar.Render(" ") + stripe("#000000") + stripe("#DD0000") + stripe("#FFCC00") +
		bar.Bold(true).Render("  Deutsch") + bar.Foreground(t.dim).Render("  "+a.top().title())
	right := ""
	if a.tutor.busy {
		right = bar.Foreground(t.orange).Render(" tutor is writing ")
	} else if a.tutor.unread() {
		right = bar.Foreground(t.green).Bold(true).Render(" ● review ready ")
	}
	if a.voice.busy {
		speed := " ♪ "
		if a.voice.slow {
			speed = " ♪ slowly "
		}
		right += bar.Foreground(t.yellow).Bold(true).Render(speed)
	}
	return left + bar.Render(strings.Repeat(" ", max(0, a.w-lipgloss.Width(left+right)))) + right
}

func (a *App) footer() string {
	t := a.theme
	bar := lipgloss.NewStyle().Background(t.bar)
	line := bar.Render(" ")
	if a.notice != "" {
		line += bar.Foreground(t.orange).Bold(true).Render(a.notice)
	} else {
		// The dictionary works everywhere; mention it wherever there is room.
		help, extra := a.top().help(), "  w wordreference"
		if a.typing() {
			extra = "  ctrl+l wordreference"
		}
		if _, open := a.top().(*lookupBox); open {
			extra = ""
		}
		if n := lipgloss.Width(help+extra) + strings.Count(help+extra, "  ") + 1; n <= a.w {
			help += extra
		}
		for pair := range strings.SplitSeq(help, "  ") {
			key, action, _ := strings.Cut(pair, " ")
			line += bar.Foreground(t.cyan).Bold(true).Render(key) +
				bar.Foreground(t.dim).Render(" "+action+"   ")
		}
	}
	line = ansi.Truncate(line, a.w, "")
	return line + bar.Render(strings.Repeat(" ", max(0, a.w-lipgloss.Width(line))))
}
