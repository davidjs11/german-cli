package main

import (
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// reader pages through cheatsheets or verb tables.
type reader struct {
	section int
	count   int
	at      int
	scroll  int
	say     func(i int) string // nil when there is nothing to pronounce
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

func newVerbReader(d *Data, at int) *reader {
	return &reader{section: secVerbs, count: len(d.Verbs), at: at,
		say: func(i int) string {
			var forms []string
			for p, form := range d.Verbs[i].Present() {
				forms = append(forms, spoken(persons[p])+" "+form)
			}
			return strings.Join(forms, ", ") + "."
		},
		page: func(t theme, i int) (string, string) { return d.Verbs[i].Infinitive, verbPage(t, d.Verbs[i]) }}
}

func verbPage(t theme, v Verb) string {
	out := []string{"  " + fg(t.dim, v.English), "", "  " + bold(t.purple, "Present")}
	for i, form := range v.Present() {
		var c color.Color = t.cyan
		if len(v.Forms) == 6 || (v.Stem != "" && (i == 1 || i == 2)) {
			c = t.orange // not what the regular pattern would give
		}
		out = append(out, "  "+fg(t.dim, fmt.Sprintf("%-11s", persons[i]))+bold(c, form))
	}
	if v.Participle != "" {
		aux, participle, _ := strings.Cut(v.Perfect(0), " ")
		out = append(out, "", "  "+bold(t.purple, "Perfect"),
			"  "+fg(t.dim, fmt.Sprintf("%-11s", "ich"))+bold(t.green, aux)+" ... "+bold(t.cyan, participle))
	}
	if len(v.Forms) == 6 || v.Stem != "" {
		out = append(out, "", "  "+fg(t.orange, "■")+fg(t.dim, " irregular"))
	}
	return strings.Join(out, "\n")
}

func (r *reader) title() string { return strings.ToLower(sectionNames[r.section]) }

func (r *reader) help() string {
	if r.say != nil {
		return "←→ previous/next  p listen  esc back"
	}
	return "←→ previous/next  ↑↓ scroll  esc back"
}

func (r *reader) speech() string {
	if r.say == nil {
		return ""
	}
	return r.say(r.at)
}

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
