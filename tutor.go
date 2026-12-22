package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	minAnswers   = 30 // before a first review makes sense
	minExercises = 3  // a personal lesson with fewer good ones is dropped
	tutorTimeout = 5 * time.Minute
)

// Review is what the tutor (Claude) wrote, as stored in tutor.json.
type Review struct {
	ID        string          `json:"id"`
	Time      time.Time       `json:"time"`
	Answers   int             `json:"answers"` // how many there were at the time
	Read      bool            `json:"read"`
	Summary   string          `json:"summary"`
	Strengths []string        `json:"strengths"`
	Problems  []ReviewProblem `json:"problems"`
	Next      []string        `json:"next"`
	Lesson    PersonalLesson  `json:"lesson"`
}

type ReviewProblem struct {
	Title string `json:"title"`
	Why   string `json:"why"`
	Tip   string `json:"tip"`
}

type PersonalLesson struct {
	Title     string             `json:"title"`
	Goal      string             `json:"goal"`
	Pages     []PersonalPage     `json:"pages"`
	Exercises []PersonalExercise `json:"exercises"`
}

type PersonalPage struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Examples []struct {
		German  string `json:"german"`
		English string `json:"english"`
	} `json:"examples"`
}

type PersonalExercise struct {
	Kind    string   `json:"kind"`
	Prompt  string   `json:"prompt"`
	Hint    string   `json:"hint"`
	Answers []string `json:"answers"`
	Wrong   []string `json:"wrong"`
	Why     string   `json:"why"`
}

const reviewSchema = `{"type":"object","additionalProperties":false,
"required":["summary","strengths","problems","next","lesson"],"properties":{
"summary":{"type":"string"},
"strengths":{"type":"array","items":{"type":"string"}},
"problems":{"type":"array","items":{"type":"object","additionalProperties":false,
 "required":["title","why","tip"],"properties":{
 "title":{"type":"string"},"why":{"type":"string"},"tip":{"type":"string"}}}},
"next":{"type":"array","items":{"type":"string"}},
"lesson":{"type":"object","additionalProperties":false,
 "required":["title","goal","pages","exercises"],"properties":{
 "title":{"type":"string"},"goal":{"type":"string"},
 "pages":{"type":"array","items":{"type":"object","additionalProperties":false,
  "required":["title","text","examples"],"properties":{
  "title":{"type":"string"},"text":{"type":"string"},
  "examples":{"type":"array","items":{"type":"object","additionalProperties":false,
   "required":["german","english"],"properties":{
   "german":{"type":"string"},"english":{"type":"string"}}}}}}},
 "exercises":{"type":"array","items":{"type":"object","additionalProperties":false,
  "required":["kind","prompt","hint","answers","wrong","why"],"properties":{
  "kind":{"type":"string","enum":["gap","choose","translate","order"]},
  "prompt":{"type":"string"},"hint":{"type":"string"},
  "answers":{"type":"array","items":{"type":"string"}},
  "wrong":{"type":"array","items":{"type":"string"}},
  "why":{"type":"string"}}}}}}}}`

// clean makes generated text safe to print: one line, no control characters.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func cleanAll(in []string) []string {
	var out []string
	for _, s := range in {
		if s = clean(s); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

// exercise converts a generated exercise, or says what is wrong with it.
func (p PersonalExercise) exercise() (LessonExercise, error) {
	e := LessonExercise{Kind: p.Kind, Prompt: clean(p.Prompt), Hint: clean(p.Hint),
		Answers: cleanAll(p.Answers), Why: clean(p.Why)}
	if len(e.Answers) == 0 {
		return e, fmt.Errorf("no answer")
	}
	if p.Kind == "choose" {
		e.Answers = append(e.Answers[:1:1], cleanAll(p.Wrong)...)
	}
	if err := e.check(); err != nil {
		return e, err
	}
	if len(e.Prompt) > 160 || len(e.Hint) > 120 || len(e.Why) > 240 {
		return e, fmt.Errorf("too long")
	}
	return e, nil
}

// accept tidies a fresh review and drops exercises that can't be used.
func (r *Review) accept() error {
	r.Summary = clean(r.Summary)
	if r.Summary == "" {
		return fmt.Errorf("the review came back empty")
	}
	r.Strengths, r.Next = cleanAll(r.Strengths), cleanAll(r.Next)
	for i, p := range r.Problems {
		r.Problems[i] = ReviewProblem{clean(p.Title), clean(p.Why), clean(p.Tip)}
	}
	l := &r.Lesson
	l.Title, l.Goal = clean(l.Title), clean(l.Goal)
	l.Exercises = slices.DeleteFunc(l.Exercises, func(e PersonalExercise) bool {
		_, err := e.exercise()
		return err != nil
	})
	if l.Title == "" || len(l.Pages) == 0 || len(l.Exercises) < minExercises {
		*l = PersonalLesson{} // the feedback is still worth showing
	}
	return nil
}

// lesson turns the stored lesson into one the app can show. Long pages are
// split so that they fit the smallest window.
func (r Review) lesson() (Lesson, bool) {
	l := Lesson{ID: "tutor-" + r.ID, Title: r.Lesson.Title, Goal: r.Lesson.Goal, Personal: true}
	for _, e := range r.Lesson.Exercises {
		if ex, err := e.exercise(); err == nil {
			l.Exercises = append(l.Exercises, ex)
		}
	}
	if len(l.Exercises) == 0 {
		return l, false
	}
	for _, p := range r.Lesson.Pages {
		var items []PageLine
		for text := range strings.SplitSeq(p.Text, "\n") {
			if text = clean(text); text != "" {
				items = append(items, PageLine{Text: text}, PageLine{})
			}
		}
		for _, ex := range p.Examples {
			if de, en := clean(ex.German), clean(ex.English); de != "" {
				items = append(items, PageLine{German: strings.ReplaceAll(de, "*", ""), English: strings.ReplaceAll(en, "*", "")})
			}
		}
		page := Page{Title: clean(p.Title)}
		for _, item := range items {
			longer := Page{page.Title, append(slices.Clone(page.Lines), item)}
			if len(page.Lines) > 0 && !longer.fits() {
				l.Pages = append(l.Pages, page)
				page.Lines = nil
				if item == (PageLine{}) {
					continue
				}
			}
			page.Lines = append(page.Lines, item)
		}
		if len(page.Lines) > 0 {
			l.Pages = append(l.Pages, page)
		}
	}
	return l, len(l.Pages) > 0
}

func (p Page) fits() bool {
	r := lessonReader{lesson: Lesson{Pages: []Page{p}}}
	return len(r.lines(newTheme(true), minWidth-6)) <= minHeight-4
}

// Tutor keeps the reviews and asks Claude for new ones.
type Tutor struct {
	path    string
	Reviews []Review `json:"reviews"` // oldest first
	busy    bool
	failure string // why the last request failed
	cancel  context.CancelFunc
	ask     func(ctx context.Context, input []byte) ([]byte, error)
}

func (t *Tutor) load() error {
	b, err := os.ReadFile(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(b, t)
	}
	if err != nil {
		return fmt.Errorf("reading the tutor's reviews from %s: %w", t.path, err)
	}
	return nil
}

func (t *Tutor) save() error {
	b, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(t.path, b)
}

func (t *Tutor) unread() bool {
	return len(t.Reviews) > 0 && !t.Reviews[len(t.Reviews)-1].Read
}

func (t *Tutor) stop() {
	if t.cancel != nil {
		t.cancel()
	}
}

func (a *App) saveTutor() tea.Cmd {
	if err := a.tutor.save(); err != nil {
		a.err = fmt.Errorf("could not save the review: %w", err)
		return tea.Quit
	}
	return nil
}

// tutorInput is everything Claude gets to see.
func (a *App) tutorInput(now time.Time) ([]byte, error) {
	type lesson struct {
		Title string `json:"title"`
		Goal  string `json:"goal"`
		Done  bool   `json:"done"`
		Best  int    `json:"best_percent,omitempty"`
	}
	type personal struct {
		Title string `json:"title"`
		Done  bool   `json:"done"`
		Best  int    `json:"best_percent,omitempty"`
	}
	type previous struct {
		Date     string          `json:"date"`
		Summary  string          `json:"summary"`
		Problems []ReviewProblem `json:"problems"`
		Answers  int             `json:"answers_since"`
	}
	in := struct {
		Today    string           `json:"today"`
		Level    string           `json:"level"`
		Answers  int              `json:"answers_total"`
		Scores   map[string]Score `json:"scores"`
		Mistakes []Mistake        `json:"mistakes"`
		Lessons  []lesson         `json:"lessons"`
		Drills   []string         `json:"available_drills"`
		Tests    []string         `json:"available_grammar_tests"`
		Topics   []string         `json:"available_topics"`
		Known    []string         `json:"known_words"`
		Learning []string         `json:"learning_words"`
		Previous *previous        `json:"previous_review,omitempty"`
		Personal []personal       `json:"earlier_personal_lessons,omitempty"`
	}{
		Today: now.Format(day), Level: "A1", Answers: len(a.history.graded()),
		Scores: a.history.scores(), Mistakes: a.history.mistakes(40), Topics: a.data.Topics,
	}
	for _, l := range a.data.Lessons {
		rec, done := a.progress.Lessons[l.ID]
		in.Lessons = append(in.Lessons, lesson{l.Title, l.Goal, done, rec.Best})
	}
	for _, d := range drills {
		in.Drills = append(in.Drills, d.Name)
	}
	for _, t := range a.data.Grammar {
		in.Tests = append(in.Tests, t.Title)
	}
	for _, w := range a.data.Words {
		switch a.progress.stage(w) {
		case "learning":
			in.Learning = append(in.Learning, w.German())
		case "familiar", "well known":
			in.Known = append(in.Known, w.German())
		}
	}
	for i, r := range a.tutor.Reviews {
		if i == len(a.tutor.Reviews)-1 {
			in.Previous = &previous{r.Time.Format(day), r.Summary, r.Problems, in.Answers - r.Answers}
		}
		if r.Lesson.Title != "" {
			rec, done := a.progress.Lessons["tutor-"+r.ID]
			in.Personal = append(in.Personal, personal{r.Lesson.Title, done, rec.Best})
		}
	}
	return json.MarshalIndent(in, "", " ")
}

type reviewMsg struct {
	review Review
	err    error
}

// requestReview asks Claude in the background; the app stays usable.
func (a *App) requestReview() tea.Cmd {
	now := time.Now()
	input, err := a.tutorInput(now)
	if err != nil {
		a.tutor.failure = err.Error()
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), tutorTimeout)
	a.tutor.busy, a.tutor.failure, a.tutor.cancel = true, "", cancel
	answers, ask := len(a.history.graded()), a.tutor.ask
	return func() tea.Msg {
		defer cancel()
		out, err := ask(ctx, input)
		if err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				err = fmt.Errorf("Claude took too long")
			}
			return reviewMsg{err: err}
		}
		var r Review
		if err := json.Unmarshal(out, &r); err != nil {
			return reviewMsg{err: fmt.Errorf("unexpected answer: %w", err)}
		}
		r.ID, r.Time, r.Answers, r.Read = now.Format("20060102-150405"), now, answers, false
		return reviewMsg{r, r.accept()}
	}
}

func (a *App) receiveReview(msg reviewMsg) tea.Cmd {
	a.tutor.busy = false
	if msg.err != nil {
		a.tutor.failure = clean(msg.err.Error())
		a.notice = "The tutor could not finish. See the Tutor section."
		return nil
	}
	a.tutor.Reviews = append(a.tutor.Reviews, msg.review)
	a.notice = "Your review is ready. See the Tutor section."
	return a.saveTutor()
}

// askClaude runs Claude Code once. Without tools it can only return text, and
// safe mode keeps the user's own hooks, plugins and instructions out of it.
func askClaude(ctx context.Context, input []byte) ([]byte, error) {
	if !has("claude") {
		return nil, fmt.Errorf("Claude Code is not installed")
	}
	system, err := dataFS.ReadFile("data/tutor.txt")
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "claude", "-p", "--tools", "", "--safe-mode",
		"--no-session-persistence", "--output-format", "json",
		"--system-prompt", string(system), "--json-schema", reviewSchema)
	cmd.Dir = os.TempDir()
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()

	var out struct {
		IsError    bool            `json:"is_error"`
		Result     string          `json:"result"`
		Structured json.RawMessage `json:"structured_output"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("%w %s", runErr, firstLine(stderr.String()))
		}
		return nil, fmt.Errorf("unexpected answer: %w", err)
	}
	if out.IsError || runErr != nil {
		return nil, fmt.Errorf("Claude said: %s", firstLine(out.Result))
	}
	if len(out.Structured) == 0 {
		return nil, fmt.Errorf("Claude returned no review")
	}
	return out.Structured, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func writeFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// personalLessons returns every lesson the tutor wrote that can still be taken.
func (a *App) personalLessons() (out []Lesson) {
	for _, r := range a.tutor.Reviews {
		if l, ok := r.lesson(); ok {
			out = append(out, l)
		}
	}
	return out
}

// personalLesson finds a stored lesson by its id.
func (a *App) personalLesson(id string) (Lesson, bool) {
	for _, r := range a.tutor.Reviews {
		if "tutor-"+r.ID == id {
			return r.lesson()
		}
	}
	return Lesson{}, false
}

// removeExercise deletes a wrong exercise from a personal lesson for good.
func (a *App) removeExercise(id string, e LessonExercise) tea.Cmd {
	for i := range a.tutor.Reviews {
		r := &a.tutor.Reviews[i]
		if "tutor-"+r.ID != id {
			continue
		}
		r.Lesson.Exercises = slices.DeleteFunc(r.Lesson.Exercises, func(p PersonalExercise) bool {
			ex, err := p.exercise()
			return err == nil && ex.Prompt == e.Prompt && slices.Equal(ex.Answers, e.Answers)
		})
	}
	return a.saveTutor()
}

// tutorRows is the Tutor section of the main screen.
func (a *App) tutorRows() []row {
	t := a.theme
	graded := len(a.history.graded())
	since := graded
	if n := len(a.tutor.Reviews); n > 0 {
		since = max(0, graded-a.tutor.Reviews[n-1].Answers)
	}
	status := fg(t.dim, fmt.Sprintf("%d answers to look at", since))
	switch {
	case a.tutor.busy:
		status = bold(t.orange, "Claude is writing ...")
	case graded < minAnswers:
		status = fg(t.dim, fmt.Sprintf("%d more answers needed", minAnswers-graded))
	case a.tutor.failure != "":
		status = fg(t.red, a.tutor.failure)
	}
	rows := []row{{"new review", status, func(a *App) tea.Cmd {
		switch {
		case a.tutor.busy:
			a.notice = "Claude is still writing. You can keep practising."
		case graded < minAnswers:
			a.notice = fmt.Sprintf("Answer %d more questions first, so there is something to review.", minAnswers-graded)
		default:
			a.push(&askTutor{})
		}
		return nil
	}}}
	mistakes := a.history.mistakes(100)
	rows = append(rows, row{"mistakes", fg(t.dim, fmt.Sprintf("%d questions you missed", len(mistakes))), func(a *App) tea.Cmd {
		if len(mistakes) == 0 {
			a.notice = "No mistakes yet."
			return nil
		}
		a.push(&reader{section: secTutor, count: 1, page: func(t theme, _ int) (string, string) {
			return "Your mistakes", mistakesPage(t, mistakes)
		}})
		return nil
	}})
	n := len(a.tutor.Reviews)
	if n == 0 {
		return rows
	}
	label := fg(t.dim, "from "+a.tutor.Reviews[n-1].Time.Format("2 January"))
	if a.tutor.unread() {
		label = bold(t.green, "● new")
	}
	rows = append(rows, row{"feedback", label, func(a *App) tea.Cmd {
		a.push(&reader{section: secTutor, count: n, page: func(t theme, i int) (string, string) {
			r := a.tutor.Reviews[n-1-i] // newest first
			return "Review of " + r.Time.Format("2 January"), r.page(t)
		}})
		if a.tutor.unread() {
			a.tutor.Reviews[n-1].Read = true
			return a.saveTutor()
		}
		return nil
	}})
	for i := n - 1; i >= 0; i-- {
		l, ok := a.tutor.Reviews[i].lesson()
		if !ok {
			continue
		}
		mark := bold(t.orange, "● ") + fg(t.dim, l.Title)
		if rec, done := a.progress.Lessons[l.ID]; done {
			mark = bold(t.green, "✓ ") + fg(t.dim, fmt.Sprintf("%3d%% %s", rec.Best, l.Title))
		}
		rows = append(rows, row{"lesson " + a.tutor.Reviews[i].Time.Format("2 Jan"), mark, func(a *App) tea.Cmd {
			a.push(&lessonReader{lesson: l})
			return nil
		}})
	}
	return rows
}

func (r Review) page(t theme) string {
	out := []string{r.Summary}
	section := func(title string, lines []string) {
		if len(lines) > 0 {
			out = append(out, "", bold(t.cyan, title))
			out = append(out, lines...)
		}
	}
	bullets := func(items []string, mark string) (lines []string) {
		for _, s := range items {
			lines = append(lines, mark+" "+s)
		}
		return lines
	}
	section("Going well", bullets(r.Strengths, fg(t.green, "✓")))
	var problems []string
	for i, p := range r.Problems {
		if i > 0 {
			problems = append(problems, "")
		}
		problems = append(problems, bold(t.orange, p.Title), p.Why, fg(t.yellow, "→ "+p.Tip))
	}
	section("Work on", problems)
	section("Next", bullets(r.Next, fg(t.cyan, "•")))
	if r.Lesson.Title != "" {
		section("Your lesson", []string{r.Lesson.Title + ": " + r.Lesson.Goal})
	}
	return emphasis.ReplaceAllStringFunc(strings.Join(out, "\n"), func(m string) string {
		return bold(t.cyan, strings.Trim(m, "*"))
	})
}

func mistakesPage(t theme, mistakes []Mistake) string {
	var out []string
	for _, m := range mistakes {
		state := fg(t.red, "✗")
		if m.RightNow {
			state = fg(t.green, "✓") // got it right since
		}
		question := m.Question
		if m.Hint != "" {
			question += fg(t.dim, "  "+m.Hint)
		}
		out = append(out, state+" "+question,
			"  "+bold(t.green, m.Expected)+fg(t.dim, "  you said: "+strings.Join(m.Answers, ", ")), "")
	}
	return strings.Join(out, "\n")
}

// askTutor confirms what is about to be sent.
type askTutor struct{}

func (*askTutor) title() string { return "tutor" }

func (*askTutor) help() string { return "enter ask Claude  esc cancel" }

func (*askTutor) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch key.String() {
	case "enter":
		a.pop()
		a.notice = "Claude is looking at your answers. Keep practising, this takes a minute or two."
		return a.requestReview()
	case "esc", "q":
		return a.pop()
	}
	return nil
}

func (*askTutor) view(a *App, w, h int) string {
	t := a.theme
	const width = 58
	body := lipgloss.Wrap("\nClaude will read a summary of your results: scores, mistakes "+
		"with what you typed, finished lessons and the words you know. "+
		"It then writes feedback and a lesson for you.\n\n"+
		fg(t.dim, "The summary is sent to Anthropic through your Claude Code, and counts towards your usage there.")+"\n", width-4, "")
	below := a.stack[len(a.stack)-2].view(a, w, h)
	return overlay(below, box("Ask for a review", body, width, lipgloss.Height(body)+2, t.section(secTutor)), w, h)
}
