package main

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed data
var dataFS embed.FS

// Word is one vocabulary entry. Article is empty for anything but nouns.
type Word struct {
	Topic    string
	Article  string
	Text     string // without the article
	English  string // alternatives separated by " / "
	Plural   string // empty when there is none to practise
	Weak     bool   // adds -(e)n outside the nominative
	Feminine string // die Lehrerin for der Lehrer
	Verb     *Verb
}

// German returns the word as it should be learnt: nouns carry their article.
func (w Word) German() string {
	if w.Article == "" {
		return w.Text
	}
	return w.Article + " " + w.Text
}

// PluralOnly reports nouns such as "die Eltern", which have no gender to drill.
func (w Word) PluralOnly() bool { return w.Plural == "pl" }

// Verb holds what is needed to conjugate a verb.
type Verb struct {
	Infinitive string
	English    string
	Stem       string   // changed stem for du/er, if any
	Forms      []string // all six forms, for fully irregular verbs
	Aux        string
	Participle string // empty when not drilled
}

// Data is all the learning material.
type Data struct {
	Words    []Word
	Verbs    []Verb
	Topics   []string
	Lessons  []Lesson
	Grammar  []GrammarTopic
	Messages []Message
	Examples map[string][]Example // by German word
}

func loadData() (*Data, error) {
	d := &Data{}
	err := eachLine("data/words.txt", func(topic string, f []string) error {
		if topic == "" || len(f) < 2 || f[0] == "" || f[1] == "" {
			return fmt.Errorf("expected a topic and at least: german | english")
		}
		w := Word{Topic: topic, Text: f[0], English: f[1]}
		if len(f) > 2 {
			art, noun, ok := strings.Cut(f[0], " ")
			if !ok || (art != "der" && art != "die" && art != "das") {
				return fmt.Errorf("a noun must start with der, die or das")
			}
			w.Article, w.Text = art, noun
			if f[2] != "-" {
				w.Plural = f[2]
			}
		}
		if len(f) > 3 {
			for flag := range strings.SplitSeq(f[3], ", ") {
				feminine, ok := strings.CutPrefix(flag, "f=")
				if !ok && flag != "weak" {
					return fmt.Errorf("unknown flag %q", flag)
				}
				w.Weak = w.Weak || !ok
				if ok {
					w.Feminine = feminine
				}
			}
		}
		d.Words = append(d.Words, w)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = eachLine("data/verbs.txt", func(_ string, f []string) error {
		if len(f) != 5 {
			return fmt.Errorf("expected 5 fields, got %d", len(f))
		}
		v := Verb{Infinitive: f[0], English: f[1], Aux: f[3]}
		if strings.Contains(f[2], ",") {
			if v.Forms = strings.Split(f[2], ","); len(v.Forms) != 6 {
				return fmt.Errorf("expected 6 present forms, got %d", len(v.Forms))
			}
		} else {
			v.Stem = f[2]
		}
		if f[4] != "-" {
			v.Participle = f[4]
		}
		d.Verbs = append(d.Verbs, v)
		d.Words = append(d.Words, Word{Topic: "verbs", Text: v.Infinitive, English: v.English, Verb: &v})
		return nil
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, w := range d.Words {
		if !seen[w.Topic] {
			seen[w.Topic] = true
			d.Topics = append(d.Topics, w.Topic)
		}
	}
	if d.Lessons, err = loadLessons(d.Words); err != nil {
		return nil, err
	}
	if d.Grammar, err = loadGrammar(d.Lessons); err != nil {
		return nil, err
	}
	if d.Examples, err = loadExamples(); err != nil {
		return nil, err
	}
	if d.Messages, err = loadMessages(); err != nil {
		return nil, err
	}
	return d, nil
}

// eachLine calls fn with the current [topic] and the "|"-separated fields of
// every line that is not blank or a comment.
func eachLine(path string, fn func(topic string, fields []string) error) error {
	b, err := dataFS.ReadFile(path)
	if err != nil {
		return err
	}
	topic := ""
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			topic = strings.Trim(line, "[]")
			continue
		}
		fields := strings.Split(line, "|")
		for j := range fields {
			fields[j] = strings.TrimSpace(fields[j])
		}
		if err := fn(topic, fields); err != nil {
			return fmt.Errorf("%s:%d: %w", path, i+1, err)
		}
	}
	return nil
}

func sheetNames() []string {
	files, _ := fs.Glob(dataFS, "data/sheets/*.txt")
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = strings.TrimSuffix(strings.TrimPrefix(f, "data/sheets/"), ".txt")
	}
	return names
}

// readSheet returns the title (first line) and the body of a cheatsheet.
func readSheet(name string) (title, body string, err error) {
	b, err := dataFS.ReadFile("data/sheets/" + name + ".txt")
	if err != nil {
		return "", "", fmt.Errorf("no cheatsheet called %q", name)
	}
	title, body, _ = strings.Cut(string(b), "\n")
	return title, body, nil
}
