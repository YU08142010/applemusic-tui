package main

// The keys, and the [keys] section of the config that changes them. The handlers
// go by each action's own key; what is pressed is turned into that first, so
// only the handlers of commands look here, never a box being typed in.

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// keyAction is one thing a key does. eq says it is a key of the equalizer, and
// overEQ that it goes on working there beside them. key is what the handlers
// know it by; an unbound one is not on the keyboard unless the config puts it
// there.
type keyAction struct {
	name, key  string
	eq, overEQ bool
	unbound    bool
}

// defaults are the keys an action has without the config.
func (a keyAction) defaults() []string {
	if a.unbound {
		return nil
	}
	return []string{a.key}
}

var keyActions = []keyAction{
	{name: "play_pause", key: " ", overEQ: true},
	{name: "next", key: "n", overEQ: true},
	{name: "previous", key: "p", overEQ: true},
	{name: "shuffle", key: "s", overEQ: true},
	{name: "repeat", key: "r"},
	{name: "mute", key: "M"},
	{name: "sleep_timer", key: "t"},
	{name: "tab_switch", key: "g"},
	{name: "focus", key: "tab"},
	{name: "up", key: "k", overEQ: true},
	{name: "down", key: "j", overEQ: true},
	{name: "search", key: "/"},
	{name: "filter", key: "f"},
	{name: "song_menu", key: "m"},
	{name: "play_next", key: "A"},
	{name: "play_last", key: "a"},
	{name: "remove", key: "x"},
	{name: "move_up", key: "shift+up"},
	{name: "move_down", key: "shift+down"},
	{name: "visualizer", key: "v"},
	{name: "next_layout", key: "L"},
	{name: "equalizer", key: "Q", overEQ: true, unbound: true},
	{name: "eq_presets", key: "P", eq: true},
	{name: "eq_bypass", key: "b", eq: true},
	{name: "eq_flat", key: "0", eq: true},
	{name: "lyrics_earlier", key: "]", unbound: true},
	{name: "lyrics_later", key: "[", unbound: true},
	{name: "translation", key: "T", unbound: true},
	{name: "karaoke", key: "K"},
	{name: "video_size", key: "V", unbound: true},
	{name: "commands", key: ":"},
	{name: "output", key: "O", unbound: true},
	{name: "account", key: "u", unbound: true},
	{name: "reload", key: "R", unbound: true},
	{name: "help", key: "?", overEQ: true},
	{name: "quit", key: "q", overEQ: true},
}

const keySection = "keys."

// keymap is what the config makes of the keys. A nil one is the defaults.
type keymap struct {
	bound    map[string][]string // action to its keys
	main, eq map[string]string   // pressed to an action's own key, "" for none
}

// reservedKeys always do what they do, so no one is locked out.
var reservedKeys = []string{"esc", "enter", "up", "down", "left", "right", "ctrl+c"}

var namedKeys = []string{"tab", "shift+tab", "shift+up", "shift+down", "shift+left", "shift+right",
	"home", "end", "pgup", "pgdown", "backspace", "delete", "insert",
	"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12"}

// keyNamed is a key as written in the config, the way the terminal names it.
func keyNamed(s string) (string, bool) {
	if s == "space" {
		return " ", true
	}
	if utf8.RuneCountInString(s) == 1 {
		r, _ := utf8.DecodeRuneInString(s)
		return s, unicode.IsPrint(r) && r != ' '
	}
	if slices.Contains(namedKeys, s) {
		return s, true
	}
	if c, ok := strings.CutPrefix(s, "ctrl+"); ok {
		// ctrl+i and ctrl+m are what Tab and Enter send
		return s, len(c) == 1 && c >= "a" && c <= "z" && c != "c" && c != "i" && c != "m"
	}
	if c, ok := strings.CutPrefix(s, "alt+"); ok {
		return s, utf8.RuneCountInString(c) == 1
	}
	return "", false
}

// keyList splits a value: one key, or an array of quoted keys, which may be
// commas and brackets themselves.
func keyList(value string) []string {
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return []string{value}
	}
	var out []string
	rest := value[1 : len(value)-1]
	for {
		rest = strings.TrimLeft(rest, " \t,")
		if rest == "" {
			return out
		}
		if q := rest[0]; q == '"' || q == '\'' {
			if i := strings.IndexByte(rest[1:], q); i >= 0 {
				out, rest = append(out, rest[1:i+1]), rest[i+2:]
				continue
			}
		}
		end := strings.IndexByte(rest, ',')
		if end < 0 {
			end = len(rest)
		}
		out, rest = append(out, strings.TrimSpace(rest[:end])), rest[end:]
	}
}

// resolveKeys is each action's keys, and what is wrong with the settings, by
// their name in the config. Two actions of one place cannot share a key: the
// one the config changed goes back to its default.
func resolveKeys(cfg map[string]string) (map[string][]string, map[string]string) {
	bound, problems := map[string][]string{}, map[string]string{}
	changed := map[string]bool{}
	for _, a := range keyActions {
		bound[a.name] = a.defaults()
		value, set := cfg[keySection+a.name]
		if !set {
			continue
		}
		var keys, unknown []string
		for _, s := range keyList(value) {
			if k, ok := keyNamed(s); ok && !slices.Contains(reservedKeys, k) {
				keys = append(keys, k)
			} else {
				unknown = append(unknown, s)
			}
		}
		if len(unknown) > 0 {
			problems[keySection+a.name] = "cannot use key \"" + strings.Join(unknown, " ") + "\""
			if len(keys) == 0 {
				problems[keySection+a.name] += ", " + fallback(a)
				continue
			}
			problems[keySection+a.name] += ", ignored"
		}
		bound[a.name], changed[a.name] = keys, true
	}
	for key := range cfg {
		if name, ok := strings.CutPrefix(key, keySection); ok {
			if _, known := bound[name]; !known {
				problems[key] = "unknown action, ignored"
			}
		}
	}
	together := func(a, b keyAction) bool {
		return (!a.eq && !b.eq) || ((a.eq || a.overEQ) && (b.eq || b.overEQ))
	}
	for clash := true; clash; {
		clash = false
		// from the last, so that of two changed the one listed first stays
		for i := len(keyActions) - 1; i >= 0 && !clash; i-- {
			a := keyActions[i]
			if !changed[a.name] {
				continue
			}
			for _, b := range keyActions {
				shared := slices.IndexFunc(bound[a.name], func(k string) bool { return slices.Contains(bound[b.name], k) })
				if a.name == b.name || shared < 0 || !together(a, b) {
					continue
				}
				problems[keySection+a.name] = keyShown(bound[a.name][shared]) + " is also " + b.name + ", " + fallback(a)
				bound[a.name], changed[a.name], clash = a.defaults(), false, true
				break
			}
		}
	}
	return bound, problems
}

// fallback says what an action is left with when its setting cannot be used.
func fallback(a keyAction) string {
	if a.unbound {
		return "leaving it without a key"
	}
	return "using " + keyShown(a.key)
}

func newKeymap(cfg map[string]string) *keymap {
	bound, _ := resolveKeys(cfg)
	k := &keymap{bound: bound, main: map[string]string{}, eq: map[string]string{}}
	table := func(t map[string]string, in func(keyAction) bool) {
		for _, a := range keyActions {
			if in(a) {
				for _, key := range bound[a.name] {
					t[key] = a.key
				}
			}
		}
		// a default given up does nothing
		for _, a := range keyActions {
			if _, taken := t[a.key]; in(a) && !taken {
				t[a.key] = ""
			}
		}
	}
	table(k.main, func(a keyAction) bool { return !a.eq })
	table(k.eq, func(a keyAction) bool { return a.eq })
	for _, a := range keyActions { // a shared key freed by the equalizer's stays
		if a.overEQ {
			for _, key := range bound[a.name] {
				if own, ok := k.eq[key]; ok && own == "" {
					delete(k.eq, key)
				}
			}
		}
	}
	return k
}

// of is the keys of an action.
func (k *keymap) of(action string) []string {
	if k != nil {
		return k.bound[action]
	}
	for _, a := range keyActions {
		if a.name == action {
			return a.defaults()
		}
	}
	return nil
}

// pressed is what a key means: an action's own key, "" for a key given up, or
// the key itself.
func (k *keymap) pressed(key string) string {
	if k != nil {
		if own, ok := k.main[key]; ok {
			return own
		}
	}
	return key
}

// inEQ is pressed, where the equalizer has the keys.
func (k *keymap) inEQ(key string) string {
	if k != nil {
		if own, ok := k.eq[key]; ok {
			return own
		}
	}
	return k.pressed(key)
}

func keyShown(key string) string {
	switch key {
	case " ":
		return "space"
	case "shift+up":
		return "Shift ↑"
	case "shift+down":
		return "Shift ↓"
	}
	return key
}

// show is the key that now does what own does by default, "" for none.
// Anything that is no action's key is shown as it is.
func (k *keymap) show(own string) string {
	for _, a := range keyActions {
		if a.key == own {
			if keys := k.of(a.name); len(keys) > 0 {
				return keyShown(keys[0])
			}
			return ""
		}
	}
	return keyShown(own)
}

// hint rewrites a line of hints, written with the default keys, to the keys in
// use. Each part is its keys and then what they do.
func (k *keymap) hint(line string) string {
	if k == nil || line == "" {
		return line
	}
	var out []string
	for _, part := range strings.Split(line, " · ") {
		lead := part[:len(part)-len(strings.TrimLeft(part, " "))]
		first, rest, spaced := strings.Cut(part[len(lead):], " ")
		keys := []string{first}
		if len(first) > 1 && strings.Contains(first, "/") {
			keys = strings.Split(first, "/")
		}
		var shown []string
		for _, key := range keys {
			if key == "space" {
				key = " "
			}
			if s := k.show(key); s != "" {
				shown = append(shown, s)
			}
		}
		if len(shown) == 0 {
			continue
		}
		part = lead + strings.Join(shown, "/")
		if spaced {
			part += " " + rest
		}
		out = append(out, part)
	}
	return strings.Join(out, " · ")
}

// helpKeys is the key column of a help line.
func (k *keymap) helpKeys(keys string) string {
	switch keys {
	case "Tab":
		if shown := k.show("tab"); shown != "tab" {
			return shown
		}
		return keys
	case "Shift ↑↓":
		up, down := k.show("shift+up"), k.show("shift+down")
		if up == "Shift ↑" && down == "Shift ↓" {
			return keys
		}
		return strings.TrimSpace(up + " " + down)
	}
	var out []string
	for _, key := range strings.Fields(keys) {
		if key == "space" {
			key = " "
		}
		if s := k.show(key); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}
