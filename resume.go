package main

// The queue, song and position of the last run, kept so the next one can pick
// up there. Only ids and where in them.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type resumeState struct {
	IDs   []string `json:"ids"`
	Index int      `json:"index"`
	Pos   int      `json:"pos"` // seconds
}

// resumeEvery is how many seconds the position moves before it is written
// again: a killed player loses no more than this.
const resumeEvery = 5

func resumePath() string {
	d := configDir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, "resume")
}

func loadResume() (resumeState, bool) {
	var r resumeState
	b, err := os.ReadFile(resumePath())
	if err != nil || json.Unmarshal(b, &r) != nil || r.Index < 0 || r.Index >= len(r.IDs) {
		return resumeState{}, false
	}
	return r, true
}

// saveResume writes where the player is, when that has moved. An empty queue
// and stations leave the last one be.
func (m *model) saveResume() {
	q, i := m.st.Queue, m.st.QueuePos
	if !m.resume || m.st.Live || m.st.Station || i < 0 || i >= len(q) || resumePath() == "" {
		return
	}
	// a queue of songs is what can be loaded again
	if q[i].Kind == videoKind {
		return
	}
	r := resumeState{IDs: make([]string, 0, len(q)), Pos: int(m.st.Pos / time.Second)}
	for j, t := range q {
		if j == i {
			r.Index = len(r.IDs)
		}
		if t.Kind != videoKind {
			r.IDs = append(r.IDs, t.ID)
		}
	}
	if d := r.Pos - m.saved.Pos; r.Index == m.saved.Index && d > -resumeEvery && d < resumeEvery && slices.Equal(r.IDs, m.saved.IDs) {
		return
	}
	b, err := json.Marshal(r)
	if err != nil {
		return
	}
	// written aside and renamed, so that being killed leaves a whole file
	tmp := resumePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, resumePath()) == nil {
		m.saved = r
	}
}

func (m *model) dropResume() {
	m.saved = resumeState{}
	if m.resume && resumePath() != "" {
		_ = os.Remove(resumePath())
	}
}

// restoreCmd loads the last queue, once, when the player is first ready.
func (m *model) restoreCmd() tea.Cmd {
	if (!m.resume && !m.resumeOnce) || m.restored {
		return nil
	}
	m.restored = true
	r, ok := loadResume()
	if !ok {
		return nil
	}
	eng := m.eng
	return doCmd(func() error {
		return eng.ResumeQueue(r.IDs, r.Index, time.Duration(r.Pos)*time.Second)
	})
}
