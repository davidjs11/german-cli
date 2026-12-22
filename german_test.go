package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testData(t *testing.T) *Data {
	t.Helper()
	d, err := loadData()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDataIsUnambiguous(t *testing.T) {
	german, english := map[string]bool{}, map[string]string{}
	for _, w := range testData(t).Words {
		if german[w.German()] {
			t.Errorf("duplicate word %q", w.German())
		}
		german[w.German()] = true
		// English → German questions need a single right answer.
		if other, dup := english[w.English]; dup {
			t.Errorf("%q and %q share the prompt %q", other, w.German(), w.English)
		}
		english[w.English] = w.German()
	}
}

func TestPresent(t *testing.T) {
	want := map[string]string{
		"wohnen":    "wohne wohnst wohnt wohnen wohnt wohnen",
		"arbeiten":  "arbeite arbeitest arbeitet arbeiten arbeitet arbeiten",
		"heißen":    "heiße heißt heißt heißen heißt heißen",
		"fahren":    "fahre fährst fährt fahren fahrt fahren",
		"essen":     "esse isst isst essen esst essen",
		"lesen":     "lese liest liest lesen lest lesen",
		"nehmen":    "nehme nimmst nimmt nehmen nehmt nehmen",
		"öffnen":    "öffne öffnest öffnet öffnen öffnet öffnen",
		"kennen":    "kenne kennst kennt kennen kennt kennen",
		"lernen":    "lerne lernst lernt lernen lernt lernen",
		"finden":    "finde findest findet finden findet finden",
		"verstehen": "verstehe verstehst versteht verstehen versteht verstehen",
		"sein":      "bin bist ist sind seid sind",
	}
	for _, v := range testData(t).Verbs {
		w, ok := want[v.Infinitive]
		if !ok {
			continue
		}
		delete(want, v.Infinitive)
		f := v.Present()
		if got := strings.Join(f[:], " "); got != w {
			t.Errorf("%s: got %s, want %s", v.Infinitive, got, w)
		}
	}
	if len(want) > 0 {
		t.Errorf("verbs missing from the data: %v", want)
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		got, want    string
		right, close bool
	}{
		{"Die Tuer", "die Tür", true, false},
		{"  die  strasse. ", "die Straße", true, false},
		{"der Tür", "die Tür", false, false}, // a wrong article is no typo
		{"Tür", "die Tür", false, false},
		{"die Türr", "die Tür", false, true},
		{"dei Tür", "die Tür", false, true},
		{"", "ja", false, false},
	} {
		right, close := match(normalize(c.got), []string{normalize(c.want)})
		if right != c.right || close != c.close {
			t.Errorf("%q for %q: right=%v close=%v", c.got, c.want, right, close)
		}
	}
	for in, want := range map[string]string{"to go": "go", "the house": "house", "friend (male)": "friend"} {
		if got := normalizeEnglish(in); got != want {
			t.Errorf("normalizeEnglish(%q) = %q", in, got)
		}
	}
}

func TestDrillsMakeSoundQuestions(t *testing.T) {
	data := testData(t)
	for _, d := range drills {
		for range 500 {
			q := d.Make(data)
			if q.Answer == "" || !strings.Contains(q.Prompt, "___") || strings.ContainsAny(q.Solution, "_%") {
				t.Fatalf("%s: bad question %+v", d.Name, q)
			}
			if !strings.Contains(normalize(q.Solution), normalize(q.Answer)) {
				t.Fatalf("%s: solution does not contain the answer: %+v", d.Name, q)
			}
		}
	}
}

func TestProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "progress.json")
	p, err := loadProgress(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 30, 23, 0, 0, 0, time.Local)
	words := []Word{{Text: "ja"}, {Text: "nein"}}
	p.Grade("ja", true, now)
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if p, err = loadProgress(path); err != nil {
		t.Fatal(err)
	}
	if due, fresh := p.Split(words, now); len(due) != 0 || len(fresh) != 1 {
		t.Errorf("same day: due %v, fresh %v", due, fresh)
	}
	if due, _ := p.Split(words, now.AddDate(0, 0, 1)); len(due) != 1 {
		t.Error("the word should be due the next day")
	}
	for range 10 {
		p.Grade("ja", true, now)
	}
	if got := p.Cards["ja"].Box; got != len(intervals)-1 {
		t.Errorf("box = %d, want the last one", got)
	}
	p.Grade("ja", false, now)
	if got := p.Cards["ja"]; got.Box != 1 || got.Due != "2026-01-31" {
		t.Errorf("after a miss: %+v", got)
	}

	// A damaged file must be reported, never silently replaced.
	os.WriteFile(path, []byte("{"), 0o644)
	if _, err := loadProgress(path); err == nil {
		t.Error("expected an error for a damaged file")
	}
}
