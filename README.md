# german

A small, colourful full-screen German trainer for the terminal.

It has short daily lessons (A1), vocabulary with spaced repetition, vocabulary
and grammar tests, generated drills, cheatsheets and pronunciation.

## Getting started

You need Go 1.26 or newer and a terminal of at least 80 × 18.

    go build && ./german        # or: go install

Move with the arrow keys, enter to open, esc to go back. The bottom line always
shows the keys that work. You can also jump straight in:

    german lesson [number]  today's lesson, or any other
    german words [topic]    a word session
    german test [de-en|en-de|both] [topic]
                            a vocabulary test
    german test grammar [topic]
                            a grammar test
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

Press `w` anywhere (`ctrl+l` while typing) to look up any word on
WordReference. The result opens in your browser.

**Learn & review** uses spaced repetition: each time you remember a word it comes back
later (1, 3, 7, 16, 35 days); if you miss it, it comes back tomorrow. Young words
are asked German → English, older ones English → German. Each session adds five
new words. Nouns are always shown with their article, coloured by gender.

**Vocabulary tests** are free translation, German → English, English → German or both, 15
words at a time from any topic. Each answer is corrected at once. Words you miss come up more often, and three right
answers in a row count as mastered, tracked separately for each direction. They do
not affect the review schedule.

**Grammar tests** ask 15 textbook-style questions, on everything or on one topic: fill the
gap, choose, put in order, correct the mistake, change the sentence, translate. As in a
real test there are no corrections until the end; then you see your score by topic, every
mistake explained and what to repeat. New questions and those you missed come first.

**Drills** are generated from the word and verb lists, ten questions at a time.
Mistakes show the rule and are asked again at the end.

A good routine is ten minutes a day: a lesson, then a word session.

**Messages**: opening the app shows a song, a joke or a tip. Press `n` for another
one, or carry on with any other key.

**Tutor**: every answer you give is kept. After 30 of them you can ask for a review:
Claude looks at your scores and mistakes, tells you what to work on and writes a lesson
for you. If an exercise in it is wrong, press `x` after answering to remove it. This
needs [Claude Code](https://claude.com/claude-code), logged in. A summary of your
results is sent to Anthropic, and only when you ask. Everything else works offline.

## Listening

Press `p` (`ctrl+p` while typing) to hear the German on the screen, and again to
hear it slower. This uses espeak-ng or spd-say if present. For a natural voice, run
`./install-voice.sh` once: it installs Piper and a German voice, about 270 MB, which
work offline.

## Adding material

The tutor's instructions are in `data/tutor.txt`.

Lessons are text files in `data/lessons/`; the format is described in the README
there.

The grammar test is in `data/grammar.txt`.

For the rest, edit `data/words.txt`, `data/verbs.txt`, `data/examples.txt`,
`data/messages.txt` or add a file to `data/sheets/`. Rebuild afterwards. The formats are described at the top of the files. `go test` catches
duplicates and ambiguous translations.

Your progress lives in `~/.local/share/german/`, outside the repository:
`progress.json`, `history.jsonl` (every answer) and `tutor.json` (reviews).

## Code

| Files | |
|---|---|
| `app.go`, `home.go`, `style.go` | window, main menu, colours and panels |
| `lessons.go`, `practice.go`, `grammar.go`, `drills.go` | what gets asked |
| `session.go`, `answer.go` | asking questions and checking answers |
| `progress.go` | saved progress and the review schedule |
| `greeting.go` | the message shown when the app opens |
| `vocab.go`, `verbs.go` | word list, word pages, conjugation |
| `lookup.go` | WordReference |
| `history.go`, `tutor.go` | every answer, and the reviews based on them |
| `reader.go` | cheatsheets |
| `voice.go` | pronunciation |
| `data.go`, `data/` | the learning material, built into the program |

Run the tests with `go test`.
