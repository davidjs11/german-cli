package main

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// reader pages through cheatsheets and the tutor's reviews.
type reader struct {
	section int
	count   int
	at      int
	scroll  int
	page    func(t theme, i int) (title, body string)
}

func newSheetReader(at int) *reader {
	names := sheetNames()
	return &reader{section: secSheets, count: len(names), at: at,
		page: func(t theme, i int) (string, string) {
			title, body, _ := readSheet(names[i])
			return title, t.sheet(strings.TrimRight(body, "\n"))
		}}
}

func (r *reader) title() string { return strings.ToLower(sectionNames[r.section]) }

func (r *reader) help() string { return "←→ previous/next  ↑↓ scroll  esc back" }

func (r *reader) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	turn := func(by int) { r.at, r.scroll = (r.at+by+r.count)%r.count, 0 }
	switch key.String() {
	case "esc", "q", "backspace":
		return a.pop()
	case "left", "h":
		turn(-1)
	case "right", "l", "enter":
		turn(1)
	case "up", "k":
		r.scroll--
	case "down", "j":
		r.scroll++
	case "pgup":
		r.scroll -= 10
	case "pgdown", "space":
		r.scroll += 10
	}
	return nil
}

func (r *reader) view(a *App, w, h int) string {
	title, body := r.page(a.theme, r.at)
	body = lipgloss.NewStyle().Width(w - 4).Render(body) // wraps on narrow windows
	lines := strings.Split("\n"+body, "\n")
	r.scroll = max(0, min(r.scroll, len(lines)-(h-2)))
	more := ""
	if len(lines)-r.scroll > h-2 {
		more = " ↓"
	}
	return box(fmt.Sprintf("%s  %d/%d%s", title, r.at+1, r.count, more),
		strings.Join(lines[r.scroll:], "\n"), w, h, a.theme.section(r.section))
}
