// Command german is a small full-screen German trainer for the terminal.
package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

const usage = `german                  open the app
german lesson [number]  today's lesson, or any other
german words [topic]    go straight to a word session
german practice [de-en|en-de|both] [topic]
                        translate words, as much as you like
german drill [name]     go straight to a grammar drill
german sheet <name>     open a cheatsheet
german verb <verb>      show a verb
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
	if err := a.open(args); err != nil {
		return err
	}
	defer a.voice.close()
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
	if len(args) > 2 && (args[0] != "practice" || len(args) > 3) {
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
	case "practice":
		if name == "" {
			name = bothWays
		}
		if practiceName(name) == "" {
			return fmt.Errorf("no practice mode %q; there are: de-en, en-de, both", name)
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
	case "verb":
		i := slices.IndexFunc(a.data.Verbs, func(v Verb) bool {
			return normalize(v.Infinitive) == normalize(name)
		})
		if i < 0 {
			return fmt.Errorf("%q is not in the verb list (data/verbs.txt)", name)
		}
		a.push(newVerbReader(a.data, i))
	default:
		return fmt.Errorf("unknown command %q, see: german help", args[0])
	}
	return nil
}
