package main

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const menuWidth = 24

const (
	secLessons = iota
	secWords
	secPractice
	secGrammar
	secSheets
	secVerbs
	secProgress
	sections
)

var sectionNames = [sections]string{"Lessons", "Words", "Practice", "Grammar", "Cheatsheets", "Verbs", "Progress"}

func (t theme) section(i int) color.Color {
	return [sections]color.Color{t.der, t.green, t.yellow, t.orange, t.cyan, t.purple, t.die}[i]
}

// home is the main screen: sections on the left, their contents on the right.
type home struct {
	section int
	focus   bool // the right-hand list has the keyboard
	cursor  [sections]int
}

// row is one line of a right-hand list.
type row struct {
	label, detail string
	open          func(a *App) tea.Cmd
}

func (h *home) title() string { return "" }

func (h *home) help() string {
	if h.focus {
		return "↑↓ move  enter open  ← back  q quit"
	}
	return "↑↓ move  enter select  q quit"
}

func (h *home) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	rows := h.rows(a)
	pos, n := &h.section, sections
	if h.focus {
		pos, n = &h.cursor[h.section], len(rows)
	}
	switch k := key.String(); k {
	case "q":
		return tea.Quit
	case "up", "k":
		*pos = (*pos + n - 1) % n
	case "down", "j":
		*pos = (*pos + 1) % n
	case "home", "g":
		*pos = 0
	case "end", "G":
		*pos = n - 1
	case "1", "2", "3", "4", "5", "6", "7":
		h.section, _ = strconv.Atoi(k)
		h.section--
		h.focus = false
	case "esc", "left", "h":
		h.focus = false
	case "enter", "right", "l", "tab":
		if !h.focus {
			h.focus = len(rows) > 0
		} else if k == "tab" {
			h.focus = false
		} else {
			return rows[*pos].open(a)
		}
	}
	return nil
}

func (h *home) rows(a *App) []row {
	t := a.theme
	var rows []row
	switch h.section {
	case secLessons:
		rows = a.lessonRows()
	case secWords:
		for _, topic := range append([]string{""}, a.data.Topics...) {
			words := a.data.In(topic)
			due, fresh := a.progress.Split(words, time.Now())
			started := len(words) - len(fresh)
			detail := t.meter(started, len(words), 14, t.cyan, t.green) +
				fg(t.dim, fmt.Sprintf(" %3d/%-3d", started, len(words)))
			if len(due) > 0 {
				detail += bold(t.orange, fmt.Sprintf(" %d due", len(due)))
			}
			name := topic
			if topic == "" {
				name = "everything"
			}
			rows = append(rows, row{name, detail, func(a *App) tea.Cmd { return a.startWords(topic) }})
		}
	case secPractice:
		rows = a.practiceRows()
	case secGrammar:
		rows = append(rows, row{"mix", fg(t.dim, "a bit of everything"),
			func(a *App) tea.Cmd { return a.startDrill("mix") }})
		for _, d := range drills {
			rows = append(rows, row{d.Name, fg(t.dim, d.Desc),
				func(a *App) tea.Cmd { return a.startDrill(d.Name) }})
		}
	case secSheets:
		for i, name := range sheetNames() {
			title, _, _ := readSheet(name)
			rows = append(rows, row{name, fg(t.dim, title), func(a *App) tea.Cmd {
				a.push(newSheetReader(i))
				return nil
			}})
		}
	case secVerbs:
		for i, v := range a.data.Verbs {
			rows = append(rows, row{v.Infinitive, fg(t.dim, v.English), func(a *App) tea.Cmd {
				a.push(newVerbReader(a.data, i))
				return nil
			}})
		}
	}
	return rows
}

func (h *home) view(a *App, w, height int) string {
	t := a.theme
	var menu []string
	for i, name := range sectionNames {
		c := t.section(i)
		if i == h.section {
			menu = append(menu, selected(c, "▸ "+name, menuWidth-4, !h.focus))
		} else {
			menu = append(menu, "  "+fg(c, name))
		}
	}
	due, fresh := a.progress.Split(a.data.Words, time.Now())
	today := strings.Join([]string{
		a.lessonToday(),
		bold(t.orange, fmt.Sprintf("%4d", len(due))) + " to review",
		bold(t.green, fmt.Sprintf("%4d", len(fresh))) + " new",
		"",
		bold(t.der, "der") + "  " + bold(t.die, "die") + "  " + bold(t.das, "das"),
	}, "\n")
	left := lipgloss.JoinVertical(lipgloss.Left,
		box("Menu", strings.Join(menu, "\n"), menuWidth, sections+2, t.dim),
		box("Today", today, menuWidth, height-sections-2, t.dim))

	c := t.section(h.section)
	inner := height - 2
	var body string
	if h.section == secProgress {
		body = a.statsView(inner)
	} else {
		body = list(h.rows(a), h.cursor[h.section], h.focus, inner, c)
	}
	border := t.dim
	if h.focus {
		border = c
	}
	right := box(sectionNames[h.section], body, w-menuWidth, height, border)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

// list shows the part of rows around the cursor that fits in height.
func list(rows []row, cur int, focus bool, height int, c color.Color) string {
	width := 13
	for _, r := range rows {
		width = max(width, lipgloss.Width(r.label))
	}
	start := max(0, min(cur-height/2, len(rows)-height))
	var out []string
	for i := start; i < min(len(rows), start+height); i++ {
		label := fmt.Sprintf("%-*s", width, rows[i].label)
		if focus && i == cur {
			label = selected(c, "▸ "+label, width+3, true)
		} else {
			label = "  " + label + " "
		}
		out = append(out, label+" "+rows[i].detail)
	}
	return strings.Join(out, "\n")
}

// selected highlights a menu entry, as a filled bar when it has the keyboard.
func selected(c color.Color, s string, w int, active bool) string {
	st := lipgloss.NewStyle().Foreground(c).Bold(true).Width(w)
	return st.Reverse(active).Render(s)
}

func (a *App) statsView(height int) string {
	t := a.theme
	const width = 18
	boxes := make([]int, len(intervals))
	for _, w := range a.data.Words {
		boxes[a.progress.Cards[w.German()].Box]++
	}
	total := len(a.data.Words)
	line := func(name string, part, total int, value string, from, to color.Color) string {
		return fmt.Sprintf("%-11s", name) + t.meter(part, total, width, from, to) + " " + fg(t.dim, value)
	}
	stages := []struct {
		name string
		n    int
		c    color.Color
	}{
		{"new", boxes[0], t.dim},
		{"learning", boxes[1] + boxes[2], t.orange},
		{"familiar", boxes[3], t.cyan},
		{"well known", boxes[4] + boxes[5], t.green},
	}
	out := []string{bold(t.green, "Words")}
	for _, s := range stages {
		out = append(out, line(s.name, s.n, total, strconv.Itoa(s.n), s.c, s.c))
	}
	gap := []string{""}
	if height < 16 {
		gap = nil // the smallest window has no room for blank lines
	}
	out = append(out, gap...)
	out = append(out, a.practiceStats(width)...)
	out = append(out, gap...)
	out = append(out, bold(t.orange, "Grammar, right first time"))
	for _, d := range drills {
		tally := a.progress.Drills[d.Name]
		n := tally.Right + tally.Wrong
		value := "not tried"
		if n > 0 {
			value = fmt.Sprintf("%d%% of %d", 100*tally.Right/n, n)
		}
		out = append(out, line(d.Name, tally.Right, n, value, t.orange, t.green))
	}
	return strings.Join(out, "\n")
}
