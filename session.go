package main

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	newPerSession     = 5
	maxReviews        = 15
	questionsPerDrill = 10
)

// exercise is a question ready to be asked and graded.
type exercise struct {
	Question
	from     string // where it is asked, for the history
	word     *Word  // set for vocabulary
	say      string // the part to pronounce, if not the whole solution
	typos    bool   // a near miss earns a second try
	reverse  bool   // vocabulary asked English → German
	accepted []string
	norm     func(string) string
	grade    func(right bool)
	remove   func() tea.Cmd // deletes a wrong generated exercise; may be nil
}

type result struct {
	answer string
	right  bool
}

type phase int

const (
	introducing phase = iota // flashcards of new words
	asking
	answered
	finished
)

// session runs through exercises. Missed ones come back at the end until right.
type session struct {
	name    string
	exam    bool // no corrections until the end, no repeats
	section int
	again   func(a *App) tea.Cmd
	finish  func(a *App) string // optional; returns a line for the summary
	note    string

	phase   phase
	fresh   []Word
	card    int
	queue   []exercise
	at      int
	planned int // exercises before repeats; only these are graded
	right   int
	missed  []exercise
	results []result // of a test, by question

	input  textinput.Model
	choice int
	almost bool // one typo away: gets a second try
	good   bool
	asked  time.Time // when the question appeared
}

func (d *Data) In(topic string) []Word {
	if topic == "" {
		return d.Words
	}
	var out []Word
	for _, w := range d.Words {
		if w.Topic == topic {
			out = append(out, w)
		}
	}
	return out
}

// startWords opens a session from a topic, or from everything.
func (a *App) startWords(topic string) tea.Cmd {
	name := topic
	if topic == "" {
		name = "learn & review"
	}
	return a.studyWords(name, a.data.In(topic))
}

// studyWords opens a session of due reviews plus a few new words.
func (a *App) studyWords(name string, words []Word) tea.Cmd {
	now := time.Now()
	due, fresh := a.progress.Split(words, now)
	shuffle(due)
	due = due[:min(len(due), maxReviews)]
	fresh = fresh[:min(len(fresh), newPerSession)]
	if len(due)+len(fresh) == 0 {
		a.notice = "Nothing to review here today. Try a test instead."
		return nil
	}
	s := &session{name: name, section: secVocab, fresh: fresh,
		again: func(a *App) tea.Cmd { return a.studyWords(name, words) }}
	asked := append([]Word{}, fresh...)
	shuffle(asked)
	for _, w := range append(due, asked...) {
		// Young words are asked German → English. The harder direction starts
		// once a word has been remembered on a later day.
		reverse := a.progress.Cards[w.German()].Box >= 2
		e := wordExercise(w, reverse, func(right bool) { a.progress.Grade(w.German(), right, now) })
		e.from = "words/" + direction(reverse)
		s.queue = append(s.queue, e)
	}
	return s.start(a)
}

// wordExercise asks for the translation of a word, or with reverse for the
// German word itself.
func wordExercise(w Word, reverse bool, grade func(right bool)) exercise {
	e := exercise{word: &w, typos: true, reverse: reverse, norm: normalize, grade: grade}
	if !reverse {
		e.norm = normalizeEnglish
		e.Hint = "in English?"
		for alt := range strings.SplitSeq(w.English, " / ") {
			e.accepted = append(e.accepted, normalizeEnglish(alt))
		}
		return e
	}
	e.Hint = "in German?"
	if w.Article != "" {
		e.Hint = "in German, with its article?"
	}
	e.accepted = []string{normalize(w.German())}
	return e
}

func findDrill(name string) (Drill, bool) {
	for _, d := range drills {
		if d.Name == name {
			return d, true
		}
	}
	return Drill{}, false
}

// startDrill opens a round of generated questions; "mix" draws from all drills.
func (a *App) startDrill(name string) tea.Cmd {
	s := &session{name: name, section: secGrammar,
		again: func(a *App) tea.Cmd { return a.startDrill(name) }}
	seen := map[string]bool{}
	for tries := 0; len(s.queue) < questionsPerDrill && tries < 200; tries++ {
		d, ok := findDrill(name)
		if !ok {
			d = pick(drills)
		}
		q := d.Make(a.data)
		if key := q.Prompt + q.Hint; !seen[key] {
			seen[key] = true
			s.queue = append(s.queue, exercise{Question: q, from: "drill/" + d.Name, norm: normalize,
				accepted: []string{normalize(q.Answer)},
				grade:    func(right bool) { a.progress.CountDrill(d.Name, right) }})
		}
	}
	return s.start(a)
}

func shuffle[T any](s []T) { rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] }) }

func (s *session) start(a *App) tea.Cmd {
	s.planned = len(s.queue)
	s.asked = time.Now()
	if len(s.fresh) == 0 {
		s.phase = asking
	}
	s.input = textinput.New()
	s.input.Prompt = ""
	s.input.CharLimit = 60
	s.input.SetWidth(30)
	a.push(s)
	return s.input.Focus()
}

func (s *session) title() string {
	return strings.ToLower(sectionNames[s.section]) + " · " + s.name
}

func (s *session) help() string {
	switch {
	case s.phase == introducing:
		return "enter next  p listen  ← previous  esc leave"
	case s.phase == finished:
		return "enter done  r again"
	case s.phase == answered:
		if s.queue[s.at].remove != nil {
			return "enter continue  p listen  x this exercise is wrong  esc leave"
		}
		return "enter continue  p listen  esc leave"
	case len(s.queue[s.at].Choices) > 0:
		return fmt.Sprintf("1-%d answer", len(s.queue[s.at].Choices)) + "  ←→ choose  enter confirm  esc leave"
	}
	if s.speech() != "" {
		return "enter answer (empty = don't know)  ctrl+p listen  esc leave"
	}
	return "enter answer (empty = don't know)  ae for ä, ss for ß  esc leave"
}

func (s *session) update(a *App, msg tea.Msg) tea.Cmd {
	press, isKey := msg.(tea.KeyPressMsg)
	key := press.String()
	if isKey && key == "esc" {
		return a.pop()
	}
	switch s.phase {
	case introducing:
		switch key {
		case "enter", "right", "space":
			if s.card++; s.card == len(s.fresh) {
				s.phase = asking
				s.asked = time.Now()
			}
		case "left":
			s.card = max(0, s.card-1)
		}
		return nil
	case answered:
		if key == "enter" || key == "space" {
			return s.next(a)
		}
		if e := s.queue[s.at]; key == "x" && e.remove != nil {
			return s.drop(a, e)
		}
		return nil
	case finished:
		switch key {
		case "enter", "q":
			return a.pop()
		case "r":
			a.pop()
			return s.again(a)
		}
		return nil
	}

	e := s.queue[s.at]
	if n := len(e.Choices); n > 0 {
		switch key {
		case "left", "h":
			s.choice = (s.choice + n - 1) % n
		case "right", "l", "tab":
			s.choice = (s.choice + 1) % n
		case "enter", "space":
			return s.answer(a, e.Choices[s.choice])
		default:
			if i, err := strconv.Atoi(key); err == nil && i >= 1 && i <= n {
				s.choice = i - 1
				return s.answer(a, e.Choices[s.choice])
			}
		}
		return nil
	}
	if key == "enter" {
		return s.answer(a, s.input.Value())
	}
	var cmd tea.Cmd
	s.input, cmd = s.input.Update(msg)
	return cmd
}

func (s *session) answer(a *App, text string) tea.Cmd {
	e := s.queue[s.at]
	right, close := match(e.norm(text), e.accepted)
	if s.exam {
		close = false // a test gives no second tries
	}
	// In grammar a wrong letter is usually the mistake itself, not a typo.
	at := e.attempt(text)
	at.Right, at.Repeat = right, s.at >= s.planned
	at.Seconds = int(time.Since(s.asked).Seconds())
	if close && !s.almost && e.typos {
		s.almost = true
		at.Typo = true
		return a.record(at)
	}
	if cmd := a.record(at); cmd != nil {
		return cmd
	}
	if s.exam {
		s.results = append(s.results, result{at.Answer, right})
		if right {
			s.right++
		}
		if len(s.results) < len(s.queue) {
			return s.next(a)
		}
		a.pop()
		a.push(newTestResult(a, s))
		return nil
	}
	s.good, s.phase = right, answered
	if !right {
		s.queue = append(s.queue, e)
	}
	if s.at >= s.planned {
		return nil
	}
	if right {
		s.right++
	} else {
		s.missed = append(s.missed, e)
	}
	e.grade(right)
	return a.save()
}

func (s *session) next(a *App) tea.Cmd {
	s.at++
	return s.show(a)
}

// show asks the question at s.at, or finishes when there is none.
func (s *session) show(a *App) tea.Cmd {
	s.phase, s.almost, s.choice, s.asked = asking, false, 0, time.Now()
	s.input.Reset()
	if s.at == len(s.queue) {
		s.phase = finished
		if s.finish != nil {
			s.note = s.finish(a)
			return a.save()
		}
	}
	return nil
}

// speech is empty while hearing the German would give the answer away.
func (s *session) speech() string {
	switch s.phase {
	case introducing:
		return s.fresh[s.card].German()
	case asking, answered:
		e := s.queue[s.at]
		if e.word != nil && (s.phase == answered || !e.reverse) {
			return e.word.German()
		}
		if s.phase == answered {
			if e.say != "" {
				return e.say
			}
			return spoken(e.Solution)
		}
	}
	return ""
}

func (s *session) view(a *App, w, h int) string {
	t := a.theme
	cw := min(w, 72)
	inner := cw - 4
	var title, body string
	var border color.Color = t.section(s.section)
	done, total := s.at, len(s.queue)

	switch s.phase {
	case introducing:
		word := s.fresh[s.card]
		title = fmt.Sprintf("New word %d of %d", s.card+1, len(s.fresh))
		border = t.gender(word.Article)
		lines := []string{"", "", t.word(word), "", word.English, ""}
		if word.Plural != "" && !word.PluralOnly() {
			lines = append(lines, fg(t.dim, "plural  ")+"die "+word.Plural)
		} else {
			lines = append(lines, "")
		}
		body = centered(inner, append(lines, "", bold(t.yellow, "♪ p")+fg(t.dim, " listen, then say it aloud"))...)
	case finished:
		title, body = "Done", s.summary(t, inner, h-6)
		border = t.green
	default:
		title = fmt.Sprintf("Question %d of %d", s.at+1, s.planned)
		if s.at >= s.planned {
			title = "Once more"
		}
		if s.phase == answered {
			done++
			border = t.red
			if s.good {
				border = t.green
			}
		}
		body = s.question(t, inner)
	}

	card := box(title, body, cw, min(h-3, 15), border)
	bar := t.meter(done, total, cw, t.section(s.section), t.green)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, bar+"\n"+strings.Repeat(" ", cw)+"\n"+card)
}

func (s *session) question(t theme, w int) string {
	e := s.queue[s.at]
	prompt := lipgloss.NewStyle().Bold(true).Render(e.Prompt)
	if e.word != nil {
		if prompt = t.word(*e.word); e.reverse {
			prompt = bold(t.cyan, e.word.English)
		}
	}
	lines := []string{"", prompt, fg(t.dim, e.Hint), ""}

	if len(e.Choices) > 0 {
		var buttons []string
		for i, c := range e.Choices {
			st := lipgloss.NewStyle().Foreground(t.gender(c)).Bold(true).Padding(0, 2).
				Border(lipgloss.NormalBorder()).BorderForeground(t.faint)
			if i == s.choice {
				st = st.BorderForeground(t.gender(c)).Reverse(true)
			}
			buttons = append(buttons, st.Render(fmt.Sprintf("%d %s", i+1, c)), " ")
		}
		lines = append(lines, lipgloss.JoinHorizontal(lipgloss.Top, buttons[:len(buttons)-1]...))
	} else {
		var field string
		c := t.cyan
		if s.phase == answered {
			field = s.input.Value() // no cursor once answered
			if c = t.red; s.good {
				c = t.green
			}
		} else {
			field = s.input.View()
		}
		lines = append(lines, lipgloss.NewStyle().Border(lipgloss.NormalBorder()).
			BorderForeground(c).Padding(0, 1).Width(36).MaxHeight(3).Render(field))
	}

	switch {
	case s.phase == answered && s.good:
		lines = append(lines, "", bold(t.green, "✓ Richtig!"), s.solution(t, e))
	case s.phase == answered:
		lines = append(lines, "", bold(t.red, "✗ ")+s.solution(t, e), fg(t.orange, e.Why))
	case s.phase == asking && e.word != nil && !e.reverse && !s.almost:
		lines = append(lines, "", bold(t.yellow, "♪ ctrl+p")+fg(t.dim, " listen"))
	case s.almost:
		lines = append(lines, "", fg(t.orange, "Almost! Check the spelling."))
	}
	if s.phase == answered {
		lines = append(lines, "", bold(t.yellow, "♪ p")+fg(t.dim, " listen"))
	}
	return centered(w, lines...)
}

func (s *session) solution(t theme, e exercise) string {
	if e.word != nil {
		return t.word(*e.word) + "  " + e.word.English
	}
	c := t.green
	if len(e.Choices) > 0 {
		c = t.gender(e.Answer)
	}
	return bold(c, e.Solution)
}

func (s *session) summary(t theme, w, h int) string {
	praise := "Weiter so!"
	if s.right == s.planned {
		praise = "Perfekt!"
	}
	lines := []string{"", bold(t.green, praise), "",
		t.meter(s.right, s.planned, 30, t.orange, t.green),
		fmt.Sprintf("%d of %d right first time", s.right, s.planned)}
	if s.note != "" {
		lines = append(lines, bold(t.cyan, s.note))
	}
	if len(s.missed) > 0 {
		lines = append(lines, "", fg(t.dim, "worth another look"))
		room := max(1, min(h, 13)-len(lines))
		for i, e := range s.missed {
			if i == room-1 && len(s.missed) > room {
				lines = append(lines, fg(t.dim, fmt.Sprintf("and %d more", len(s.missed)-i)))
				break
			}
			lines = append(lines, s.solution(t, e))
		}
	}
	return centered(w, lines...)
}

// centered centres each block, which may span several lines, within w.
func centered(w int, blocks ...string) string {
	for i, b := range blocks {
		blocks[i] = center(w, lipgloss.NewStyle().Align(lipgloss.Center).Render(lipgloss.Wrap(b, w, "")))
	}
	return strings.Join(blocks, "\n")
}

func (s *session) typing() bool { return s.phase == asking && len(s.queue[s.at].Choices) == 0 }

func (s *session) focus() tea.Cmd { return s.input.Focus() }

func direction(reverse bool) string {
	if reverse {
		return enDe
	}
	return deEn
}

// attempt describes the exercise for the history.
func (e exercise) attempt(answer string) Attempt {
	at := Attempt{Time: time.Now(), From: e.from, Question: e.Prompt, Hint: e.Hint,
		Expected: e.Answer, Answer: strings.TrimSpace(answer)}
	if e.word != nil {
		at.Question, at.Expected, at.Hint = e.word.German(), e.word.English, ""
		if e.reverse {
			at.Question, at.Expected = at.Expected, at.Question
		}
	}
	return at
}

// drop takes an exercise reported as wrong out of the session and the lesson,
// as if it had never been asked.
func (s *session) drop(a *App, e exercise) tea.Cmd {
	same := func(x exercise) bool { return x.Prompt == e.Prompt && x.Answer == e.Answer }
	wasRight := !slices.ContainsFunc(s.missed, same)
	kept := slices.DeleteFunc(slices.Clone(s.queue[:s.at]), same)
	rest := slices.DeleteFunc(slices.Clone(s.queue[s.at:]), same)
	s.at = len(kept)
	s.queue = append(kept, rest...)
	s.missed = slices.DeleteFunc(s.missed, same)
	s.planned--
	if wasRight {
		s.right--
	}
	at := e.attempt("")
	at.Flagged = true
	if cmd := a.record(at); cmd != nil {
		return cmd
	}
	if cmd := e.remove(); cmd != nil {
		return cmd
	}
	cmd := s.show(a)
	a.notice = "Removed. The tutor's lesson no longer has this exercise."
	return cmd
}
