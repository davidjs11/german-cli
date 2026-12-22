package main

import "strings"

var persons = [6]string{"ich", "du", "er/sie/es", "wir", "ihr", "sie/Sie"}

// Present returns the six present-tense forms, in the order of persons.
func (v Verb) Present() [6]string {
	if len(v.Forms) == 6 {
		return [6]string(v.Forms)
	}
	stem, ok := strings.CutSuffix(v.Infinitive, "en")
	if !ok {
		stem = strings.TrimSuffix(v.Infinitive, "n")
	}
	e := ""
	if needsE(stem) {
		e = "e"
	}
	du, er := stem+e+duEnding(stem+e), stem+e+"t"
	if v.Stem != "" { // a changed vowel never takes the extra e
		du, er = v.Stem+duEnding(v.Stem), v.Stem+"t"
	}
	return [6]string{stem + "e", du, er, v.Infinitive, stem + e + "t", v.Infinitive}
}

// Perfect returns e.g. "bin gegangen" for a person index.
func (v Verb) Perfect(person int) string {
	aux := [6]string{"habe", "hast", "hat", "haben", "habt", "haben"}
	if v.Aux == "sein" {
		aux = [6]string{"bin", "bist", "ist", "sind", "seid", "sind"}
	}
	return aux[person] + " " + v.Participle
}

// duEnding is -st, or just -t when the stem already ends in an s sound.
func duEnding(stem string) string {
	for _, s := range []string{"s", "ß", "z", "x"} {
		if strings.HasSuffix(stem, s) {
			return "t"
		}
	}
	return "st"
}

// needsE reports stems that need an e to be pronounceable: arbeit-e-t, öffn-e-t.
func needsE(stem string) bool {
	r := []rune(stem)
	if len(r) < 2 {
		return false
	}
	last, prev := r[len(r)-1], r[len(r)-2]
	switch last {
	case 't', 'd':
		return true
	case 'm', 'n':
		return strings.HasSuffix(stem, "chn") || !strings.ContainsRune("aeiouäöüylrhmn", prev)
	}
	return false
}

// Irregular reports verbs whose present or participle must be learnt.
func (v Verb) Irregular() bool {
	return len(v.Forms) == 6 || v.Stem != "" || v.Participle != v.regularParticiple()
}

func (v Verb) regularParticiple() string {
	stem := strings.TrimSuffix(strings.TrimSuffix(v.Infinitive, "n"), "e")
	if needsE(stem) {
		stem += "e"
	}
	for _, prefix := range []string{"be", "ver", "er", "ent", "zer", "ge", "miss"} {
		// "geben" and "beten" are stems, not prefixes: a vowel must follow later.
		if rest, ok := strings.CutPrefix(stem, prefix); ok && strings.ContainsAny(rest, "aeiouäöü") {
			return stem + "t"
		}
	}
	if strings.HasSuffix(v.Infinitive, "ieren") {
		return stem + "t"
	}
	return "ge" + stem + "t"
}
