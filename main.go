// Command german is a small full-screen German trainer for the terminal.
package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const usage = `german                  open the app
german lesson [number]  today's lesson, or any other
german words [topic]    learn and review words
german test [de-en|en-de|both] [topic]
                        a vocabulary test
german test grammar [topic]
                        a grammar test
german drill [name]     go straight to a grammar drill
german sheet <name>     open a cheatsheet
german word [word]      look up a word, in German or English
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "german: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && slices.Contains([]string{"help", "-h", "--help"}, args[0]) {
		fmt.Print(usage)
		return nil
	}
	data, err := loadData()
	if err != nil {
		return err
	}
	path, err := progressPath()
	if err != nil {
		return err
	}
	progress, err := loadProgress(path)
	if err != nil {
		return err
	}
	a := newApp(data, progress)
	if err := errors.Join(a.history.load(), a.tutor.load()); err != nil {
		return err
	}
	if err := a.open(args); err != nil {
		return err
	}
	defer a.voice.close()
	defer a.tutor.stop()
	if _, err := tea.NewProgram(a).Run(); err != nil {
		return err
	}
	return a.err
}

// open goes to the screen named on the command line; esc leads to the menu.
func (a *App) open(args []string) error {
	if len(args) == 0 {
		a.push(newGreeting(a.data))
		return nil
	}
	if len(args) > 2 && (args[0] != "test" && args[0] != "practice" || len(args) > 3) {
		return fmt.Errorf("too many arguments, see: german help")
	}
	name := ""
	if len(args) >= 2 {
		name = strings.ToLower(args[1])
	}
	switch args[0] {
	case "lesson":
		i := max(0, a.nextLesson())
		if name != "" {
			n, err := strconv.Atoi(name)
			if err != nil || n < 1 || n > len(a.data.Lessons) {
				return fmt.Errorf("no lesson %q; there are %d", name, len(a.data.Lessons))
			}
			i = n - 1
		}
		a.push(&lessonReader{lesson: a.data.Lessons[i]})
	case "words":
		if name != "" && !slices.Contains(a.data.Topics, name) {
			return fmt.Errorf("no topic %q; there are: %s", name, strings.Join(a.data.Topics, ", "))
		}
		a.startWords(name)
	case "test", "practice": // practice is its former name
		if name == "grammar" {
			topic := testMix
			if len(args) == 3 {
				topic = strings.ToLower(args[2])
				if _, ok := a.data.grammarTopic(topic); !ok {
					ids := ""
					for _, t := range a.data.Grammar {
						ids += " " + t.ID
					}
					return fmt.Errorf("no grammar topic %q; there are:%s", topic, ids)
				}
			}
			a.startTest(topic)
			return nil
		}
		if name == "" {
			name = bothWays
		}
		if practiceName(name) == "" {
			return fmt.Errorf("no test %q; there are: de-en, en-de, both, grammar", name)
		}
		topic := ""
		if len(args) == 3 {
			topic = strings.ToLower(args[2])
			if !slices.Contains(a.data.Topics, topic) {
				return fmt.Errorf("no topic %q; there are: %s", topic, strings.Join(a.data.Topics, ", "))
			}
		}
		a.startPractice(name, topic)
	case "drill":
		if name == "" {
			name = "mix"
		}
		if _, ok := findDrill(name); !ok && name != "mix" {
			names := "mix"
			for _, d := range drills {
				names += ", " + d.Name
			}
			return fmt.Errorf("no drill %q; there are: %s", name, names)
		}
		a.startDrill(name)
	case "sheet":
		i := slices.Index(sheetNames(), name)
		if i < 0 {
			return fmt.Errorf("no cheatsheet %q; there are: %s", name, strings.Join(sheetNames(), ", "))
		}
		a.push(newSheetReader(i))
	case "word":
		if name == "" {
			a.push(newBrowser(a, ""))
			return nil
		}
		i := slices.IndexFunc(a.data.Words, func(w Word) bool {
			if normalize(w.German()) == normalize(name) || normalize(w.Text) == normalize(name) {
				return true
			}
			return slices.ContainsFunc(strings.Split(w.English, " / "), func(e string) bool {
				return normalizeEnglish(e) == normalizeEnglish(name)
			})
		})
		if i < 0 {
			return fmt.Errorf("%q is not in the vocabulary", name)
		}
		a.push(&wordPage{data: a.data, words: a.data.Words, at: i})
	default:
		return fmt.Errorf("unknown command %q, see: german help", args[0])
	}
	return nil
}
