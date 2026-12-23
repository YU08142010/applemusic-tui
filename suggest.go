package main

// What Apple offers to search for, under the box while it is typed in.

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	sugShown = 4                      // at most
	sugWait  = 250 * time.Millisecond // the pause in typing that asks for them
)

type (
	sugTickMsg struct{ q string }
	sugMsg     struct {
		q     string
		terms []string
	}
)

// typed follows a change of what is in the search box.
func (m model) typed() (model, tea.Cmd) {
	m.sSug, m.sSugDone = -1, ""
	q := m.sQuery
	if strings.TrimSpace(q) == "" {
		return m, nil
	}
	return m, tea.Tick(sugWait, func(time.Time) tea.Msg { return sugTickMsg{q} })
}

// wanted is whether suggestions for q are still to be asked for or shown.
func (m model) wanted(q string) bool {
	return m.searchOpen && q == m.sQuery && q != m.sSugDone
}

func (m model) askSuggestions(q string) tea.Cmd {
	if !m.wanted(q) || m.eng == nil {
		return nil
	}
	eng := m.eng
	return func() tea.Msg {
		terms, err := eng.Suggestions(q)
		if err != nil {
			return nil // they are a help, not worth a complaint
		}
		return sugMsg{q, terms}
	}
}

func (m model) gotSuggestions(msg sugMsg) model {
	if m.wanted(msg.q) {
		m.sSugs, m.sSugFor, m.sSug = msg.terms, msg.q, -1
	}
	return m
}

// suggestions are the ones on screen.
func (m model) suggestions() []string {
	if strings.TrimSpace(m.sQuery) == "" || m.sSugFor != m.sQuery || m.sSugDone == m.sQuery || m.sBusy {
		return nil
	}
	return m.sSugs[:min(sugShown, len(m.sSugs), max(0, m.h-14))]
}

// sugRows are the lines they take, the one below them included.
func (m model) sugRows() int {
	if n := len(m.suggestions()); n > 0 {
		return n + 1
	}
	return 0
}

// useSuggestion searches for one.
func (m model) useSuggestion(i int) (tea.Model, tea.Cmd) {
	m.sQuery, m.sInput, m.sSug = m.suggestions()[i], true, -1
	m.sSugDone, m.sBusy = m.sQuery, true
	cmd := m.searchCmd()
	return m, cmd
}
