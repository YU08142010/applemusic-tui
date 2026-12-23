package main

// The timing offset: "]" shows lyrics and beats earlier, "[" later, for
// speakers that sound late or times that are off. It is kept for next time.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	offsetStep = 100 * time.Millisecond
	maxOffset  = 5 * time.Second
)

// lyPos is the position the lyrics and the beats are shown at.
func (m model) lyPos() time.Duration { return m.st.Pos + m.lyOffset }

// offsetLabel is "offset -0.3s", "" for none.
func (m model) offsetLabel() string {
	if m.lyOffset == 0 {
		return ""
	}
	return fmt.Sprintf("offset %+.1fs", m.lyOffset.Seconds())
}

func (m model) setOffset(d time.Duration) model {
	m.lyOffset = max(-maxOffset, min(d, maxOffset))
	saveOffset(m.lyOffset)
	m.note, m.noteAt = m.offsetLabel(), m.t
	if m.lyOffset == 0 {
		m.note = "offset 0.0s"
	}
	return m
}

func offsetFile() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "offset")
}

func loadOffset() time.Duration {
	b, _ := os.ReadFile(offsetFile())
	ms, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0
	}
	return max(-maxOffset, min(time.Duration(ms)*time.Millisecond, maxOffset))
}

func saveOffset(d time.Duration) {
	if p := offsetFile(); p != "" {
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		_ = os.WriteFile(p, []byte(strconv.FormatInt(d.Milliseconds(), 10)+"\n"), 0o600)
	}
}
