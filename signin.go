package main

// The sign-in form on the boot screen. What is typed here goes to the engine
// and nowhere else.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/YU08142010/applemusic-tui/engine"
)

// signMsg is the engine asking for the next answer; nil sent back means a
// browser window instead.
type signMsg struct {
	prompt engine.SignInPrompt
	reply  chan []byte
}

type signForm struct {
	signMsg
	value []rune
}

// signMax is the longest answer taken.
const signMax = 256

// codeDigits is how long Apple's verification codes are.
const codeDigits = 6

// signField marks the line being typed on.
const signField = " ▸ "

var signLabels = map[string]string{
	engine.StepEmail:    "Apple Account email",
	engine.StepPassword: "Password",
	engine.StepCode:     "Verification code",
}

func listenAsk(ch chan signMsg) tea.Cmd {
	return func() tea.Msg { return <-ch }
}

func (m model) updateSignIn(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	f := *m.form
	switch msg.String() {
	case "ctrl+c":
		return m.quit()
	case "esc":
		f.reply <- nil
		return m.endSignIn(), nil
	case "enter":
		if len(f.value) == 0 || (f.prompt.Step == engine.StepCode && len(f.value) < codeDigits) {
			return m, nil
		}
		// encoded straight into bytes: a string could not be wiped
		answer := make([]byte, 0, len(f.value)*utf8.UTFMax)
		for _, r := range f.value {
			answer = utf8.AppendRune(answer, r)
		}
		f.reply <- answer
		return m.endSignIn(), nil
	case "backspace":
		if n := len(f.value); n > 0 {
			f.value[n-1] = 0
			f.value = f.value[:n-1]
		}
	case "ctrl+u":
		clear(f.value)
		f.value = f.value[:0]
	default:
		if msg.Type != tea.KeyRunes && msg.Type != tea.KeySpace {
			return m, nil
		}
		for _, r := range msg.Runes {
			if unicode.IsControl(r) || (f.prompt.Step == engine.StepCode && (r < '0' || r > '9')) {
				continue
			}
			if len(f.value) < cap(f.value) {
				f.value = append(f.value, r)
			}
		}
		clear(msg.Runes)
	}
	m.form = &f
	return m, nil
}

// endSignIn wipes what was typed and takes the form away.
func (m model) endSignIn() model {
	clear(m.form.value)
	m.form = nil
	return m
}

func (m model) signInLines() string {
	f := m.form
	faint := lipgloss.NewStyle().Foreground(fgFaint)
	shown := string(f.value)
	if f.prompt.Step == engine.StepPassword {
		shown = strings.Repeat("•", len(f.value))
	}
	const room = 44
	if over := width(shown) - room; over > 0 {
		shown = ansi.TruncateLeft(shown, over, "")
	}
	lines := []string{
		lipgloss.NewStyle().Foreground(fgDim).Render(signLabels[f.prompt.Step]),
		pad(lipgloss.NewStyle().Foreground(accentHi).Render(signField)+shown, width(signField)+room),
	}
	if said := f.prompt.Error; said != "" {
		lines = append(lines, lipgloss.NewStyle().Foreground(accent).Render(ansi.Truncate(said, max(1, m.w-4), "…")))
	}
	lines = append(lines, "", faint.Render("↵ next · esc browser window"))
	return lipgloss.JoinVertical(lipgloss.Center, lines...)
}

// signCursor is where the terminal's cursor goes while the form is typed in,
// for input methods. It is read off the screen as drawn.
func (m model) signCursor() (on bool, x, y int) {
	if m.form == nil || m.phase == phaseReady || m.tooSmall() {
		return false, 0, 0
	}
	lines := strings.Split(ansi.Strip(m.bootView()), "\n")
	y = slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, signField) })
	if y < 0 {
		return false, 0, 0
	}
	before, after, _ := strings.Cut(lines[y], signField)
	return true, width(before) + width(signField) + width(strings.TrimRight(after, " ")), y
}
