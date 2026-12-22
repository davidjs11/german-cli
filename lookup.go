package main

import (
	"context"
	"net/url"
	"runtime"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// WordReference dictionaries, as they appear in its addresses.
var dictionaries = []struct{ key, name string }{
	{"deen", "German → English"},
	{"ende", "English → German"},
}

type openedMsg struct {
	link string
	err  error
}

// lookupURL is a word's page, or the dictionary's main page without a word.
func lookupURL(dictionary, word string) string {
	return "https://www.wordreference.com/" + dictionary + "/" + url.PathEscape(word)
}

// lookupBox is a small window, over any screen, asking what to look up. The
// result opens in the browser: the site does not let programs read its pages.
type lookupBox struct {
	input      textinput.Model
	dictionary int
}

func (a *App) openLookup() tea.Cmd {
	if _, open := a.top().(*lookupBox); open {
		return nil
	}
	l := &lookupBox{input: textinput.New()}
	l.input.Prompt = ""
	l.input.CharLimit = 60
	l.input.SetWidth(30)
	a.push(l)
	return l.input.Focus()
}

func (l *lookupBox) title() string { return "wordreference" }

func (l *lookupBox) help() string {
	return "enter open in the browser  tab change direction  esc close"
}

func (l *lookupBox) typing() bool { return true }

func (l *lookupBox) update(a *App, msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "esc":
			return l.close(a)
		case "tab":
			l.dictionary = (l.dictionary + 1) % len(dictionaries)
			return nil
		case "enter":
			link := lookupURL(dictionaries[l.dictionary].key, strings.TrimSpace(l.input.Value()))
			a.notice = "Opening WordReference in your browser"
			return tea.Batch(l.close(a), func() tea.Msg {
				opener := "xdg-open"
				if runtime.GOOS == "darwin" {
					opener = "open"
				}
				return openedMsg{link, command(context.Background(), opener, link)}
			})
		}
	}
	var cmd tea.Cmd
	l.input, cmd = l.input.Update(msg)
	return cmd
}

// close returns to the screen below and restarts its blinking cursor, if any.
func (l *lookupBox) close(a *App) tea.Cmd {
	a.pop()
	if s, ok := a.top().(interface{ focus() tea.Cmd }); ok && a.typing() {
		return s.focus()
	}
	return nil
}

func (l *lookupBox) view(a *App, w, h int) string {
	t := a.theme
	const width = 48
	field := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(t.cyan).
		Padding(0, 1).Width(36).MaxHeight(3).Render(l.input.View())
	body := centered(width-4, "", field, bold(t.cyan, dictionaries[l.dictionary].name), "")
	below := a.stack[len(a.stack)-2].view(a, w, h)
	return overlay(below, box("Look up in WordReference", body, width, lipgloss.Height(body)+2, t.cyan), w, h)
}
