package main

// What can be typed after ":" besides an entry's name: a command with a value,
// and the names the config's [commands] gives to one or several of them.

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	commandSection = "commands."
	longestSleep   = 24 * time.Hour
)

var (
	clockTime = regexp.MustCompile(`^(?:(\d{1,2}):)?(\d{1,2}):([0-5]\d)$`)
	spanTime  = regexp.MustCompile(`^(?:(\d{1,5})h)?(?:(\d{1,5})m)?(?:(\d{1,6})s)?$`)
)

// timeValue reads 1:30, 1:02:03, 90s, 2m, 1h30m, or a bare number of unit.
func timeValue(s string, unit time.Duration) (time.Duration, bool) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "min", "m")
	if n, err := strconv.Atoi(s); err == nil {
		return time.Duration(n) * unit, n >= 0 && n <= 1_000_000
	}
	part := clockTime.FindStringSubmatch(s)
	if part == nil {
		part = spanTime.FindStringSubmatch(s)
	}
	if part == nil || s == "" {
		return 0, false
	}
	var d time.Duration
	for i, u := range []time.Duration{time.Hour, time.Minute, time.Second} {
		n, _ := strconv.Atoi(part[i+1])
		d += time.Duration(n) * u
	}
	return d, true
}

// valueCommand is a typed command with a value. ok says the text is one; a value
// that makes no sense gives an entry that only says what is taken.
func valueCommand(text string) (a paletteAction, valid, ok bool) {
	words := strings.Fields(strings.ToLower(text))
	if len(words) == 2 && words[0] == "karaoke" {
		if a, ok := karaokeSwitch(words[1]); ok {
			return a, true, true
		}
	}
	if len(words) < 2 || !strings.ContainsAny(words[1][:1], "0123456789+-.:") {
		return a, false, false
	}
	verb, arg := words[0], strings.Join(words[1:], " ")
	wrong := func(takes string) (paletteAction, bool, bool) {
		say := verb + " takes " + takes
		return paletteAction{name: say, run: func(m model) (tea.Model, tea.Cmd) {
			m.note, m.noteAt = say, m.t
			return m, nil
		}}, false, true
	}
	// a sign makes a volume or a time count from where things are
	sign, amount := "", arg
	if arg[0] == '+' || arg[0] == '-' {
		sign, amount = arg[:1], strings.TrimSpace(arg[1:])
	}
	// a second sign is a slip, not a value
	signedTwice := sign != "" && (strings.HasPrefix(amount, "+") || strings.HasPrefix(amount, "-"))
	switch verb {
	case "volume", "vol":
		n, err := strconv.Atoi(strings.TrimSuffix(amount, "%"))
		if err != nil || n < 0 || n > 100 || signedTwice {
			return wrong("0 to 100, or +10 and -10")
		}
		if sign != "" {
			by := n
			if sign == "-" {
				by = -n
			}
			return paletteAction{name: "Volume " + sign + strconv.Itoa(n) + "%", run: func(m model) (tea.Model, tea.Cmd) {
				return m.changeVolume(by)
			}}, true, true
		}
		return paletteAction{name: fmt.Sprintf("Volume %d%%", n), run: func(m model) (tea.Model, tea.Cmd) {
			return m.setVolume(n)
		}}, true, true
	case "seek":
		value, good := timeValue(amount, time.Second)
		if !good || signedTwice {
			return wrong("a time like 1:30, 90s or +30")
		}
		name := "Seek to " + fmtTime(value)
		if sign != "" {
			name = "Seek " + sign + fmtTime(value)
		}
		return paletteAction{name: name, run: func(m model) (tea.Model, tea.Cmd) {
			to := value
			switch sign {
			case "+":
				to = min(m.st.Pos+value, m.st.Dur)
			case "-":
				to = max(m.st.Pos-value, 0)
			}
			if m.st.Now.ID == "" || m.st.Live || to > m.st.Dur {
				m.note, m.noteAt = "seek takes a time within the song", m.t
				return m, nil
			}
			return m.seek(to)
		}}, true, true
	case "karaoke":
		n, err := strconv.Atoi(strings.TrimSuffix(arg, "%"))
		if err != nil || sign != "" || n < 1 || n > 100 {
			return wrong("on, off, toggle or 1 to 100")
		}
		return paletteAction{name: fmt.Sprintf("Karaoke: voice cut %d%%", n), run: func(m model) (tea.Model, tea.Cmd) {
			return m.setVocalCut(n)
		}}, true, true
	case "sleep":
		after, good := timeValue(arg, time.Minute)
		if !good || sign != "" || after <= 0 || after > longestSleep {
			return wrong("20, 90s or 1h, up to 24h")
		}
		return paletteAction{name: "Sleep in " + after.String(), run: func(m model) (tea.Model, tea.Cmd) {
			m.setSleep(0)
			m.sleepAt = timeNow().Add(after)
			m.note, m.noteAt = "sleep in "+after.String(), m.t
			return m, nil
		}}, true, true
	}
	return a, false, false
}

// commandPatterns are the names of the palette's entries. What a part of a name
// can be is checked against what the config and amtui have.
var commandNames = []string{
	"play / pause", "next song", "previous song", "restart song", "seek forward", "seek back",
	"shuffle", "repeat", "volume up", "volume down", "mute / unmute", "song menu",
	"selected: play next", "selected: play last",
	"queue: remove selected song", "queue: move selected song up", "queue: move selected song down",
	"open / play selected", "selection: up", "selection: down", "focus: next panel", "back / close",
	"play this list", "shuffle this list", "filter this list",
	"lyrics: line up", "lyrics: line down", "lyrics: jump to line",
	"search", "player tab", "library tab", "clear up next", "clear queue",
	"sleep timer…", "layouts…", "next layout", "next visualizer",
	"equalizer", "equalizer: presets…", "equalizer: on / off", "equalizer: flat",
	"output device", "lyrics timing: earlier", "lyrics timing: later", "lyrics timing: reset",
	"translation on / off", "karaoke", "video size", "screensaver: start now", "account", "sign out…",
	"reload player", "help", "quit",
	"settings", "reload settings", "check settings", "restart amtui", "about amtui",
	"shuffle library", "save queue as playlist", "clear search history",
}

var songRows = []string{"go to album", "go to artist", "favorite", "unfavorite", "add to library", "add to playlist…",
	"start station", "copy link", "open in browser", "info", "remove from library…", "remove from playlist…", "delete playlist…"}

// knownCommand is whether an entry can have that name, whatever is on screen.
func knownCommand(cfg map[string]string, name string) bool {
	name = strings.ToLower(name)
	if slices.Contains(commandNames, name) {
		return true
	}
	head, rest, ok := strings.Cut(name, ": ")
	if !ok {
		return false
	}
	among := func(names ...string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.ToLower(n) == rest })
	}
	switch head {
	case "playing song", "selected":
		return among(songRows...)
	case "library":
		return among(sectionNames[:]...)
	case "sleep timer":
		for _, c := range sleepChoices {
			if among(c.label) {
				return true
			}
		}
	case "layout":
		return among(append(sectionList(cfg[keyLayoutNames]), standardLayout)...)
	case "visualizer":
		return among(vizNames()...)
	case "equalizer":
		for _, p := range (model{cfg: cfg}).eqChoices() {
			if among(p.name) {
				return true
			}
		}
		for i := range eqFreqs {
			if among(eqBandName(i)+" up", eqBandName(i)+" down") {
				return true
			}
		}
	case "clock":
		return among(clockDots, clockASCII, clockText)
	case "theme":
		for _, t := range themes {
			if among(t.name) {
				return true
			}
		}
		return rest == "system"
	}
	return false
}

func eqBandName(i int) string {
	if hz := eqFreqs[i]; hz >= 1000 {
		return fmt.Sprintf("%d kHz", hz/1000)
	}
	return fmt.Sprintf("%d Hz", eqFreqs[i])
}

// keyCommand is the action of [keys] by that name.
func keyCommand(name string) (keyAction, bool) {
	for _, a := range keyActions {
		if a.name != "commands" && strings.EqualFold(a.name, name) {
			return a, true
		}
	}
	return keyAction{}, false
}

// resolveCommands is what each name of [commands] comes to, step by step, and
// what is wrong with those that come to nothing.
func resolveCommands(cfg map[string]string) (map[string][]string, map[string]string) {
	defined := map[string]string{} // lower case to the name as written
	for key := range cfg {
		if name, ok := strings.CutPrefix(key, commandSection); ok {
			defined[strings.ToLower(name)] = name
		}
	}
	steps, problems := map[string][]string{}, map[string]string{}
	var expand func(name string, seen []string) ([]string, string)
	expand = func(name string, seen []string) ([]string, string) {
		var out []string
		for _, step := range keyList(cfg[commandSection+name]) {
			step = strings.TrimSpace(step)
			if other, ok := defined[strings.ToLower(step)]; ok {
				if other == name || slices.Contains(seen, other) {
					return nil, strconv.Quote(step) + " goes round in a circle"
				}
				more, problem := expand(other, append(seen, name))
				if problem != "" {
					return nil, problem
				}
				out = append(out, more...)
				continue
			}
			if _, valid, ok := valueCommand(step); ok {
				if !valid {
					return nil, "unusable value in " + strconv.Quote(step)
				}
			} else if _, ok := keyCommand(step); !ok && !knownCommand(cfg, step) {
				return nil, "unknown action " + strconv.Quote(step)
			}
			// a list that grows without end is a mistake too
			if out = append(out, step); len(out) > 50 {
				return nil, "too many steps"
			}
		}
		if len(out) == 0 {
			return nil, "nothing to do"
		}
		return out, ""
	}
	for _, name := range defined {
		if out, problem := expand(name, nil); problem != "" {
			problems[commandSection+name] = problem + ", ignored"
		} else {
			steps[name] = out
		}
	}
	return steps, problems
}

// aliases are the config's own entries of the palette.
func (m model) aliases() []paletteAction {
	steps, _ := resolveCommands(m.cfg)
	var out []paletteAction
	for _, name := range slices.Sorted(maps.Keys(steps)) {
		list := steps[name]
		out = append(out, paletteAction{name: name, state: strings.Join(list, ", "), alias: true,
			run: func(m model) (tea.Model, tea.Cmd) { return m.runSteps(list) }})
	}
	return out
}

// asking is whether something is up that the next step must not run past.
func (m model) asking() bool {
	return m.confirm != nil || m.doomed != nil || m.menu != nil || m.quitOpen || m.acctOpen || m.aboutOpen ||
		m.eqPick != nil || m.outputs != nil || m.layoutPick != nil || m.searchOpen || m.helpOpen || m.eqOpen
}

// step is the entry one step of an alias means, as things stand now.
func (m model) step(text string) (paletteAction, bool) {
	if a, valid, ok := valueCommand(text); ok {
		return a, valid
	}
	all := m.paletteActions()
	find := func(match func(paletteAction) bool) (paletteAction, bool) {
		if i := slices.IndexFunc(all, func(a paletteAction) bool { return !a.alias && match(a) }); i >= 0 {
			return all[i], true
		}
		return paletteAction{}, false
	}
	if k, ok := keyCommand(text); ok {
		if a, ok := find(func(a paletteAction) bool { return a.key == k.key }); ok {
			return a, true
		}
		return paletteAction{}, false
	}
	return find(func(a paletteAction) bool { return strings.EqualFold(a.name, text) })
}

func (m model) runSteps(steps []string) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	for i, text := range steps {
		a, ok := m.step(text)
		if !ok {
			m.note, m.noteAt = "not now: "+text, m.t
			break
		}
		next, cmd := a.run(m)
		m = next.(model)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		if !m.asking() {
			continue
		}
		if rest := steps[i+1:]; len(rest) > 0 {
			if m.confirm != nil {
				m = m.afterConfirm(rest)
			} else {
				m.note, m.noteAt = "not run: "+strings.Join(rest, ", "), m.t
			}
		}
		break
	}
	return m, tea.Sequence(cmds...)
}

// afterConfirm has the rest of an alias run once the question asked is answered
// yes; any other answer drops it.
func (m model) afterConfirm(rest []string) model {
	q := *m.confirm
	do := q.do
	q.do = func(m model) (tea.Model, tea.Cmd) {
		next, first := do(m)
		after, then := next.(model).runSteps(rest)
		return after, tea.Sequence(first, then)
	}
	m.confirm = &q
	return m
}
