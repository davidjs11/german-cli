package main

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const (
	questionsPerTest = 15
	testMix          = "everything"
)

// GrammarTopic is one topic of the grammar test. See data/grammar.txt.
type GrammarTopic struct {
	ID, Title string
	Repeat    string // "lesson <id>" or "sheet <name>"
	Questions []LessonExercise
}

func loadGrammar(lessons []Lesson) ([]GrammarTopic, error) {
	var out []GrammarTopic
	header := ""
	err := eachLine("data/grammar.txt", func(topic string, f []string) error {
		if topic != header {
			header = topic
			h := strings.Split(topic, " | ")
			if len(h) != 3 {
				return fmt.Errorf("expected: [id | Title | what to repeat]")
			}
			kind, name, _ := strings.Cut(h[2], " ")
			if !(kind == "lesson" && slices.ContainsFunc(lessons, func(l Lesson) bool { return l.ID == name })) &&
				!(kind == "sheet" && slices.Contains(sheetNames(), name)) {
				return fmt.Errorf("there is no %s", h[2])
			}
			out = append(out, GrammarTopic{ID: h[0], Title: h[1], Repeat: h[2]})
		}
		if len(out) == 0 {
			return fmt.Errorf("a question needs a topic")
		}
		kind, prompt, ok := strings.Cut(f[0], ":")
		if !ok {
			return fmt.Errorf("expected: kind: prompt | hint | answer | why")
		}
		var l Lesson
		if err := l.parseExercise(kind, strings.Join(append([]string{prompt}, f[1:]...), "|")); err != nil {
			return err
		}
		t := &out[len(out)-1]
		t.Questions = append(t.Questions, l.Exercises...)
		return nil
	})
	return out, err
}

func (d *Data) grammarTopic(id string) (GrammarTopic, bool) {
	i := slices.IndexFunc(d.Grammar, func(t GrammarTopic) bool { return t.ID == id })
	if i < 0 {
		return GrammarTopic{}, false
	}
	return d.Grammar[i], true
}

// startTest opens a grammar test about one topic, or about everything. It
// corrects nothing until the end, unlike the drills.
func (a *App) startTest(id string) tea.Cmd {
	topics, name := a.data.Grammar, testMix
	if t, ok := a.data.grammarTopic(id); ok {
		topics, name = []GrammarTopic{t}, t.Title
	}
	s := &session{name: "test · " + name, section: secGrammar, exam: true,
		again: func(a *App) tea.Cmd { return a.startTest(id) }}

	// New questions and those missed last time go first.
	known := map[string]bool{}
	for _, at := range a.history.graded() {
		known[at.From+at.Question] = at.Right
	}
	var pools [][]exercise
	for _, t := range topics {
		var pool []exercise
		for _, q := range t.Questions {
			e := q.build()
			e.from = "test/" + t.ID
			pool = append(pool, e)
		}
		shuffle(pool)
		slices.SortStableFunc(pool, func(x, y exercise) int {
			kx, ky := known[x.from+x.Prompt], known[y.from+y.Prompt]
			switch {
			case kx == ky:
				return 0
			case ky:
				return -1
			}
			return 1
		})
		pools = append(pools, pool)
	}
	shuffle(pools)
	for i := 0; len(s.queue) < questionsPerTest; i++ { // take turns between topics
		before := len(s.queue)
		for _, pool := range pools {
			if i < len(pool) && len(s.queue) < questionsPerTest {
				s.queue = append(s.queue, pool[i])
			}
		}
		if len(s.queue) == before {
			break
		}
	}
	shuffle(s.queue)
	return s.start(a)
}

// testResult shows how a test went: the score, then every mistake explained.
type testResult struct {
	reader
	name  string
	again func(a *App) tea.Cmd
}

func newTestResult(a *App, s *session) *testResult {
	r := &testResult{name: s.name, again: s.again}
	r.section, r.count = secGrammar, 1
	if s.right < s.planned {
		r.count = 2
	}
	r.page = func(t theme, i int) (string, string) {
		if i == 0 {
			return "Result", a.testScore(s)
		}
		return "Your mistakes", testMistakes(t, s)
	}
	return r
}

func (r *testResult) title() string { return "grammar · " + r.name }

func (r *testResult) help() string {
	switch {
	case r.count == 1:
		return "enter done  r another test"
	case r.at == 0:
		return "enter see your mistakes  r another test  esc done"
	}
	return "↑↓ scroll  ← score  enter done  r another test"
}

func (r *testResult) update(a *App, msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "r":
			a.pop()
			return r.again(a)
		case "enter":
			if r.at == r.count-1 {
				return a.pop()
			}
		}
	}
	return r.reader.update(a, msg)
}

func (a *App) testScore(s *session) string {
	t := a.theme
	percent := 100 * s.right / s.planned
	praise := "Weiter üben! Keep practising."
	switch {
	case percent == 100:
		praise = "Perfekt!"
	case percent >= 80:
		praise = "Sehr gut!"
	case percent >= 60:
		praise = "Gut gemacht!"
	}
	out := []string{bold(t.green, praise) + fmt.Sprintf("  %d of %d right", s.right, s.planned),
		t.meter(s.right, s.planned, 40, t.orange, t.green), ""}

	type line struct {
		topic GrammarTopic
		Tally
	}
	var lines []line
	for _, topic := range a.data.Grammar {
		l := line{topic: topic}
		for i, e := range s.queue {
			if e.from != "test/"+topic.ID {
				continue
			}
			if s.results[i].right {
				l.Right++
			} else {
				l.Wrong++
			}
		}
		if l.Right+l.Wrong > 0 {
			lines = append(lines, l)
		}
	}
	slices.SortStableFunc(lines, func(x, y line) int { return y.Wrong - x.Wrong })
	for _, l := range lines {
		n := l.Right + l.Wrong
		text := fmt.Sprintf("%-22s", l.topic.Title) + t.meter(l.Right, n, 10, t.orange, t.green) +
			fmt.Sprintf(" %2d/%-2d", l.Right, n)
		if l.Wrong > 0 {
			text += fg(t.dim, "  repeat ") + fg(t.cyan, a.repeatName(l.topic.Repeat))
		}
		out = append(out, text)
	}
	return strings.Join(out, "\n")
}

// repeatName describes where a topic is explained.
func (a *App) repeatName(repeat string) string {
	kind, id, _ := strings.Cut(repeat, " ")
	if kind == "sheet" {
		return "cheatsheet " + id
	}
	i := slices.IndexFunc(a.data.Lessons, func(l Lesson) bool { return l.ID == id })
	return fmt.Sprintf("lesson %d", i+1)
}

func testMistakes(t theme, s *session) string {
	var out []string
	for i, e := range s.queue {
		if s.results[i].right {
			continue
		}
		answer := s.results[i].answer
		if answer == "" {
			answer = "(no answer)"
		}
		out = append(out, bold(t.cyan, e.Prompt)+fg(t.dim, "  "+e.Hint),
			fg(t.red, "✗ "+answer), fg(t.green, "✓ ")+bold(t.green, e.Solution))
		if e.Why != "" {
			out = append(out, "  "+fg(t.orange, e.Why))
		}
		out = append(out, "")
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// testRows lists the topics with the score of their latest answers.
func (a *App) testRows() []row {
	t := a.theme
	scores := a.history.scores()
	var rows []row
	for _, topic := range a.data.Grammar {
		score, tried := scores["test/"+topic.ID]
		value := "not tried"
		if tried {
			value = fmt.Sprintf("%d%% right lately", score.Recent)
		}
		rows = append(rows, row{topic.Title, t.meter(score.Recent, 100, 20, t.orange, t.green) + " " + fg(t.dim, value),
			func(a *App) tea.Cmd { return a.startTest(topic.ID) }})
	}
	return rows
}

// testStats sums up all grammar tests for the progress page.
func (a *App) testStats() (right, total int) {
	for _, at := range a.history.graded() {
		if strings.HasPrefix(at.From, "test/") {
			total++
			if at.Right {
				right++
			}
		}
	}
	return right, total
}

// picker is a list to choose from, one level below the main screen.
type picker struct {
	section    int
	name, text string
	rows       func(a *App) []row
	cursor     int
}

func (p *picker) title() string { return strings.ToLower(sectionNames[p.section]) + " · " + p.name }

func (p *picker) help() string { return "↑↓ move  enter start  esc back" }

func (p *picker) update(a *App, msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	rows := p.rows(a)
	n := len(rows)
	switch key.String() {
	case "up", "k":
		p.cursor = (p.cursor + n - 1) % n
	case "down", "j":
		p.cursor = (p.cursor + 1) % n
	case "esc", "left", "h", "q":
		return a.pop()
	case "enter", "right", "l":
		return rows[p.cursor].open(a)
	}
	return nil
}

func (p *picker) view(a *App, w, h int) string {
	c := a.theme.section(p.section)
	return box(p.text, list(p.rows(a), p.cursor, true, h-2, c), w, h, c)
}
