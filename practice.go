package main

import (
	"fmt"
	"math/rand/v2"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const (
	practiceRound = 15
	masteredAfter = 3 // right answers in a row
)

// Practice directions, also used as keys in the progress file.
const (
	deEn     = "de-en"
	enDe     = "en-de"
	bothWays = "both"
)

var practiceModes = []struct{ key, name string }{
	{deEn, "German → English"},
	{enDe, "English → German"},
	{bothWays, "both ways"},
}

func practiceName(mode string) string {
	for _, m := range practiceModes {
		if m.key == mode {
			return m.name
		}
	}
	return ""
}

func directions(mode string) []string {
	if mode == bothWays {
		return []string{deEn, enDe}
	}
	return []string{mode}
}

// mastery counts the mastered words of a mode; "both ways" counts each
// direction separately, so its total is twice the number of words.
func (p *Progress) mastery(words []Word, mode string) (mastered, total int) {
	for _, dir := range directions(mode) {
		for _, w := range words {
			total++
			if p.Practice[dir][w.German()].Streak >= masteredAfter {
				mastered++
			}
		}
	}
	return mastered, total
}

// CountPractice records an answer. It leaves the review schedule alone.
func (p *Progress) CountPractice(dir, word string, right bool) {
	if p.Practice[dir] == nil {
		p.Practice[dir] = map[string]Record{}
	}
	r := p.Practice[dir][word]
	if right {
		r.Right++
		r.Streak++
	} else {
		r.Wrong++
		r.Streak = 0
	}
	p.Practice[dir][word] = r
}

// practiceWeight makes weak words come up more often than mastered ones.
func practiceWeight(r Record) int {
	switch {
	case r.Streak >= masteredAfter:
		return 1
	case r.Streak == 0 && r.Wrong > 0:
		return 8
	}
	return 4
}

// startPractice opens a round of translations from a topic ("" for all).
func (a *App) startPractice(mode, topic string) tea.Cmd {
	s := &session{name: "test " + practiceName(mode), section: secVocab,
		again: func(a *App) tea.Cmd { return a.startPractice(mode, topic) }}
	if topic != "" {
		s.name += " · " + topic
	}
	pool := append([]Word{}, a.data.In(topic)...)
	dirs := directions(mode)
	for len(pool) > 0 && len(s.queue) < practiceRound {
		dir := pick(dirs)
		sum := 0
		for _, w := range pool {
			sum += practiceWeight(a.progress.Practice[dir][w.German()])
		}
		i, n := 0, rand.IntN(sum)
		for ; ; i++ {
			if n -= practiceWeight(a.progress.Practice[dir][pool[i].German()]); n < 0 {
				break
			}
		}
		w := pool[i]
		pool = append(pool[:i], pool[i+1:]...)
		e := wordExercise(w, dir == enDe, func(right bool) { a.progress.CountPractice(dir, w.German(), right) })
		e.from = "practice/" + dir
		s.queue = append(s.queue, e)
	}
	return s.start(a)
}

// topicPicker chooses which words to test once the direction is known.
func topicPicker(mode string) *picker {
	return &picker{section: secVocab, name: "test " + practiceName(mode),
		text: practiceName(mode) + ", which words?", rows: func(a *App) []row {
			var rows []row
			for _, topic := range append([]string{""}, a.data.Topics...) {
				name := topic
				if topic == "" {
					name = "everything"
				}
				rows = append(rows, row{name, a.masteryBar(a.data.In(topic), mode, 20),
					func(a *App) tea.Cmd { return a.startPractice(mode, topic) }})
			}
			return rows
		}}
}

func (a *App) masteryBar(words []Word, mode string, width int) string {
	t := a.theme
	n, total := a.progress.mastery(words, mode)
	return t.meter(n, total, width, t.yellow, t.green) + fg(t.dim, fmt.Sprintf(" %d/%d", n, total))
}

func (a *App) practiceRows() []row {
	var rows []row
	for _, m := range practiceModes {
		rows = append(rows, row{"test " + m.name, a.masteryBar(a.data.Words, m.key, 14),
			func(a *App) tea.Cmd {
				a.push(topicPicker(m.key))
				return nil
			}})
	}
	return rows
}

// practiceStats is the vocabulary test part of the progress page.
func (a *App) practiceStats(width int) []string {
	t := a.theme
	out := []string{bold(t.yellow, "Vocabulary tests, words mastered")}
	for _, m := range practiceModes[:2] {
		right, asked := 0, 0
		for _, r := range a.progress.Practice[m.key] {
			right += r.Right
			asked += r.Right + r.Wrong
		}
		line := fmt.Sprintf("%-11s", strings.Replace(m.key, "-", " → ", 1)) + a.masteryBar(a.data.Words, m.key, width)
		if asked > 0 {
			line += fg(t.dim, fmt.Sprintf(", %d%% right", 100*right/asked))
		}
		out = append(out, line)
	}
	return out
}
