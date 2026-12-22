# german

A small, colourful full-screen German trainer for the terminal.

It has short daily lessons (A1), vocabulary with spaced repetition, translation
practice, generated grammar drills, cheatsheets and pronunciation.

## Getting started

You need Go 1.26 or newer and a terminal of at least 80 × 18.

    go build && ./german        # or: go install

Move with the arrow keys, enter to open, esc to go back. The bottom line always
shows the keys that work. You can also jump straight in:

    german lesson [number]  today's lesson, or any other
    german words [topic]    a word session
    german practice [de-en|en-de|both] [topic]
                            translate words
    german drill [name]     a grammar drill
    german sheet <name>     a cheatsheet
    german word [word]      look up a word, in German or English

No umlaut keys? Type ae, oe, ue, ss.

## How it works

**Lessons** explain one topic each, then test it. Take one a day, in order. When
you finish one, its words join your reviews.

**Vocabulary** lists every word. Filter by type (nouns, irregular verbs, ...), topic or
your progress, or search with `/`. Each word has a page with its meaning, forms and
examples. Press `s` to study the words you filtered.

**Search** with `/`, also from the main screen.

Press `w` anywhere (`ctrl+w` while typing) to look up any word on
WordReference. The result opens in your browser.

**Learn & review** uses spaced repetition: each time you remember a word it comes back
later (1, 3, 7, 16, 35 days); if you miss it, it comes back tomorrow. Young words
are asked German → English, older ones English → German. Each session adds five
new words. Nouns are always shown with their article, coloured by gender.

**Practice** is free translation, German → English, English → German or both, 15
words at a time from any topic. Words you miss come up more often, and three right
answers in a row count as mastered, tracked separately for each direction. It does
not affect the review schedule.

**Drills** are generated from the word and verb lists, ten questions at a time.
Mistakes show the rule and are asked again at the end.

A good routine is ten minutes a day: a lesson, then a word session.

**Messages**: opening the app shows a song, a joke or a tip. Press `n` for another
one, or carry on with any other key.

## Listening

Press `p` (`ctrl+p` while typing) to hear the German on the screen, and again to
hear it slower. This uses espeak-ng or spd-say if present. For a natural voice, run
`./install-voice.sh` once: it installs Piper and a German voice, about 270 MB, which
work offline.

## Adding material

Lessons are text files in `data/lessons/`; the format is described in the README
there.

For the rest, edit `data/words.txt`, `data/verbs.txt`, `data/examples.txt`,
`data/messages.txt` or add a file to `data/sheets/`. Rebuild afterwards. The formats are described at the top of the files. `go test` catches
duplicates and ambiguous translations.

Your progress lives in `~/.local/share/german/progress.json`, outside the
repository.

## Code

| Files | |
|---|---|
| `app.go`, `home.go`, `style.go` | window, main menu, colours and panels |
| `lessons.go`, `practice.go`, `drills.go` | what gets asked |
| `session.go`, `answer.go` | asking questions and checking answers |
| `progress.go` | saved progress and the review schedule |
| `greeting.go` | the message shown when the app opens |
| `vocab.go`, `verbs.go` | word list, word pages, conjugation |
| `lookup.go` | WordReference |
| `reader.go` | cheatsheets |
| `voice.go` | pronunciation |
| `data.go`, `data/` | the learning material, built into the program |

Run the tests with `go test`.
