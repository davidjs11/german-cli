package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Attempt is one answer. Every answer is kept, one JSON object per line.
type Attempt struct {
	Time     time.Time `json:"time"`
	From     string    `json:"from"` // "drill/cases", "lesson/sein", "practice/en-de", ...
	Question string    `json:"question"`
	Hint     string    `json:"hint,omitempty"`
	Expected string    `json:"expected"`
	Answer   string    `json:"answer"` // empty: didn't know
	Right    bool      `json:"right"`
	Typo     bool      `json:"typo,omitempty"`    // almost right, got a second try
	Repeat   bool      `json:"repeat,omitempty"`  // asked again after a miss
	Flagged  bool      `json:"flagged,omitempty"` // the learner reported the exercise as wrong
	Seconds  int       `json:"seconds"`
}

// History is the file of all answers.
type History struct {
	path     string
	attempts []Attempt
}

func (h *History) load() error {
	b, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading the history: %w", err)
	}
	lines := bufio.NewScanner(bytes.NewReader(b))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var at Attempt
		// A line cut short by a crash is not worth refusing to start for.
		if json.Unmarshal(lines.Bytes(), &at) == nil {
			h.attempts = append(h.attempts, at)
		}
	}
	return lines.Err()
}

func (h *History) add(at Attempt) error {
	h.attempts = append(h.attempts, at)
	b, err := json.Marshal(at)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(h.path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(h.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

// record adds an answer to the history and stops the app if that fails.
func (a *App) record(at Attempt) tea.Cmd {
	if err := a.history.add(at); err != nil {
		a.err = fmt.Errorf("could not save the answer: %w", err)
		return tea.Quit
	}
	return nil
}

// graded returns first answers only: no second tries, no repeats, and nothing
// from exercises that were reported as wrong.
func (h *History) graded() []Attempt {
	flagged := map[string]bool{}
	for _, at := range h.attempts {
		if at.Flagged {
			flagged[at.From+at.Question+at.Expected] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(h.attempts), func(at Attempt) bool {
		return at.Typo || at.Repeat || at.Flagged || flagged[at.From+at.Question+at.Expected]
	})
}

// Mistake sums up the wrong answers to one question.
type Mistake struct {
	From     string   `json:"from"`
	Question string   `json:"question"`
	Hint     string   `json:"hint,omitempty"`
	Expected string   `json:"expected"`
	Answers  []string `json:"wrong_answers"`
	Times    int      `json:"times_wrong"`
	RightNow bool     `json:"right_last_time"`
}

// mistakes lists missed questions, the most repeated and recent ones first.
func (h *History) mistakes(limit int) []Mistake {
	byQuestion := map[string]*Mistake{}
	var order []*Mistake
	graded := h.graded()
	for i := len(graded) - 1; i >= 0; i-- { // newest first
		at := graded[i]
		key := at.From + at.Question + at.Expected
		m := byQuestion[key]
		if m == nil {
			m = &Mistake{From: at.From, Question: at.Question, Hint: at.Hint, Expected: at.Expected, RightNow: at.Right}
			byQuestion[key] = m
			order = append(order, m)
		}
		if at.Right {
			continue
		}
		m.Times++
		answer := at.Answer
		if strings.TrimSpace(answer) == "" {
			answer = "(didn't know)"
		}
		if !slices.Contains(m.Answers, answer) && len(m.Answers) < 4 {
			m.Answers = append(m.Answers, answer)
		}
	}
	var out []Mistake
	for _, m := range order {
		if m.Times > 0 {
			out = append(out, *m)
		}
	}
	slices.SortStableFunc(out, func(a, b Mistake) int {
		if a.RightNow != b.RightNow { // still wrong comes first
			if b.RightNow {
				return -1
			}
			return 1
		}
		return b.Times - a.Times
	})
	return out[:min(len(out), limit)]
}

// Score is the accuracy in one kind of exercise.
type Score struct {
	Answers int `json:"answers"`
	Percent int `json:"percent_right"`
	Recent  int `json:"percent_right_last_20"`
}

func (h *History) scores() map[string]Score {
	groups := map[string][]bool{}
	for _, at := range h.graded() {
		groups[at.From] = append(groups[at.From], at.Right)
	}
	percent := func(results []bool) int {
		n := 0
		for _, right := range results {
			if right {
				n++
			}
		}
		return 100 * n / len(results)
	}
	out := map[string]Score{}
	for from, r := range groups {
		out[from] = Score{len(r), percent(r), percent(r[max(0, len(r)-20):])}
	}
	return out
}
