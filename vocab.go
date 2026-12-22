package main

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const maxExamples = 3

// Example is a sentence with its translation.
type Example struct{ German, English string }

func loadExamples() (map[string][]Example, error) {
	out := map[string][]Example{}
	err := eachLine("data/examples.txt", func(_ string, f []string) error {
		if len(f) != 3 || slices.Contains(f, "") {
			return fmt.Errorf("expected: word | German | English")
		}
		out[f[0]] = append(out[f[0]], Example{f[1], f[2]})
		return nil
	})
	return out, err
}

// ExamplesFor returns the word's own sentences, then ones from the lessons.
func (d *Data) ExamplesFor(w Word) []Example {
	out := slices.Clone(d.Examples[w.German()])
	forms := []string{w.Text}
	if w.Plural != "" && !w.PluralOnly() {
		forms = append(forms, w.Plural)
	}
	if w.Verb != nil {
		present := w.Verb.Present()
		forms = append(forms, present[:]...)
	}
	for _, l := range d.Lessons {
		for _, p := range l.Pages {
			for _, line := range p.Lines {
				if len(out) == maxExamples {
					return out
				}
				// Only whole sentences; the sound lessons list single words.
				if line.Word != nil || !strings.ContainsAny(line.German, ".!?") {
					continue
				}
				ex := Example{line.German, line.English}
				tokens := strings.FieldsFunc(line.German, func(r rune) bool { return !unicode.IsLetter(r) })
				if !slices.Contains(out, ex) && slices.ContainsFunc(tokens, func(t string) bool {
					return slices.Contains(forms, t)
				}) {
					out = append(out, ex)
				}
			}
		}
	}
	return out[:min(len(out), maxExamples)]
}

// Word types, as offered by the filter.
var wordTypes = []string{"nouns", "verbs", "irregular verbs", "adjectives", "question words", "phrases", "little words"}

func (w Word) Is(kind string) bool {
	switch kind {
	case "nouns":
		return w.Article != ""
	case "verbs":
		return w.Verb != nil
	case "irregular verbs":
		return w.Verb != nil && w.Verb.Irregular()
	case "adjectives", "phrases":
		return w.Topic == kind
	case "question words":
		return w.Topic == "questions"
	case "little words":
		return w.Topic == "basics"
	}
	return false
}

// themes are the topics that say what a word is about, not what type it is.
func (d *Data) themes() []string {
	return slices.DeleteFunc(slices.Clone(d.Topics), func(t string) bool {
		return slices.Contains([]string{"basics", "questions", "phrases", "adjectives", "verbs"}, t)
	})
}

var stages = []string{"new", "learning", "familiar", "well known"}

func (p *Progress) stage(w Word) string {
	switch p.Cards[w.German()].Box {
	case 0:
		return "new"
	case 1, 2:
		return "learning"
	case 3:
		return "familiar"
	}
	return "well known"
}

func (t theme) stage(s string) color.Color {
	return map[string]color.Color{"new": t.dim, "learning": t.orange, "familiar": t.cyan, "well known": t.green}[s]
}

type filter struct {
	name    string
	options []string // the first one means everything
	at      int
	keep    func(a *App, w Word, option string) bool
}

// browser is the word list with its filters.
type browser struct {
	filters   []filter
	search    textinput.Model
	searching bool
	onFilters bool // the filters have the keyboard
	filter    int
	cursor    int
	words     []Word // what the filters let through
}

func newBrowser(a *App, kind string) *browser {
	all := func(options []string) []string { return append([]string{"all"}, options...) }
	b := &browser{filters: []filter{
		{"Type", all(wordTypes), 0, func(_ *App, w Word, o string) bool { return w.Is(o) }},
		{"Topic", all(a.data.themes()), 0, func(_ *App, w Word, o string) bool { return w.Topic == o }},
		{"Progress", all(stages), 0, func(a *App, w Word, o string) bool { return a.progress.stage(w) == o }},
	}}
	b.filters[0].at = max(0, slices.Index(b.filters[0].options, kind))
	b.search = textinput.New()
	b.search.Prompt = ""
	b.search.CharLimit = 30
	b.search.SetWidth(16)
	b.apply(a)
	return b
}

func (b *browser) apply(a *App) {
	b.words = nil
	query := normalize(b.search.Value())
	for _, w := range a.data.Words {
		ok := query == "" || strings.Contains(normalize(w.German()), query) || strings.Contains(normalize(w.English), query)
		for _, f := range b.filters {
			ok = ok && (f.at == 0 || f.keep(a, w, f.options[f.at]))
		}
		if ok {
			b.words = append(b.words, w)
		}
	}
	b.cursor = max(0, min(b.cursor, len(b.words)-1))
}

func (b *browser) query() string { return strings.TrimSpace(b.search.Value()) }

func (b *browser) startSearch() tea.Cmd {
	b.searching, b.onFilters = true, false
	return b.search.Focus()
}

func (b *browser) title() string { return "vocabulary" }

func (b *browser) focus() tea.Cmd { return b.search.Focus() }

func (b *browser) typing() bool { return b.searching }

func (b *browser) help() string {
	switch {
	case b.searching:
		return "enter done  esc clear"
	case b.onFilters:
		return "↑↓ choose filter  ←→ change  tab to the words  esc back"
	}
	return "enter open  p listen  s study  tab filters  / search  esc back"
}

func (b *browser) speech() string {
	if b.cursor >= len(b.words) {
		return ""
	}
	return b.words[b.cursor].German()
}

func (b *browser) update(a *App, msg tea.Msg) tea.Cmd {
	press, isKey := msg.(tea.KeyPressMsg)
	key := press.String()
	if b.searching {
		switch key {
		case "esc":
			b.search.Reset()
			b.cursor = 0
			fallthrough
		case "enter", "down":
			b.searching = false
			b.search.Blur()
			b.apply(a)
			return nil
		}
		var cmd tea.Cmd
		before := b.query()
		b.search, cmd = b.search.Update(msg)
		if b.query() != before {
			b.cursor = 0
		}
		b.apply(a)
		return cmd
	}
	if !isKey {
		return nil
	}
	switch key {
	case "esc", "q":
		return a.pop()
	case "tab":
		b.onFilters = !b.onFilters
		return nil
	case "/":
		return b.startSearch()
	}
	if b.onFilters {
		f := &b.filters[b.filter]
		n := len(b.filters)
		switch key {
		case "up", "k":
			b.filter = (b.filter + n - 1) % n
		case "down", "j":
			b.filter = (b.filter + 1) % n
		case "left", "h":
			f.at = (f.at + len(f.options) - 1) % len(f.options)
			b.apply(a)
		case "right", "l":
			f.at = (f.at + 1) % len(f.options)
			b.apply(a)
		case "enter":
			b.onFilters = false
		}
		return nil
	}
	n := len(b.words)
	if n == 0 {
		return nil
	}
	switch key {
	case "up", "k":
		b.cursor = (b.cursor + n - 1) % n
	case "down", "j":
		b.cursor = (b.cursor + 1) % n
	case "pgup":
		b.cursor = max(0, b.cursor-10)
	case "pgdown":
		b.cursor = min(n-1, b.cursor+10)
	case "home", "g":
		b.cursor = 0
	case "end", "G":
		b.cursor = n - 1
	case "left", "h":
		b.onFilters = true
	case "enter", "right", "l":
		a.push(&wordPage{data: a.data, words: b.words, at: b.cursor, turn: func(at int) { b.cursor = at }})
	case "s":
		return a.studyWords("selection", b.words)
	}
	return nil
}

func (b *browser) view(a *App, w, h int) string {
	t := a.theme
	c := t.section(secVocab)
	const side = 32
	var lines []string
	for i, f := range b.filters {
		value := f.options[f.at]
		if f.at > 0 {
			value = bold(c, value)
		} else {
			value = fg(t.dim, value)
		}
		name := fmt.Sprintf("  %-9s", f.name)
		if b.onFilters && i == b.filter {
			name = bold(c, "▸ "+name[2:])
			value = bold(c, "‹") + value + bold(c, "›")
		}
		lines = append(lines, name+value)
	}
	search := fg(t.dim, "press /")
	if b.searching {
		search = b.search.View()
	} else if v := b.search.Value(); v != "" {
		search = bold(c, v)
	}
	lines = append(lines, "", "  Search   "+search)

	due, fresh := a.progress.Split(b.words, time.Now())
	info := bold(t.orange, fmt.Sprintf("%4d", len(due))) + " to review\n" +
		bold(t.green, fmt.Sprintf("%4d", len(fresh))) + " new"
	top := len(lines) + 2
	leftColor, rightColor := t.dim, c
	if b.onFilters {
		leftColor, rightColor = c, t.dim
	}
	left := lipgloss.JoinVertical(lipgloss.Left,
		box("Filters", strings.Join(lines, "\n"), side, top, leftColor),
		box("These words", info, side, h-top, t.dim))
	return lipgloss.JoinHorizontal(lipgloss.Top, left,
		box(fmt.Sprintf("Words  %d", len(b.words)), b.list(a, h-2, !b.onFilters), w-side, h, rightColor))
}

func (b *browser) list(a *App, height int, active bool) string {
	t := a.theme
	if len(b.words) == 0 {
		return "\n  " + fg(t.dim, "No words match. Change a filter or the search.")
	}
	start := max(0, min(b.cursor-height/2, len(b.words)-height))
	var out []string
	for i := start; i < min(len(b.words), start+height); i++ {
		w := b.words[i]
		label := w.German()
		pad := strings.Repeat(" ", max(0, 17-lipgloss.Width(label)))
		if active && i == b.cursor {
			label = selected(t.gender(w.Article), "▸ "+label+pad, 20, true)
		} else {
			label = "  " + t.word(w) + pad + " "
		}
		dot := fg(t.stage(a.progress.stage(w)), "●")
		out = append(out, dot+" "+label+" "+fg(t.dim, w.English))
	}
	return strings.Join(out, "\n")
}

// wordPage shows everything about one word.
type wordPage struct {
	data  *Data
	words []Word
	at    int
	line  int          // what p reads: the word, its conjugation or an example
	turn  func(at int) // keeps the list behind it in step; may be nil
}

func (p *wordPage) word() Word { return p.words[p.at] }

func (p *wordPage) title() string { return "vocabulary · " + p.word().German() }

func (p *wordPage) help() string {
	return "↑↓ pick a line  p listen  ←→ other words  esc back"
}

func (p *wordPage) speech() string { return p.say()[p.line] }

// say lists what can be pronounced on the page, in order.
func (p *wordPage) say() []string {
	w := p.word()
	out := []string{w.German()}
	if w.Verb != nil {
		var forms []string
		for i, form := range w.Verb.Present() {
			forms = append(forms, spoken(persons[i])+" "+form)
		}
		out = append(out, strings.Join(forms, ", ")+".")
	}
	for _, ex := range p.data.ExamplesFor(w) {
		out = append(out, ex.German)
	}
	return out
}

func (p *wordPage) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	n := len(p.say())
	turn := func(by int) {
		p.at, p.line = (p.at+by+len(p.words))%len(p.words), 0
		if p.turn != nil {
			p.turn(p.at)
		}
	}
	switch key.String() {
	case "esc", "q", "backspace":
		return a.pop()
	case "left", "h":
		turn(-1)
	case "right", "l", "enter":
		turn(1)
	case "up", "k":
		p.line = (p.line + n - 1) % n
	case "down", "j":
		p.line = (p.line + 1) % n
	}
	return nil
}

func (p *wordPage) view(a *App, w, h int) string {
	t := a.theme
	const side = 34
	left := lipgloss.NewStyle().Width(side).Render(strings.Join(p.facts(a, side-1), "\n"))
	right := strings.Join(p.examples(t, w-4-side), "\n")
	title := fmt.Sprintf("%s  %d/%d", p.word().German(), p.at+1, len(p.words))
	return box(title, lipgloss.JoinHorizontal(lipgloss.Top, left, right), w, h, t.gender(p.word().Article))
}

// mark shows which line p reads.
func (p *wordPage) mark(t theme, line int) string {
	if p.line == line {
		return bold(t.yellow, "♪ ")
	}
	return "  "
}

// facts is the left column: meaning, forms and progress.
func (p *wordPage) facts(a *App, width int) []string {
	t, w := a.theme, p.word()
	out := []string{"", p.mark(t, 0) + t.word(w)}
	text := func(s string) {
		for line := range strings.SplitSeq(lipgloss.Wrap(s, width-2, ""), "\n") {
			out = append(out, "  "+line)
		}
	}
	fact := func(name, value string) {
		out = append(out, "  "+fg(t.dim, fmt.Sprintf("%-11s", name))+value)
	}
	text(w.English)
	switch {
	case w.Verb != nil:
		v := *w.Verb
		kind := "Present"
		if v.Irregular() {
			kind += ", irregular verb"
		}
		out = append(out, p.mark(t, 1)+bold(t.purple, kind))
		for i, form := range v.Present() {
			c := t.cyan
			if len(v.Forms) == 6 || (v.Stem != "" && (i == 1 || i == 2)) {
				c = t.orange // not what the regular pattern would give
			}
			fact(persons[i], bold(c, form))
		}
		if v.Participle != "" {
			fact("perfect", bold(t.green, "ich "+v.Perfect(0)))
		}
	case w.PluralOnly():
		out = append(out, "")
		text(fg(t.dim, "noun, only used in the plural"))
	case w.Article != "":
		names := map[string]string{"der": "masculine", "die": "feminine", "das": "neuter"}
		out = append(out, "")
		fact("gender", bold(t.gender(w.Article), names[w.Article]))
		if w.Plural != "" {
			fact("plural", bold(t.die, "die "+w.Plural))
		} else {
			fact("plural", fg(t.dim, "none"))
		}
		if w.Feminine != "" {
			fact("feminine", bold(t.die, "die "+w.Feminine))
		}
		object := w.Text
		if w.Weak {
			object = w.Plural
		}
		fact("accusative", definite[accusative][w.Article]+" "+object)
		fact("dative", definite[dative][w.Article]+" "+object)
		if rule := genderRule(w); rule != "" {
			text(fg(t.dim, rule))
		}
	default:
		out = append(out, "")
		fact("type", strings.TrimSuffix(wordTypes[slices.IndexFunc(wordTypes, w.Is)], "s"))
	}
	if w.Verb == nil {
		out = append(out, "")
	}
	stage := a.progress.stage(w)
	fact("progress", fg(t.stage(stage), "● "+stage))
	return out
}

// examples is the right column.
func (p *wordPage) examples(t theme, width int) []string {
	out := []string{"", "  " + bold(t.purple, "Examples")}
	line := len(p.say())
	examples := p.data.ExamplesFor(p.word())
	line -= len(examples)
	for i, ex := range examples {
		mark := p.mark(t, line+i)
		for part := range strings.SplitSeq(lipgloss.Wrap(bold(t.green, ex.German), width-2, ""), "\n") {
			out = append(out, mark+part)
			mark = "  "
		}
		for part := range strings.SplitSeq(lipgloss.Wrap(fg(t.dim, ex.English), width-2, ""), "\n") {
			out = append(out, "  "+part)
		}
	}
	return out
}
