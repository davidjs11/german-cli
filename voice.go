package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// speaker is implemented by screens with something to pronounce. An empty
// string means nothing can be read out right now.
type speaker interface{ speech() string }

// Voice reads German aloud with the best engine installed: Piper (a natural
// voice, see install-voice.sh), else espeak-ng or the system's spd-say.
type Voice struct {
	dir    string // where install-voice.sh puts Piper
	cache  string // generated audio
	last   string
	slow   bool
	busy   bool
	gen    int // identifies the latest request
	cancel context.CancelFunc
	active sync.WaitGroup
}

type spokenMsg struct {
	gen int
	err error
}

// speak reads text aloud; asking for the same text again alternates with slow speed.
func (v *Voice) speak(text string) tea.Cmd {
	v.slow = text == v.last && !v.slow
	v.last = text
	v.stop()
	ctx, cancel := context.WithCancel(context.Background())
	v.gen++
	v.cancel, v.busy = cancel, true
	gen, slow := v.gen, v.slow
	return func() tea.Msg {
		v.active.Add(1)
		defer v.active.Done()
		defer cancel()
		err := v.say(ctx, text, slow)
		if ctx.Err() != nil {
			err = nil // interrupted on purpose
		}
		return spokenMsg{gen, err}
	}
}

func (v *Voice) stop() {
	if v.cancel != nil {
		v.cancel()
	}
	v.busy = false
}

// close stops speaking and waits until temporary files are cleaned up.
func (v *Voice) close() {
	v.stop()
	v.active.Wait()
}

func (v *Voice) piper() (bin, model string) {
	bin = filepath.Join(v.dir, "venv", "bin", "piper")
	if _, err := os.Stat(bin); err != nil {
		return "", ""
	}
	models, _ := filepath.Glob(filepath.Join(v.dir, "*.onnx"))
	if len(models) == 0 {
		return "", ""
	}
	return bin, models[0]
}

func (v *Voice) say(ctx context.Context, text string, slow bool) error {
	if bin, model := v.piper(); bin != "" {
		wav, err := v.synthesize(ctx, bin, model, text, slow)
		if err != nil {
			return err
		}
		return play(ctx, wav)
	}
	if has("espeak-ng") {
		speed := "140"
		if slow {
			speed = "90"
		}
		return command(ctx, "espeak-ng", "-v", "de", "-s", speed, "--", text)
	}
	if has("spd-say") {
		rate := "-20"
		if slow {
			rate = "-70"
		}
		return command(ctx, "spd-say", "-l", "de", "-r", rate, "-w", "--", text)
	}
	return fmt.Errorf("no voice found, run ./install-voice.sh")
}

// synthesize returns an audio file for text, made only once.
func (v *Voice) synthesize(ctx context.Context, bin, model, text string, slow bool) (string, error) {
	scale := "1.1"
	if slow {
		scale = "1.8"
	}
	sum := sha256.Sum256([]byte(filepath.Base(model) + "\n" + scale + "\n" + text))
	wav := filepath.Join(v.cache, fmt.Sprintf("%x.wav", sum[:12]))
	if _, err := os.Stat(wav); err == nil {
		return wav, nil
	}
	if err := os.MkdirAll(v.cache, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(v.cache, "new-*.wav")
	if err != nil {
		return "", err
	}
	tmp.Close()
	defer os.Remove(tmp.Name()) // no effect once renamed
	if err := command(ctx, bin, "-m", model, "--length-scale", scale, "-f", tmp.Name(), "--", text); err != nil {
		return "", err
	}
	return wav, os.Rename(tmp.Name(), wav)
}

func play(ctx context.Context, wav string) error {
	for _, p := range [][]string{
		{"pw-play"}, {"paplay"}, {"aplay", "-q"}, {"afplay"},
		{"ffplay", "-nodisp", "-autoexit", "-loglevel", "error"},
	} {
		if has(p[0]) {
			return command(ctx, p[0], append(p[1:], wav)...)
		}
	}
	return fmt.Errorf("no audio player found (pw-play, paplay, aplay or ffplay)")
}

func has(program string) bool {
	_, err := exec.LookPath(program)
	return err == nil
}

func command(ctx context.Context, name string, args ...string) error {
	if err := exec.CommandContext(ctx, name, args...).Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(name), err)
	}
	return nil
}

var alternatives = regexp.MustCompile(`/\S+`)

// spoken picks one pronoun from "er/sie/es fährt" so it sounds natural.
func spoken(s string) string { return alternatives.ReplaceAllString(s, "") }
