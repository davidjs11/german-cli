package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// intervals is the number of days until a word in each box is asked again.
// A right answer moves a word up one box, a wrong one sends it back to box 1.
// Box 0 means "never seen".
var intervals = []int{0, 1, 3, 7, 16, 35}

const day = "2006-01-02"

type Card struct {
	Box int    `json:"box"`
	Due string `json:"due"` // YYYY-MM-DD, so strings compare in date order
}

type Tally struct {
	Right int `json:"right"`
	Wrong int `json:"wrong"`
}

// Record is how a word has gone in practice, in one direction.
type Record struct {
	Right  int `json:"right"`
	Wrong  int `json:"wrong"`
	Streak int `json:"streak"` // right answers in a row
}

type Progress struct {
	Cards    map[string]Card              `json:"cards"`    // by German word
	Drills   map[string]Tally             `json:"drills"`   // by drill name
	Lessons  map[string]LessonRecord      `json:"lessons"`  // by lesson id
	Practice map[string]map[string]Record `json:"practice"` // by direction, then German word
	path     string
}

func progressPath() (string, error) {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "german", "progress.json"), nil
}

func loadProgress(path string) (*Progress, error) {
	p := &Progress{path: path}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, p)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading progress from %s: %w", path, err)
	}
	if p.Cards == nil {
		p.Cards = map[string]Card{}
	}
	if p.Lessons == nil {
		p.Lessons = map[string]LessonRecord{}
	}
	if p.Practice == nil {
		p.Practice = map[string]map[string]Record{}
	}
	if p.Drills == nil {
		p.Drills = map[string]Tally{}
	}
	return p, nil
}

// Save writes to a temporary file first so an interruption can't lose progress.
func (p *Progress) Save() error {
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.path)
}

// Grade records the first answer to a word in a session.
func (p *Progress) Grade(word string, right bool, now time.Time) {
	c := p.Cards[word]
	if right {
		c.Box = min(c.Box+1, len(intervals)-1)
	} else {
		c.Box = 1
	}
	c.Due = now.AddDate(0, 0, intervals[c.Box]).Format(day)
	p.Cards[word] = c
}

func (p *Progress) CountDrill(name string, right bool) {
	t := p.Drills[name]
	if right {
		t.Right++
	} else {
		t.Wrong++
	}
	p.Drills[name] = t
}

// Split sorts words into those due for review and those never seen.
func (p *Progress) Split(words []Word, now time.Time) (due, fresh []Word) {
	today := now.Format(day)
	for _, w := range words {
		c, seen := p.Cards[w.German()]
		if !seen {
			fresh = append(fresh, w)
		} else if c.Due <= today {
			due = append(due, w)
		}
	}
	return due, fresh
}
