package main

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Message is a song, joke or tip. See data/messages.txt.
type Message struct{ Kind, Text, Sub, Note string }

func loadMessages() ([]Message, error) {
	var out []Message
	err := eachLine("data/messages.txt", func(_ string, f []string) error {
		if len(f) != 4 || f[1] == "" {
			return fmt.Errorf("expected: kind | text | second line | note")
		}
		if f[0] != "song" && f[0] != "joke" && f[0] != "tip" {
			return fmt.Errorf("unknown kind %q", f[0])
		}
		out = append(out, Message{f[0], f[1], f[2], f[3]})
		return nil
	})
	return out, err
}

// greeting is a small window over the main screen when the app opens. Any key
// closes it and does what it normally does there.
type greeting struct {
	messages []Message
	at       int
}

func newGreeting(d *Data) *greeting { return &greeting{d.Messages, rand.IntN(len(d.Messages))} }

func (g *greeting) title() string { return "" }

func (g *greeting) help() string {
	if g.speech() == "" {
		return "enter close  n another one"
	}
	return "enter close  n another one  p listen"
}

func (g *greeting) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch key.String() {
	case "n":
		if n := len(g.messages); n > 1 {
			g.at = (g.at + 1 + rand.IntN(n-1)) % n // never the same one again
		}
		return nil
	case "enter", "esc", "space":
		return a.pop()
	}
	a.pop()
	return a.top().update(a, msg)
}

func (g *greeting) view(a *App, w, h int) string {
	t := a.theme
	m := g.messages[g.at]
	const width = 60
	var title string
	var c color.Color
	switch m.Kind {
	case "song":
		title, c = "♪ A song for you", t.die
	case "joke":
		title, c = "Ein Witz", t.yellow
	default:
		title, c = "A tip", t.green
	}
	text := lipgloss.NewStyle().Bold(true)
	if m.Kind != "tip" {
		text = text.Foreground(c)
	}
	lines := []string{"", text.Render(m.Text)}
	if m.Sub != "" {
		lines = append(lines, m.Sub)
	}
	if m.Note != "" {
		lines = append(lines, "", fg(t.dim, m.Note))
	}
	body := centered(width-4, append(lines, "")...)
	window := box(title, body, width, strings.Count(body, "\n")+3, c)

	return lipgloss.NewCompositor(
		lipgloss.NewLayer(a.stack[0].view(a, w, h)),
		lipgloss.NewLayer(window).X((w-width)/2).Y(max(0, (h-lipgloss.Height(window))/2)).Z(1),
	).Render()
}

// speech reads song titles and jokes; tips are in English.
func (g *greeting) speech() string {
	if m := g.messages[g.at]; m.Kind != "tip" {
		return m.Text
	}
	return ""
}
