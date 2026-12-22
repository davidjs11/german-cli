package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
)

// Question is one generated exercise.
type Question struct {
	Prompt   string
	Hint     string   // shown dimmed under the prompt
	Choices  []string // offered as buttons instead of typing
	Answer   string
	Solution string // shown after a wrong answer
	Why      string
}

// Drill generates an endless supply of questions about one grammar point.
type Drill struct {
	Name string
	Desc string
	Make func(d *Data) Question
}

var drills = []Drill{
	{"gender", "der, die or das", genderQuestion},
	{"cases", "the right article in a sentence", caseQuestion},
	{"verbs", "present tense", verbQuestion},
	{"perfect", "past with haben or sein", perfectQuestion},
	{"plurals", "one dog, two ...", pluralQuestion},
}

func pick[T any](s []T) T { return s[rand.IntN(len(s))] }

// pickWhere picks among the elements that satisfy keep.
func pickWhere[T any](s []T, keep func(T) bool) T {
	return pick(slices.DeleteFunc(slices.Clone(s), func(x T) bool { return !keep(x) }))
}

func genderQuestion(d *Data) Question {
	w := pickWhere(d.Words, func(w Word) bool { return w.Article != "" && !w.PluralOnly() })
	return Question{
		Prompt:   "___ " + w.Text,
		Hint:     w.English,
		Choices:  []string{"der", "die", "das"},
		Answer:   w.Article,
		Solution: w.German(),
		Why:      genderRule(w),
	}
}

// genderRule names the ending that gives a noun's gender away, if one does.
func genderRule(w Word) string {
	rules := []struct{ ending, article, text string }{
		{"ung", "die", "nouns ending in -ung are die"},
		{"chen", "das", "nouns ending in -chen are das"},
		{"e", "die", "most nouns ending in -e are die"},
	}
	for _, r := range rules {
		if strings.HasSuffix(w.Text, r.ending) {
			if r.article == w.Article {
				return r.text
			}
			return ""
		}
	}
	return ""
}

func pluralQuestion(d *Data) Question {
	w := pickWhere(d.Words, func(w Word) bool { return w.Plural != "" && !w.PluralOnly() })
	return Question{
		Prompt:   w.German() + ", zwei ___",
		Hint:     w.English,
		Answer:   w.Plural,
		Solution: "zwei " + w.Plural,
	}
}

func verbQuestion(d *Data) Question {
	v, p := pick(d.Verbs), rand.IntN(6)
	form := v.Present()[p]
	why := ""
	switch {
	case len(v.Forms) == 6:
		why = v.Infinitive + " is irregular, see its page in the vocabulary"
	case v.Stem != "" && (p == 1 || p == 2):
		why = fmt.Sprintf("the stem of %s changes to %s- for du and er/sie/es", v.Infinitive, v.Stem)
	}
	return Question{
		Prompt:   persons[p] + " ___",
		Hint:     v.Infinitive + ", " + v.English,
		Answer:   form,
		Solution: persons[p] + " " + form,
		Why:      why,
	}
}

func perfectQuestion(d *Data) Question {
	v, p := pickWhere(d.Verbs, func(v Verb) bool { return v.Participle != "" }), rand.IntN(6)
	return Question{
		Prompt:   persons[p] + " ___ ___",
		Hint:     v.Infinitive + ", " + v.English + ", in the past",
		Answer:   v.Perfect(p),
		Solution: persons[p] + " " + v.Perfect(p),
		Why:      v.Infinitive + " takes " + v.Aux,
	}
}

const (
	nominative = iota
	accusative
	dative
)

// Articles by case, then der/die/das gender.
var (
	definite = [3]map[string]string{
		{"der": "der", "die": "die", "das": "das"},
		{"der": "den", "die": "die", "das": "das"},
		{"der": "dem", "die": "der", "das": "dem"},
	}
	indefinite = [3]map[string]string{
		{"der": "ein", "die": "eine", "das": "ein"},
		{"der": "einen", "die": "eine", "das": "ein"},
		{"der": "einem", "die": "einer", "das": "einem"},
	}
)

var caseSentences = []struct {
	text       string // ___ is the article, % the noun
	grammar    int
	why        string
	peopleOnly bool
}{
	{"___ % ist hier.", nominative, "the subject is nominative", false},
	{"Das ist ___ %.", nominative, "after sein the noun stays nominative", false},
	{"Ich sehe ___ %.", accusative, "the object of sehen is accusative", false},
	{"Wir suchen ___ %.", accusative, "the object of suchen is accusative", false},
	{"Das ist für ___ %.", accusative, "für always takes the accusative", true},
	{"Er kommt ohne ___ %.", accusative, "ohne always takes the accusative", true},
	{"Wir sprechen von ___ %.", dative, "von always takes the dative", false},
	{"Sie kommt mit ___ %.", dative, "mit always takes the dative", true},
	{"Ich helfe ___ %.", dative, "helfen takes the dative", true},
	{"Das Kind steht neben ___ %.", dative, "neben takes the dative when it says where something is", false},
}

func caseQuestion(d *Data) Question {
	s := pick(caseSentences)
	topics := []string{"people", "home", "city", "things", "animals", "nature"}
	if s.peopleOnly {
		topics = topics[:1]
	}
	w := pickWhere(d.Words, func(w Word) bool {
		return slices.Contains(topics, w.Topic) && w.Article != "" &&
			w.Plural != "" && !w.PluralOnly() && !w.Weak
	})
	table, hint := definite, "the"
	if rand.IntN(2) == 0 {
		table, hint = indefinite, "a"
	}
	answer := table[s.grammar][w.Article]
	prompt := strings.Replace(s.text, "%", w.Text, 1)
	shown := answer
	if strings.HasPrefix(prompt, "___") {
		shown = strings.ToUpper(answer[:1]) + answer[1:]
	}
	return Question{
		Prompt:   prompt,
		Hint:     hint + " · " + w.German(),
		Answer:   answer,
		Solution: strings.Replace(prompt, "___", shown, 1),
		Why:      s.why,
	}
}
