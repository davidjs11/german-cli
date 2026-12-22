package main

import (
	"slices"
	"strings"
	"testing"
)

func TestGrammarQuestions(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	for _, topic := range a.data.Grammar {
		if len(topic.Questions) < 10 {
			t.Errorf("%s has only %d questions", topic.ID, len(topic.Questions))
		}
		seen := map[string]bool{}
		for _, q := range topic.Questions {
			if seen[q.Prompt] {
				t.Errorf("%s: %q appears twice", topic.ID, q.Prompt)
			}
			seen[q.Prompt] = true
			if q.Why == "" {
				t.Errorf("%s: %q needs an explanation", topic.ID, q.Prompt)
			}
			s := &session{name: "x", section: secGrammar, exam: true, queue: []exercise{q.build()}}
			s.start(a)
			if got := press(t, a); strings.Contains(got, "…") || !strings.Contains(got, "└") {
				t.Errorf("%q does not fit:\n%s", q.Prompt, got)
			}
			a.pop()
		}
	}
}

func TestGrammarTest(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	press(t, a, "3", "enter", "enter")
	s := a.top().(*session)
	topics := map[string]bool{}
	var missed exercise
	for i := 0; i < questionsPerTest; i++ {
		e := s.queue[s.at]
		topics[e.from] = true
		answer := e.Answer
		if i == 3 {
			missed, answer = e, "quatsch"
		}
		s.answer(a, answer)
		if got := press(t, a); i < questionsPerTest-1 && (strings.Contains(got, "✗") || strings.Contains(got, "Richtig")) {
			t.Fatalf("a test must not correct before the end:\n%s", got)
		}
	}
	if len(topics) != len(a.data.Grammar) {
		t.Errorf("the test covers %d topics of %d", len(topics), len(a.data.Grammar))
	}
	if got := press(t, a); !strings.Contains(got, "14 of 15 right") || !strings.Contains(got, "repeat") || strings.Contains(got, "…") {
		t.Errorf("unexpected result:\n%s", got)
	}
	if got := press(t, a, "enter"); !strings.Contains(got, "✗ quatsch") || !strings.Contains(got, missed.Solution) {
		t.Errorf("unexpected mistakes:\n%s", got)
	}
	if right, n := a.testStats(); right != 14 || n != 15 {
		t.Errorf("history says %d of %d", right, n)
	}
	press(t, a, "r")
	if again, ok := a.top().(*session); !ok || len(a.stack) != 2 || slices.ContainsFunc(again.queue, func(e exercise) bool {
		return e.Prompt != missed.Prompt && slices.ContainsFunc(s.queue, func(x exercise) bool { return x.Prompt == e.Prompt })
	}) {
		t.Error("a second test should bring new questions or missed ones")
	}
	press(t, a, "esc")
	if err := a.open([]string{"test", "grammar", "perfect"}); err != nil {
		t.Fatal(err)
	}
	for s = a.top().(*session); len(s.results) < len(s.queue); {
		s.answer(a, "")
	}
	for range 60 { // scroll through a long list of mistakes
		press(t, a, "enter", "down", "left")
	}
}
