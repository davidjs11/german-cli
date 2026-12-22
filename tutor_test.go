package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

const sampleReview = `{"summary":"You did *well*.\u001b[31m","strengths":["verbs"],
"problems":[{"title":"Accusative","why":"der becomes den","tip":"Ask: whom?"}],"next":["drill cases"],
"lesson":{"title":"Den or der","goal":"use the accusative","pages":[
 {"title":"The object","text":"LONG","examples":[{"german":"Ich sehe den Mann.","english":"I see the man."},{"german":"Er hat einen Hund.","english":"He has a dog."}]}],
"exercises":[
 {"kind":"gap","prompt":"Ich sehe ___ Hund.","hint":"the · der Hund","answers":["den"],"wrong":[],"why":"object"},
 {"kind":"choose","prompt":"Er hat ___ Bruder.","hint":"","answers":["einen"],"wrong":["ein","eine"],"why":"object"},
 {"kind":"translate","prompt":"I see the table.","hint":"","answers":["Ich sehe den Tisch."],"wrong":[],"why":""},
 {"kind":"order","prompt":"I have a dog.","hint":"","answers":["Ich habe einen Hund."],"wrong":[],"why":""},
 {"kind":"gap","prompt":"no gap here","hint":"","answers":["x"],"wrong":[],"why":""},
 {"kind":"gap","prompt":"___ and ___","hint":"","answers":["x"],"wrong":[],"why":""},
 {"kind":"choose","prompt":"Das ist ___.","hint":"","answers":["gut"],"wrong":["Gut!"],"why":""},
 {"kind":"translate","prompt":"Hello","hint":"","answers":[],"wrong":[],"why":""}]}}`

func fillHistory(a *App) {
	for i := range minAnswers {
		at := Attempt{Time: time.Now(), From: "drill/cases", Question: "Ich sehe ___ Hund.", Expected: "den", Answer: "der"}
		if i%3 == 0 {
			at = Attempt{Time: time.Now(), From: "drill/verbs", Question: "ich ___", Expected: "bin", Answer: "bin", Right: true}
		}
		a.history.add(at)
	}
}

func TestHistoryKeepsEveryAnswer(t *testing.T) {
	a := testApp(t, 80, 24)
	a.startPractice(enDe, "food")
	s := a.top().(*session)
	word := s.queue[0].word
	press(t, a, word.German()+"x", "enter")
	s.input.Reset()
	press(t, a, word.German(), "enter", "enter")
	press(t, a, "quatsch", "enter")

	h := &History{path: a.history.path}
	if err := h.load(); err != nil {
		t.Fatal(err)
	}
	if len(h.attempts) != 3 {
		t.Fatalf("%d answers on disk, want 3", len(h.attempts))
	}
	first, second, third := h.attempts[0], h.attempts[1], h.attempts[2]
	if !first.Typo || first.Right || !second.Right || second.From != "practice/en-de" ||
		second.Question != word.English || second.Expected != word.German() {
		t.Errorf("unexpected: %+v %+v", first, second)
	}
	if third.Answer != "quatsch" || third.Right || len(h.graded()) != 2 {
		t.Errorf("unexpected: %+v", third)
	}
	if m := h.mistakes(10); len(m) != 1 || m[0].Answers[0] != "quatsch" {
		t.Errorf("mistakes: %+v", m)
	}
	// A line cut short must not lose the rest or stop the app.
	f, _ := os.OpenFile(h.path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"from":"dri`)
	f.Close()
	h = &History{path: h.path}
	if err := h.load(); err != nil || len(h.attempts) != 3 {
		t.Errorf("after a crash: %d answers, %v", len(h.attempts), err)
	}
}

func TestTutor(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	var sent string
	a.tutor.ask = func(_ context.Context, in []byte) ([]byte, error) {
		sent = string(in)
		return []byte(strings.Replace(sampleReview, "LONG", strings.Repeat("Some *long* text. ", 60), 1)), nil
	}
	if got := press(t, a, "5", "enter", "enter"); !strings.Contains(got, "Answer 30 more") {
		t.Errorf("too early for a review:\n%s", got)
	}
	fillHistory(a)
	press(t, a, "enter")
	if _, ok := a.top().(*askTutor); !ok {
		t.Fatal("should ask before sending anything")
	}
	press(t, a, "esc")
	if a.tutor.busy {
		t.Fatal("esc must not send anything")
	}
	press(t, a, "enter")
	_, cmd := a.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !a.tutor.busy {
		t.Fatal("not working")
	}
	if press(t, a, "q"); !strings.Contains(a.notice, "again") {
		t.Error("quitting should warn first")
	}
	a.Update(cmd())
	if !strings.Contains(sent, `"wrong_answers"`) || !strings.Contains(sent, `"der"`) {
		t.Errorf("the mistakes were not sent: %s", sent)
	}
	if len(a.tutor.Reviews) != 1 || len(a.tutor.Reviews[0].Lesson.Exercises) != 4 {
		t.Fatalf("reviews: %+v", a.tutor.Reviews)
	}
	if strings.ContainsRune(a.tutor.Reviews[0].Summary, 0x1b) {
		t.Error("control characters must be removed")
	}
	press(t, a, "down", "down", "enter")
	if got := press(t, a); !strings.Contains(got, "You did well.") || a.tutor.unread() {
		t.Errorf("feedback:\n%s", got)
	}
	press(t, a, "down", "down", "esc", "up", "enter", "esc", "down", "down", "enter")

	r := a.top().(*lessonReader)
	if len(r.lesson.Pages) < 2 {
		t.Error("a long page should be split")
	}
	for i, p := range r.lesson.Pages {
		if !p.fits() {
			t.Errorf("page %d does not fit", i+1)
		}
		press(t, a, "enter")
	}
	s := a.top().(*session)
	press(t, a, "zzz", "enter", "x") // wrong answer, but the exercise is bad
	if s.planned != 3 || len(s.queue) != 3 || len(s.missed) != 0 || s.at != 0 || s.phase != asking {
		t.Errorf("after removing: planned %d, queue %d, missed %d, at %d", s.planned, len(s.queue), len(s.missed), s.at)
	}
	for s.phase == asking {
		s.answer(a, s.queue[s.at].Answer)
		press(t, a, "enter")
	}
	if rec := a.progress.Lessons[r.lesson.ID]; rec.Best != 100 {
		t.Errorf("result: %+v", rec)
	}
	press(t, a, "r")
	if again := a.top().(*session); len(again.queue) != 3 {
		t.Errorf("the removed exercise is back")
	}
	stored := &Tutor{path: a.tutor.path}
	if err := stored.load(); err != nil || len(stored.Reviews[0].Lesson.Exercises) != 3 || !stored.Reviews[0].Read {
		t.Errorf("stored: %v %+v", err, stored.Reviews)
	}
	in, _ := a.tutorInput(time.Now())
	if !strings.Contains(string(in), `"previous_review"`) || !strings.Contains(string(in), "Den or der") {
		t.Error("the next review should know about the last one")
	}
}

func TestRemovingExercises(t *testing.T) {
	a := testApp(t, 80, 24)
	var r Review
	if err := json.Unmarshal([]byte(sampleReview), &r); err != nil {
		t.Fatal(err)
	}
	r.ID = "1"
	if err := r.accept(); err != nil {
		t.Fatal(err)
	}
	a.tutor.Reviews = []Review{r}
	l, _ := r.lesson()
	a.startLessonPractice(l)
	s := a.top().(*session)
	s.answer(a, "zzz") // missed, comes back at the end
	press(t, a, "enter")
	for range 3 {
		s.answer(a, s.queue[s.at].Answer)
		press(t, a, "enter")
	}
	s.answer(a, "zzz")
	press(t, a, "x") // removed when it is asked again
	if s.phase != finished || s.planned != 3 || s.right != 3 || len(s.missed) != 0 {
		t.Errorf("phase %d, %d of %d", s.phase, s.right, s.planned)
	}
	press(t, a, "r")
	s = a.top().(*session)
	for range 3 {
		s.answer(a, s.queue[s.at].Answer)
		press(t, a, "x")
	}
	if s.phase != finished {
		t.Error("removing everything should end the session")
	}
	press(t, a, "enter")
	a.startLessonPractice(l) // must not crash
	if !strings.Contains(a.notice, "no exercises") {
		t.Errorf("notice %q", a.notice)
	}
}

func TestTutorFailure(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	fillHistory(a)
	for _, answer := range []string{"", "not json", "{}"} {
		a.tutor.ask = func(context.Context, []byte) ([]byte, error) {
			if answer == "" {
				return nil, errors.New("not logged in")
			}
			return []byte(answer), nil
		}
		a.Update(a.requestReview()())
		if a.tutor.busy || a.tutor.failure == "" || len(a.tutor.Reviews) != 0 {
			t.Errorf("%q: busy %v, failure %q", answer, a.tutor.busy, a.tutor.failure)
		}
		press(t, a, "5")
	}
}
