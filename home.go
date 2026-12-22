package main

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const menuWidth = 24

const (
	secLessons = iota
	secVocab
	secGrammar
	secSheets
	secTutor
	secProgress
	sections
)

var sectionNames = [sections]string{"Lessons", "Vocabulary", "Grammar", "Cheatsheets", "Tutor", "Progress"}

func (t theme) section(i int) color.Color {
	return [sections]color.Color{t.der, t.green, t.orange, t.purple, t.cyan, t.die}[i]
}

// home is the main screen: sections on the left, their contents on the right.
type home struct {
	section int
	focus   bool // the right-hand list has the keyboard
	cursor  [sections]int
	warned  bool // about quitting while the tutor is busy
}

// row is one line of a right-hand list.
type row struct {
	label, detail string
	open          func(a *App) tea.Cmd
}

func (h *home) title() string { return "" }

func (h *home) help() string {
	if h.focus {
		return "↑↓ move  enter open  ← back  / search  q quit"
	}
	return "↑↓ move  enter select  / search  q quit"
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
		if a.tutor.busy && !h.warned {
			h.warned = true
			a.notice = "Claude is still writing your review. Press q again to quit without it."
			return nil
		}
		return tea.Quit
	case "/":
		b := newBrowser(a, "")
		a.push(b)
		return b.startSearch()
	case "up", "k":
		*pos = (*pos + n - 1) % n
	case "down", "j":
		*pos = (*pos + 1) % n
	case "home", "g":
		*pos = 0
	case "end", "G":
		*pos = n - 1
	case "1", "2", "3", "4", "5", "6":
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
	case secVocab:
		due, fresh := a.progress.Split(a.data.Words, time.Now())
		rows = append(rows, row{"learn & review", bold(t.orange, fmt.Sprintf("%d due", len(due))) +
			fg(t.dim, " · ") + bold(t.green, fmt.Sprintf("%d new", min(len(fresh), newPerSession))),
			func(a *App) tea.Cmd { return a.startWords("") }})
		rows = append(rows, a.practiceRows()...)
		for _, kind := range append([]string{"all words"}, wordTypes...) {
			n, started := 0, 0
			for _, w := range a.data.Words {
				if kind == "all words" || w.Is(kind) {
					n++
					if a.progress.stage(w) != "new" {
						started++
					}
				}
			}
			rows = append(rows, row{kind, t.meter(started, n, 14, t.cyan, t.green) +
				fg(t.dim, fmt.Sprintf(" %d/%d", started, n)), func(a *App) tea.Cmd {
				a.push(newBrowser(a, kind))
				return nil
			}})
		}
	case secGrammar:
		n := 0
		for _, topic := range a.data.Grammar {
			n += len(topic.Questions)
		}
		rows = append(rows, row{"test everything", fg(t.dim, fmt.Sprintf("%d of %d questions", questionsPerTest, n)),
			func(a *App) tea.Cmd { return a.startTest(testMix) }},
			row{"test by topic", fg(t.dim, "accusative, word order ..."), func(a *App) tea.Cmd {
				a.push(&picker{section: secGrammar, name: "test", text: "Test, which topic?", rows: (*App).testRows})
				return nil
			}},
			row{"drill mix", fg(t.dim, "a bit of everything"),
				func(a *App) tea.Cmd { return a.startDrill("mix") }})
		for _, d := range drills {
			rows = append(rows, row{"drill " + d.Name, fg(t.dim, d.Desc),
				func(a *App) tea.Cmd { return a.startDrill(d.Name) }})
		}
	case secTutor:
		rows = a.tutorRows()
	case secSheets:
		for i, name := range sheetNames() {
			title, _, _ := readSheet(name)
			rows = append(rows, row{name, fg(t.dim, title), func(a *App) tea.Cmd {
				a.push(newSheetReader(i))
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
	count := map[string]int{}
	for _, w := range a.data.Words {
		count[a.progress.stage(w)]++
	}
	total := len(a.data.Words)
	line := func(name string, part, total int, value string, from, to color.Color) string {
		return fmt.Sprintf("%-11s", name) + t.meter(part, total, width, from, to) + " " + fg(t.dim, value)
	}
	lessons := func(name string, ls []Lesson) string {
		done, average := a.progress.lessonScore(ls)
		value := fmt.Sprintf("%d/%d", done, len(ls))
		if done > 0 {
			value += fmt.Sprintf(", %d%% average", average)
		}
		return line(name, done, len(ls), value, t.section(secLessons), t.green)
	}
	personal := a.personalLessons()
	course := []string{bold(t.section(secLessons), "Lessons finished"), lessons("course", a.data.Lessons)}
	if len(personal) > 0 {
		course = append(course, lessons("tutor", personal))
	}
	vocab := []string{bold(t.green, "Vocabulary")}
	for _, st := range stages {
		vocab = append(vocab, line(st, count[st], total, strconv.Itoa(count[st]), t.stage(st), t.stage(st)))
	}
	right, n := a.testStats()
	value := "not tried"
	if n > 0 {
		value = fmt.Sprintf("%d%% of %d", 100*right/n, n)
	}
	grammar := []string{bold(t.orange, "Grammar, right first time"), line("tests", right, n, value, t.orange, t.green)}
	for _, d := range drills {
		tally := a.progress.Drills[d.Name]
		n := tally.Right + tally.Wrong
		value := "not tried"
		if n > 0 {
			value = fmt.Sprintf("%d%% of %d", 100*tally.Right/n, n)
		}
		grammar = append(grammar, line(d.Name, tally.Right, n, value, t.orange, t.green))
	}
	practice := a.practiceStats(width)

	lines := len(course) + len(vocab) + len(practice) + len(grammar)
	gap := "\n\n"
	if lines+3 > height {
		gap = "\n"
	}
	if lines > height { // the smallest window: lessons on one line, new words in the title
		// and the vocabulary tests right below the words
		practice = practice[1:]
		course = []string{lessons("Lessons", slices.Concat(a.data.Lessons, personal))}
		vocab = append([]string{vocab[0] + fg(t.dim, fmt.Sprintf(", %d words still new", count["new"]))}, vocab[2:]...)
	}
	var out []string
	for _, part := range [][]string{course, vocab, practice, grammar} {
		out = append(out, strings.Join(part, "\n"))
	}
	return strings.Join(out, gap)
}
