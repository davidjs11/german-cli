package main

import (
	"fmt"
	"image/color"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Lesson is explanation pages followed by exercises. See data/lessons/README.
type Lesson struct {
	ID        string
	Title     string
	Goal      string
	Words     []Word
	Pages     []Page
	Exercises []LessonExercise
	Personal  bool // written by the tutor
}

type Page struct {
	Title string
	Lines []PageLine
}

// PageLine is either text or an example with its translation.
type PageLine struct {
	Text    string
	German  string
	English string
	Word    *Word // set on the page listing the lesson's words
}

type LessonExercise struct {
	Kind, Prompt, Hint string
	Answers            []string // for "choose": the right one, then the wrong ones
	Why                string
}

func loadLessons(words []Word) ([]Lesson, error) {
	files, err := fs.Glob(dataFS, "data/lessons/*.txt")
	if err != nil {
		return nil, err
	}
	var out []Lesson
	for _, f := range files {
		b, err := dataFS.ReadFile(f)
		if err != nil {
			return nil, err
		}
		_, id, ok := strings.Cut(strings.TrimSuffix(f, ".txt"), "-")
		if !ok {
			return nil, fmt.Errorf("%s: expected a name like 01-id.txt", f)
		}
		l, err := parseLesson(string(b), words)
		if err != nil {
			return nil, fmt.Errorf("%s:%w", f, err)
		}
		l.ID = id
		out = append(out, l)
	}
	return out, nil
}

func parseLesson(text string, words []Word) (Lesson, error) {
	var l Lesson
	practice := false
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if err := l.parseLine(line, words, &practice); err != nil {
			return l, fmt.Errorf("%d: %w", i+1, err)
		}
	}
	if l.Title == "" || l.Goal == "" || len(l.Pages) == 0 || len(l.Exercises) == 0 {
		return l, fmt.Errorf(" a lesson needs a title, a goal, a page and practice")
	}
	if len(l.Words) > 0 {
		p := Page{Title: "Words of this lesson", Lines: []PageLine{
			{Text: "They join your daily reviews when you finish the lesson."}, {}}}
		for _, w := range l.Words {
			p.Lines = append(p.Lines, PageLine{German: w.German(), English: w.English, Word: &w})
		}
		l.Pages = append(l.Pages, p)
	}
	return l, nil
}

func (l *Lesson) parseLine(line string, words []Word, practice *bool) error {
	if title, ok := strings.CutPrefix(line, "== "); ok {
		if *practice {
			return fmt.Errorf("practice must come last")
		}
		if *practice = title == "practice"; !*practice {
			l.Pages = append(l.Pages, Page{Title: title})
		}
		return nil
	}
	if len(l.Pages) > 0 && !*practice {
		p := &l.Pages[len(l.Pages)-1]
		pl := PageLine{Text: line}
		if example, ok := strings.CutPrefix(line, "> "); ok {
			de, en, ok := strings.Cut(example, " | ")
			if !ok {
				return fmt.Errorf("expected: > German | English")
			}
			pl = PageLine{German: de, English: en}
			if n := len(p.Lines); n > 0 && p.Lines[n-1].German == "" && p.Lines[n-1].Text != "" {
				p.Lines = append(p.Lines, PageLine{}) // space between text and examples
			}
		}
		if n := len(p.Lines); n > 0 && flows(pl) && flows(p.Lines[n-1]) {
			p.Lines[n-1].Text += " " + line // same paragraph
			return nil
		}
		p.Lines = append(p.Lines, pl)
		return nil
	}
	if line == "" {
		return nil
	}
	key, value, ok := strings.Cut(line, ":")
	value = strings.TrimSpace(value)
	if !ok {
		return fmt.Errorf("expected \"name: value\"")
	}
	if *practice {
		return l.parseExercise(key, value)
	}
	switch key {
	case "title":
		l.Title = value
	case "goal":
		l.Goal = value
	case "words":
		for name := range strings.SplitSeq(value, ", ") {
			i := slices.IndexFunc(words, func(w Word) bool { return w.German() == name })
			if i < 0 {
				return fmt.Errorf("%q is not in words.txt or verbs.txt", name)
			}
			l.Words = append(l.Words, words[i])
		}
	default:
		return fmt.Errorf("unknown setting %q", key)
	}
	return nil
}

// flows reports paragraph text, as opposed to blank or indented lines and examples.
func flows(l PageLine) bool { return l.Text != "" && l.Text[0] != ' ' }

func (l *Lesson) parseExercise(kind, value string) error {
	f := strings.Split(value, "|")
	if len(f) != 4 {
		return fmt.Errorf("expected: %s: prompt | hint | answer | why", kind)
	}
	for i := range f {
		f[i] = strings.TrimSpace(f[i])
	}
	sep := " / "
	if kind == "choose" {
		sep = ", "
	}
	e := LessonExercise{Kind: kind, Prompt: f[0], Hint: f[1], Answers: strings.Split(f[2], sep), Why: f[3]}
	if err := e.check(); err != nil {
		return err
	}
	l.Exercises = append(l.Exercises, e)
	return nil
}

// check reports exercises that could not be asked or answered.
func (e LessonExercise) check() error {
	gaps := strings.Count(e.Prompt, "___")
	switch e.Kind {
	case "translate", "order", "fix", "change":
		if gaps > 0 {
			return fmt.Errorf("%s takes no ___", e.Kind)
		}
	case "gap", "choose":
		if gaps != 1 {
			return fmt.Errorf("%s needs one ___", e.Kind)
		}
	default:
		return fmt.Errorf("unknown exercise %q", e.Kind)
	}
	if e.Prompt == "" || len(e.Answers) == 0 {
		return fmt.Errorf("the prompt or the answer is missing")
	}
	if e.Kind == "change" && e.Hint == "" {
		return fmt.Errorf("the hint must say what to change")
	}
	if (e.Kind == "fix" || e.Kind == "change") && slices.ContainsFunc(e.Answers, func(s string) bool {
		return normalizeSentence(s) == normalizeSentence(e.Prompt)
	}) {
		return fmt.Errorf("the prompt is already the answer")
	}
	seen := map[string]bool{}
	width := 0
	for _, answer := range e.Answers {
		key := normalizeSentence(answer)
		if key == "" || strings.Contains(answer, "_") {
			return fmt.Errorf("unusable answer %q", answer)
		}
		if e.Kind == "choose" && seen[key] {
			return fmt.Errorf("two buttons say %q", answer)
		}
		seen[key] = true
		width += lipgloss.Width(answer) + 9 // the button around it
	}
	if e.Kind == "choose" && (len(e.Answers) < 2 || width > 68) {
		return fmt.Errorf("choose needs two or more short answers")
	}
	return nil
}

var punctuation = strings.NewReplacer(",", "", ".", "", "!", "", "?", "")

func normalizeSentence(s string) string { return normalize(punctuation.Replace(s)) }

// build turns the written exercise into one the session can ask.
func (l LessonExercise) build() exercise {
	e := exercise{norm: normalizeSentence, grade: func(bool) {},
		Question: Question{Prompt: l.Prompt, Hint: l.Hint, Answer: l.Answers[0], Why: l.Why}}
	full := strings.Replace(l.Prompt, "___", l.Answers[0], 1)
	if m := emphasis.FindStringSubmatch(full); m != nil {
		e.say = m[1]
	}
	full = emphasis.ReplaceAllString(full, "$1")
	e.Prompt = emphasis.ReplaceAllString(l.Prompt, "$1")
	switch l.Kind {
	case "choose":
		e.Choices = slices.Clone(l.Answers)
		shuffle(e.Choices)
		e.accepted = []string{normalizeSentence(l.Answers[0])}
		e.Solution = full
		return e
	case "gap":
		e.Solution = full
	case "translate":
		e.typos, e.Solution = true, l.Answers[0]
		e.Hint = joinHints("in German?", l.Hint)
	case "fix":
		e.Solution = l.Answers[0]
		e.Hint = joinHints("correct the mistake", l.Hint)
	case "change":
		e.Solution = l.Answers[0]
	case "order":
		e.typos, e.Solution = true, l.Answers[0]
		parts := strings.Fields(punctuation.Replace(l.Answers[0]))
		for tries := 0; tries < 10; tries++ {
			shuffle(parts)
			if strings.Join(parts, " ") != l.Answers[0] {
				break
			}
		}
		e.Hint = joinHints("use: "+strings.Join(parts, " · "), l.Hint)
	}
	for _, a := range l.Answers {
		e.accepted = append(e.accepted, normalizeSentence(a))
	}
	return e
}

func joinHints(a, b string) string {
	if b == "" {
		return a
	}
	return a + " (" + b + ")"
}

// LessonRecord is saved when a lesson has been finished.
type LessonRecord struct {
	Done string `json:"done"` // day it was last finished
	Best int    `json:"best"` // best score, in percent
}

// NextLesson returns the first lesson not finished yet, or -1.
func (a *App) nextLesson() int {
	return slices.IndexFunc(a.data.Lessons, func(l Lesson) bool {
		_, done := a.progress.Lessons[l.ID]
		return !done
	})
}

// finishLesson records the result and hands the new words over to the reviews.
func (p *Progress) finishLesson(l Lesson, percent int, now time.Time) (added int) {
	r := p.Lessons[l.ID]
	p.Lessons[l.ID] = LessonRecord{Done: now.Format(day), Best: max(r.Best, percent)}
	for _, w := range l.Words {
		if _, known := p.Cards[w.German()]; !known {
			p.Grade(w.German(), true, now)
			added++
		}
	}
	return added
}

// lessonScore counts the finished lessons and averages their best scores.
func (p *Progress) lessonScore(lessons []Lesson) (done, average int) {
	for _, l := range lessons {
		if r, ok := p.Lessons[l.ID]; ok {
			done++
			average += r.Best
		}
	}
	return done, average / max(done, 1)
}

func (a *App) startLessonPractice(l Lesson) tea.Cmd {
	if l.Personal { // exercises may have been removed since
		var ok bool
		if l, ok = a.personalLesson(l.ID); !ok {
			a.notice = "This lesson has no exercises left."
			return nil
		}
	}
	s := &session{name: l.Title, section: secLessons,
		again: func(a *App) tea.Cmd { return a.startLessonPractice(l) }}
	if l.Personal {
		s.section = secTutor
	}
	for _, le := range l.Exercises {
		e := le.build()
		e.from = "lesson/" + l.ID
		if l.Personal {
			e.remove = func() tea.Cmd { return a.removeExercise(l.ID, le) }
		}
		s.queue = append(s.queue, e)
	}
	s.finish = func(a *App) string {
		if s.planned == 0 {
			return "" // every exercise was reported as wrong
		}
		added := a.progress.finishLesson(l, 100*s.right/s.planned, time.Now())
		if added > 0 {
			return fmt.Sprintf("Lesson done, %d new words to review from tomorrow", added)
		}
		return "Lesson done"
	}
	return s.start(a)
}

// lessonReader shows the pages of a lesson, then starts its exercises.
type lessonReader struct {
	lesson Lesson
	page   int
	cursor int // selected example on the page
}

func (r *lessonReader) examples() []PageLine {
	var out []PageLine
	for _, l := range r.lesson.Pages[r.page].Lines {
		if l.German != "" {
			out = append(out, l)
		}
	}
	return out
}

func (r *lessonReader) title() string {
	if r.lesson.Personal {
		return "tutor · " + r.lesson.Title
	}
	return "lessons · " + r.lesson.Title
}

func (r *lessonReader) help() string {
	next := "next"
	if r.page == len(r.lesson.Pages)-1 {
		next = "start exercises"
	}
	return "↑↓ pick a sentence  p listen  enter " + next + "  ← previous  esc leave"
}

func (r *lessonReader) speech() string {
	if ex := r.examples(); len(ex) > 0 {
		return ex[r.cursor].German
	}
	return ""
}

func (r *lessonReader) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	n := max(1, len(r.examples()))
	switch key.String() {
	case "esc", "q":
		return a.pop()
	case "up", "k":
		r.cursor = (r.cursor + n - 1) % n
	case "down", "j":
		r.cursor = (r.cursor + 1) % n
	case "left", "h":
		if r.page > 0 {
			r.page--
			r.cursor = 0
		}
	case "enter", "right", "l":
		if r.page+1 < len(r.lesson.Pages) {
			r.page++
			r.cursor = 0
			return nil
		}
		a.pop()
		return a.startLessonPractice(r.lesson)
	}
	return nil
}

var emphasis = regexp.MustCompile(`\*([^*]+)\*`)

func (r *lessonReader) view(a *App, w, h int) string {
	p := r.lesson.Pages[r.page]
	title := fmt.Sprintf("%s  %d/%d", p.Title, r.page+1, len(r.lesson.Pages))
	return box(title, strings.Join(r.lines(a.theme, w-6), "\n"), w, h, a.theme.section(secLessons))
}

// lines lays the page out, wrapping paragraphs to the given width.
func (r *lessonReader) lines(t theme, w int) []string {
	c := t.section(secLessons)
	p := r.lesson.Pages[r.page]
	width := 0
	for _, ex := range r.examples() {
		width = max(width, lipgloss.Width(ex.German))
	}
	lines, n := []string{""}, 0
	for _, l := range p.Lines {
		if l.German == "" {
			text := emphasis.ReplaceAllStringFunc(l.Text, func(m string) string {
				m = strings.Trim(m, "*")
				var c color.Color = t.cyan
				if m == "der" || m == "die" || m == "das" {
					c = t.gender(m)
				}
				return bold(c, m)
			})
			for line := range strings.SplitSeq(lipgloss.Wrap(text, w, ""), "\n") {
				lines = append(lines, " "+line)
			}
			continue
		}
		german := bold(t.green, l.German)
		if l.Word != nil {
			german = t.word(*l.Word)
		}
		mark := "   "
		if n == r.cursor {
			mark = bold(c, " ♪ ")
		}
		n++
		pad := strings.Repeat(" ", width-lipgloss.Width(l.German)+3)
		lines = append(lines, mark+german+pad+fg(t.dim, l.English))
	}
	return lines
}

func (a *App) lessonRows() []row {
	t := a.theme
	next := a.nextLesson()
	var rows []row
	for i, l := range a.data.Lessons {
		detail := fg(t.dim, l.Goal)
		mark := fg(t.dim, "○ ")
		if rec, done := a.progress.Lessons[l.ID]; done {
			mark = bold(t.green, "✓ ")
			detail = fg(t.dim, fmt.Sprintf("best score %d%%", rec.Best))
		} else if i == next {
			mark = bold(t.orange, "● ")
		}
		rows = append(rows, row{fmt.Sprintf("%2d %s", i+1, l.Title), mark + detail, func(a *App) tea.Cmd {
			a.push(&lessonReader{lesson: l})
			return nil
		}})
	}
	return rows
}

// lessonToday sums up the daily lesson for the panel on the main screen.
func (a *App) lessonToday() string {
	t := a.theme
	today := time.Now().Format(day)
	for _, r := range a.progress.Lessons {
		if r.Done == today {
			return bold(t.green, "   ✓") + " lesson done"
		}
	}
	if n := a.nextLesson(); n >= 0 {
		return bold(t.der, fmt.Sprintf("%4d", n+1)) + " next lesson"
	}
	return bold(t.green, "   ✓") + " all lessons"
}
