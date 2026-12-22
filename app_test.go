package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func testApp(t *testing.T, w, h int) *App {
	t.Helper()
	p, err := loadProgress(filepath.Join(t.TempDir(), "progress.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(testData(t), p)
	a.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return a
}

// press sends keys and checks that every frame exactly fills the window.
func press(t *testing.T, a *App, keys ...string) string {
	t.Helper()
	special := map[string]rune{"tab": tea.KeyTab, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
		"down": tea.KeyDown, "up": tea.KeyUp, "left": tea.KeyLeft, "right": tea.KeyRight}
	for _, k := range keys {
		if code, ok := special[k]; ok {
			a.Update(tea.KeyPressMsg{Code: code})
		} else {
			for _, r := range k {
				a.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
		}
		lines := strings.Split(a.render(), "\n")
		if len(lines) != a.h {
			t.Fatalf("after %q: %d lines in a window of %d", k, len(lines), a.h)
		}
		for _, l := range lines {
			if lipgloss.Width(l) != a.w {
				t.Fatalf("after %q: line is %d wide, window %d: %q", k, lipgloss.Width(l), a.w, ansi.Strip(l))
			}
		}
	}
	return ansi.Strip(a.render())
}

func TestEveryScreenFitsTheWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 18}, {80, 24}, {200, 60}} {
		a := testApp(t, size[0], size[1])
		for section := 1; section <= sections; section++ {
			press(t, a, string(rune('0'+section)), "enter")
			n := len(a.top().(*home).rows(a))
			for range n {
				press(t, a, "enter", "down", "right", "esc")
				for len(a.stack) > 1 {
					press(t, a, "esc")
				}
				press(t, a, "down")
			}
			press(t, a, "esc")
		}
	}
}

func TestWordSession(t *testing.T) {
	a := testApp(t, 80, 24)
	press(t, a, "2", "enter", "enter")
	s := a.top().(*session)
	press(t, a, "enter", "enter", "enter", "enter", "enter") // flashcards
	if s.phase != asking {
		t.Fatalf("phase = %v after the flashcards", s.phase)
	}
	missed := s.queue[0].word.German()
	press(t, a, "enter", "enter") // don't know the first one
	for s.phase == asking {
		press(t, a, s.queue[s.at].accepted[0], "enter")
		if !s.good {
			t.Fatalf("right answer refused for %+v", s.queue[s.at])
		}
		press(t, a, "enter")
	}
	if got := press(t, a); !strings.Contains(got, "4 of 5 right first time") || !strings.Contains(got, missed) {
		t.Errorf("unexpected summary:\n%s", got)
	}
	if len(a.progress.Cards) != 5 {
		t.Errorf("%d words saved, want 5", len(a.progress.Cards))
	}
	press(t, a, "r")
	if again := a.top().(*session); again == s || len(a.stack) != 2 {
		t.Error("r should replace the finished session with a new one")
	}
}

func TestDrillSessions(t *testing.T) {
	for _, d := range drills {
		a := testApp(t, 80, 18)
		if err := a.open([]string{"drill", d.Name}); err != nil {
			t.Fatal(err)
		}
		s := a.top().(*session)
		press(t, a, "x", "enter")
		press(t, a, "enter")
		for s.phase == asking {
			e := s.queue[s.at]
			if len(e.Choices) > 0 {
				for i, c := range e.Choices {
					if c == e.Answer {
						press(t, a, string(rune('1'+i)))
					}
				}
			} else {
				press(t, a, e.Answer, "enter")
			}
			if !s.good {
				t.Fatalf("%s: right answer refused for %+v", d.Name, e)
			}
			press(t, a, "enter")
		}
		if tally := a.progress.Drills[d.Name]; tally.Right+tally.Wrong != questionsPerDrill {
			t.Errorf("%s: tally %+v", d.Name, tally)
		}
	}
}

func TestPractice(t *testing.T) {
	for _, m := range practiceModes {
		a := testApp(t, 80, 24)
		if err := a.open([]string{"practice", m.key, "questions"}); err != nil {
			t.Fatal(err)
		}
		s := a.top().(*session)
		press(t, a, "enter", "enter") // miss one; it comes back at the end
		for s.phase == asking {
			if e := s.queue[s.at]; m.key != bothWays && e.reverse != (m.key == enDe) {
				t.Fatalf("%s asks in the wrong direction", m.key)
			}
			press(t, a, s.queue[s.at].accepted[0], "enter", "enter")
		}
		right, wrong := 0, 0
		for _, words := range a.progress.Practice {
			for _, r := range words {
				right, wrong = right+r.Right, wrong+r.Wrong
			}
		}
		if n := len(a.data.In("questions")); right != n-1 || wrong != 1 {
			t.Errorf("%s: %d right, %d wrong of %d", m.key, right, wrong, n)
		}
		if len(a.progress.Cards) != 0 {
			t.Error("practice must not touch the review schedule")
		}
		saved, err := loadProgress(a.progress.path)
		if err != nil || len(saved.Practice) != len(a.progress.Practice) {
			t.Errorf("practice was not saved: %v", err)
		}
	}
}

func TestMastery(t *testing.T) {
	a := testApp(t, 80, 24)
	words := []Word{{Text: "ja"}, {Text: "nein"}}
	check := func(want int) {
		t.Helper()
		if got, total := a.progress.mastery(words, bothWays); got != want || total != 4 {
			t.Errorf("mastery = %d/%d, want %d/4", got, total, want)
		}
	}
	for range masteredAfter {
		check(0)
		a.progress.CountPractice(enDe, "ja", true)
	}
	check(1)
	a.progress.CountPractice(enDe, "ja", false)
	check(0)
}

func TestNothingIsCutOffAtTheSmallestSize(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	for _, w := range a.data.Words { // the longest numbers possible
		a.progress.Cards[w.German()] = Card{Box: 1, Due: "2020-01-01"}
		for range masteredAfter {
			a.progress.CountPractice(deEn, w.German(), true)
			a.progress.CountPractice(enDe, w.German(), true)
		}
	}
	for _, d := range drills {
		a.progress.Drills[d.Name] = Tally{Right: 1000}
	}
	for _, l := range a.data.Lessons {
		a.progress.Lessons[l.ID] = LessonRecord{Done: "2020-01-01", Best: 100}
	}
	for section := 2; section <= sections; section++ { // lesson goals may be long
		if got := press(t, a, string(rune('0'+section))); strings.Contains(got, "…") {
			t.Errorf("section %d is cut off:\n%s", section, got)
		}
	}
}

func TestProgressShowsLessons(t *testing.T) {
	for _, h := range []int{minHeight, 22, 26} {
		a := testApp(t, minWidth, h)
		a.tutor.Reviews = []Review{{ID: "x", Lesson: PersonalLesson{Title: "Den", Goal: "Use den",
			Pages:     []PersonalPage{{Title: "Den", Text: "Masculine objects take den."}},
			Exercises: []PersonalExercise{{Kind: "gap", Prompt: "Ich sehe ___ Hund.", Answers: []string{"den"}}}}}}
		a.progress.Lessons[a.data.Lessons[0].ID] = LessonRecord{Best: 90}
		a.progress.Lessons[a.data.Lessons[1].ID] = LessonRecord{Best: 70}
		a.progress.Lessons["tutor-x"] = LessonRecord{Best: 50}
		got := press(t, a, "7")
		want := []string{"2/10, 80% average", "1/1, 50% average"}
		if h == minHeight {
			want = []string{"3/11, 70% average", "still new"}
		}
		for _, s := range append(want, "plurals") { // the last line
			if !strings.Contains(got, s) {
				t.Errorf("height %d: no %q in:\n%s", h, s, got)
			}
		}
	}
}

func TestLessons(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	words := 0
	for i, l := range a.data.Lessons {
		if a.nextLesson() != i {
			t.Fatalf("next lesson is %d, want %d", a.nextLesson(), i)
		}
		press(t, a, "1", "enter")
		r := &lessonReader{lesson: l}
		a.push(r)
		for r.page = range l.Pages {
			if n := len(r.lines(a.theme, minWidth-6)); n > minHeight-4 {
				t.Errorf("%s, page %d is %d lines too long", l.ID, r.page+1, n-minHeight+4)
			}
			if got := press(t, a, "down"); strings.Contains(got, "…") || strings.Contains(got, "*") {
				t.Errorf("%s, page %d is cut off or has a stray star:\n%s", l.ID, r.page+1, got)
			}
		}
		press(t, a, "enter")
		s := a.top().(*session)
		for s.phase == asking {
			e := s.queue[s.at]
			if s.speech() != "" {
				t.Errorf("%s: listening gives away %q", l.ID, e.Prompt)
			}
			if len(e.Choices) > 0 {
				s.answer(a, e.Answer)
			} else {
				press(t, a, e.Answer, "enter")
			}
			if got := press(t, a); !s.good || strings.Contains(got, "…") {
				t.Errorf("%s: answer refused or cut off:\n%s", l.ID, got)
			}
			press(t, a, "enter")
		}
		words += len(l.Words)
		if got := press(t, a); !strings.Contains(got, "Lesson done") {
			t.Errorf("no summary:\n%s", got)
		}
		press(t, a, "enter", "esc")
		if rec := a.progress.Lessons[l.ID]; rec.Best != 100 {
			t.Errorf("%s: %+v", l.ID, rec)
		}
	}
	if a.nextLesson() != -1 || len(a.progress.Cards) != words {
		t.Errorf("%d words added, want %d (a word may be in one lesson only)", len(a.progress.Cards), words)
	}
	press(t, a, "esc", "1")
}

func TestLessonMistakesAreReported(t *testing.T) {
	const ok = "title: T\ngoal: G\n== P\ntext\n== practice\n"
	for _, bad := range []string{
		"title: T\n", ok, ok + "gap: no gap | | x | ", ok + "gap: ___ | x", ok + "sing: ___ | | x | ",
		ok + "choose: ___ | | only | ", "words: Quatsch\n" + ok + "gap: ___ | | x | ",
	} {
		if _, err := parseLesson(bad, nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := parseLesson(ok+"gap: ___ | | x | ", nil); err != nil {
		t.Error(err)
	}
}

func TestSpeech(t *testing.T) {
	if got := spoken("er/sie/es fährt"); got != "er fährt" {
		t.Errorf("spoken = %q", got)
	}
	a := testApp(t, 80, 24)
	a.startPractice(enDe, "food")
	press(t, a, "p") // a letter of the answer, not the shortcut
	if s := a.top().(*session); s.input.Value() != "p" || s.speech() != "" {
		t.Errorf("input %q, speech %q", s.input.Value(), s.speech())
	}
	press(t, a, "enter", "p")
	if !a.voice.busy || a.voice.slow {
		t.Error("p should read the answer at normal speed")
	}
	press(t, a, "p")
	if !a.voice.slow {
		t.Error("a second p should be slow")
	}
	a.Update(spokenMsg{gen: a.voice.gen})
	if a.voice.busy {
		t.Error("still busy after speaking")
	}
	a.push(newSheetReader(0))
	press(t, a, "p") // nothing to pronounce, must not crash
}

func TestGreeting(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	if err := a.open(nil); err != nil {
		t.Fatal(err)
	}
	g := a.top().(*greeting)
	for i, m := range a.data.Messages {
		g.at = i
		got := press(t, a, "p")
		words := strings.Fields(m.Text + " " + m.Sub + " " + m.Note)
		for _, w := range words {
			if !strings.Contains(got, w) {
				t.Errorf("%q is missing from:\n%s", w, got)
				break
			}
		}
		if (g.speech() == "") != (m.Kind == "tip") {
			t.Errorf("wrong speech for %+v", m)
		}
	}
	for range 50 {
		before := g.at
		if press(t, a, "n"); g.at == before {
			t.Fatal("n showed the same message again")
		}
	}
	press(t, a, "down") // closes the window and moves in the menu
	if h, ok := a.top().(*home); !ok || h.section != secVocab {
		t.Error("the key should have reached the menu")
	}
}

func TestVocabulary(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	for word := range a.data.Examples {
		if !slices.ContainsFunc(a.data.Words, func(w Word) bool { return w.German() == word }) {
			t.Errorf("examples.txt has an unknown word %q", word)
		}
	}
	for i, w := range a.data.Words {
		if len(a.data.Examples[w.German()]) == 0 {
			t.Errorf("%s has no example", w.German())
		}
		p := &wordPage{data: a.data, words: a.data.Words, at: i}
		if n := max(len(p.facts(a, 33)), len(p.examples(a.theme, minWidth-4-34))); n > minHeight-4 {
			t.Errorf("the page of %s is %d lines too long", w.German(), n-minHeight+4)
		}
		a.push(p)
		for range p.say() {
			if got := press(t, a, "down"); strings.Contains(got, "…") {
				t.Errorf("cut off:\n%s", got)
			}
		}
		press(t, a, "esc")
		if !slices.ContainsFunc(wordTypes, w.Is) {
			t.Errorf("%s has no type", w.German())
		}
	}
}

func TestVocabularyFilters(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	b := newBrowser(a, "irregular verbs")
	a.push(b)
	has := func(german string) bool {
		return slices.ContainsFunc(b.words, func(w Word) bool { return w.German() == german })
	}
	if !has("gehen") || !has("sein") || !has("verstehen") || has("machen") || has("arbeiten") || has("öffnen") || has("antworten") {
		t.Errorf("irregular verbs: %d found", len(b.words))
	}
	if got := press(t, a, "tab"); !strings.Contains(got, "‹irregular verbs›") {
		t.Errorf("the filter is cut off:\n%s", got)
	}
	press(t, a, "left", "left")           // back to nouns
	press(t, a, "down", "right", "right") // second topic: food
	for _, w := range b.words {
		if w.Topic != "food" || w.Article == "" {
			t.Errorf("unexpected %s", w.German())
		}
	}
	if len(b.words) == 0 {
		t.Error("no food")
	}
	press(t, a, "tab", "/", "apple") // p is part of the search, not "listen"
	if len(b.words) != 1 || !has("der Apfel") {
		t.Errorf("search found %d words", len(b.words))
	}
	press(t, a, "enter", "enter")
	if p, ok := a.top().(*wordPage); !ok || p.speech() != "der Apfel" {
		t.Error("the word page did not open")
	}
	press(t, a, "esc", "/", "zzz", "enter", "enter", "down", "p", "s") // no matches, must not crash
	press(t, a, "/", "esc", "s")
	if s, ok := a.top().(*session); !ok || len(s.fresh) != newPerSession || s.fresh[0].Topic != "food" {
		t.Error("s should study the filtered words")
	}
}

func TestLookupBoxOpensEverywhere(t *testing.T) {
	const opening = "Opening WordReference"
	a := testApp(t, minWidth, minHeight)
	for _, args := range [][]string{nil, {"lesson"}, {"words"}, {"drill", "gender"}, {"sheet", "cases"}, {"word"}, {"word", "Hund"}} {
		if err := a.open(args); err != nil {
			t.Fatal(err)
		}
		before := a.top()
		if got := press(t, a, "w", "wow", "tab"); !strings.Contains(got, "wow") || !strings.Contains(got, "English → German") {
			t.Errorf("%v: no box:\n%s", args, got)
		}
		if got := press(t, a, "enter"); !strings.Contains(got, opening) || a.top() != before {
			t.Errorf("%v: enter should look it up and return to the screen:\n%s", args, got)
		}
		if got := press(t, a, "w", "esc"); strings.Contains(got, opening) || a.top() != before {
			t.Errorf("%v: esc should only close the box", args)
		}
	}
	a.startPractice(enDe, "food")
	s := a.top().(*session)
	press(t, a, "w") // a letter while typing
	ctrlL := tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl}
	a.Update(ctrlL)
	a.Update(ctrlL) // only one box at a time
	press(t, a, "x", "esc", "e")
	if a.top() != s || s.input.Value() != "we" {
		t.Errorf("the answer became %q", s.input.Value())
	}
}

func TestLookupURL(t *testing.T) {
	for word, want := range map[string]string{
		"": "https://www.wordreference.com/deen/", "schön & gut?": "https://www.wordreference.com/deen/sch%C3%B6n%20&%20gut%3F",
	} {
		if got := lookupURL("deen", word); got != want {
			t.Errorf("%q: %s", word, got)
		}
	}
}

func TestSearchFromTheMainScreen(t *testing.T) {
	a := testApp(t, minWidth, minHeight)
	press(t, a, "/", "hund", "enter")
	if b := a.top().(*browser); len(b.words) != 1 || b.speech() != "der Hund" {
		t.Errorf("found %d words", len(b.words))
	}
	press(t, a, "/", "esc")
	if b := a.top().(*browser); len(b.words) != len(a.data.Words) || b.cursor != 0 {
		t.Error("esc should clear the search")
	}
}

func TestWindowsDoNotMoveTheScreenBelow(t *testing.T) {
	for _, width := range []int{80, 100, 151} {
		for _, args := range [][]string{{"practice", "en-de", "food"}, {"words"}, {"word"}, {"sheet", "cases"}} {
			a := testApp(t, width, 40)
			if err := a.open(args); err != nil {
				t.Fatal(err)
			}
			before := strings.Split(press(t, a), "\n")
			a.openLookup()
			after := strings.Split(press(t, a), "\n")
			for y := 1; y < 12; y++ { // above the window
				if before[y] != after[y] {
					t.Errorf("%v at width %d, line %d moved:\n%s\n%s", args, width, y, before[y], after[y])
					break
				}
			}
		}
	}
}

func TestCtrlWDeletesAWord(t *testing.T) {
	a := testApp(t, 80, 24)
	a.startPractice(enDe, "food")
	s := a.top().(*session)
	press(t, a, "der Apfel")
	a.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	if a.top() != s || s.input.Value() != "der " {
		t.Errorf("the answer became %q", s.input.Value())
	}
	a.Update(tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl})
	l, ok := a.top().(*lookupBox)
	if !ok {
		t.Fatal("ctrl+l should open the lookup box")
	}
	press(t, a, "guten Tag")
	a.Update(tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl})
	if l.input.Value() != "guten " {
		t.Errorf("the lookup became %q", l.input.Value())
	}
}
