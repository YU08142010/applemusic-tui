package main

import "strings"

// Other words for what the palette offers. A language is one table: part of an
// entry's name, and the words that find the entries holding it. They are only
// searched, never shown.
var paletteSynonyms = []map[string][]string{englishSynonyms}

var englishSynonyms = map[string][]string{
	"play / pause":         {"start", "stop", "resume", "halt", "begin"},
	"settings":             {"config", "configuration", "preferences", "options", "setting"},
	"check settings":       {"mistakes", "errors", "validate"},
	"about amtui":          {"version"},
	"copy link":            {"share", "url"},
	"open in browser":      {"web", "website", "share"},
	"save queue":           {"export"},
	"clear search history": {"recent searches"},
	"next song":            {"skip", "forward", "advance"},
	"previous song":        {"back", "rewind", "last song"},
	"restart song":         {"again", "replay", "beginning"},
	"seek forward":         {"fast forward", "jump ahead"},
	"seek back":            {"rewind"},
	"shuffle":              {"random", "mix"},
	"repeat":               {"loop"},
	"volume up":            {"louder"},
	"volume down":          {"quieter", "softer"},
	"mute":                 {"silence", "quiet", "sound off"},
	"favorite":             {"like", "love", "star"},
	"add to library":       {"save", "keep"},
	"add to playlist":      {"save"},
	"start station":        {"radio", "similar"},
	": info":               {"details", "about", "credits"},
	"search":               {"find", "look up"},
	"filter":               {"narrow", "find in list"},
	"clear":                {"empty", "remove all", "wipe"},
	"remove":               {"delete"},
	"move up":              {"reorder"},
	"move down":            {"reorder"},
	"play next":            {"queue", "enqueue"},
	"play last":            {"queue", "enqueue", "append"},
	"sleep timer":          {"bedtime", "alarm"},
	"layout":               {"panels", "arrange", "view"},
	"visualizer":           {"spectrum", "animation"},
	"equalizer":            {"eq", "bass", "treble", "sound"},
	"theme":                {"color", "colour", "skin", "appearance"},
	"karaoke":              {"instrumental", "vocals", "sing"},
	"lyrics timing":        {"offset", "sync", "delay"},
	"translation":          {"translate", "subtitles"},
	"video size":           {"fullscreen", "picture"},
	"output device":        {"speaker", "headphones", "audio"},
	"account":              {"profile", "user"},
	"sign out":             {"logout", "log out"},
	"reload":               {"refresh", "restart player", "fix"},
	"help":                 {"keys", "shortcuts", "manual"},
	"quit":                 {"exit", "leave", "bye"},
	"library tab":          {"collection", "my music"},
	"player tab":           {"now playing", "home"},
	"open / play":          {"select", "enter", "choose"},
	"back / close":         {"escape", "cancel", "return"},
	"focus":                {"switch panel", "tab"},
}

// synonymsOf are the other words for an entry, in every language.
func synonymsOf(name string) []string {
	name = strings.ToLower(name)
	var out []string
	for _, table := range paletteSynonyms {
		for part, words := range table {
			if strings.Contains(name, part) {
				out = append(out, words...)
			}
		}
	}
	return out
}
