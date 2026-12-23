# applemusic-tui — Apple Music in your terminal, on Linux

![Go 1.26](https://img.shields.io/badge/Go-1.26-555?style=flat-square&logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux-555?style=flat-square)
![License: MIT](https://img.shields.io/badge/license-MIT-555?style=flat-square)

> **amtui is Linux only.**

![amtui playing an album, choosing an equalizer preset](docs/images/demo.gif)

![An artist page in amtui](docs/images/artist.png)

`amtui` is a terminal Apple Music player — a full TUI client with catalog
search, a live audio spectrum visualizer and synced lyrics, running on
**Linux**. It drives the official Apple Music web player inside a
hidden Chromium, so playback is the real thing. No DRM hacks: the browser plays
the audio legally, amtui just gives it a terminal face.

## Why amtui

Linux has no Apple Music desktop app, so amtui talks to Apple Music's **web**
player through MusicKit:

- **The full catalog, in the terminal.** Search songs, albums, playlists and
  artists straight from MusicKit — no desktop app in the loop.
- **A real spectrum visualizer.** Actual PCM of what amtui is playing through an
  FFT, not a decorative animation.
- **Synced lyrics** from Apple Music (LRCLIB as a fallback), with the album cover rendered next to them.
- **Sign in from the terminal.** Email, password and verification code go into
  Apple's own sign-in form; a browser window takes over when that form asks for
  anything else.

## Features

- **Full Apple Music catalog** — one search box for artists, songs, albums and
  playlists, and it finds a song by a line of its lyrics.
- **Library** — a second tab with your playlists, artists, albums and songs.
  Artists, albums and songs are sorted by name under A–Z, `#` and 日本語 headers.
  It also has Apple's Made for You, and `f` filters the list
  shown by title or artist, as it does in an album or playlist opened from search
  or an artist's page.
- **Recently played, radio, charts and Replay** — also in the Library: the songs,
  albums and playlists you played lately, the year's most played (Replay), Apple's live stations and your recent ones, and the charts, shown by
  their covers: the top songs as one list, then playlists and albums. A live
  station shows its cover where the lyrics would be. A song can start a station
  of music like it.
- **Song menu** — `m` adds a song to your library or a playlist (a new one too),
  marks it as a favorite, shown with `★`, starts its station, goes to its
  album or artist, or shows its release date, genre and composer. It also
  removes songs from your own playlists, removes songs, albums and followed
  playlists from the library, and deletes your own playlists, asking first.
- **Sleep timer and notifications** — `t` pauses after 15 or 30 minutes or at
  the end of the song. Each new song is announced with `notify-send`, if you
  have it (`[ui] notify = false` to stop).
- **Artist pages** — an artist found by search has a page with a photo, a short
  biography, the latest release, top songs, albums, singles and similar
  artists. `MORE` pops up the whole biography.
- **Search suggestions** — offered under the box while you type.
- **Resume** — the last queue, song and position come back, stopped, at the
  next start (`[playback] resume = false` to start empty).
- **Long names** — scroll in the transport bar and on the selected and playing
  rows.
- **Explicit marks** — explicit songs and albums carry a boxed `E` (a Nerd Font
  glyph).
- **Queue** — says what it was made from, with what is playing, what you chose
  to play next and the rest kept apart. Jump to any track, append to it, or play
  a song, album or playlist next. Replacing the queue while songs are waiting to
  play next asks first.
- **Albums and playlists** — opened with their cover, `Play` and `Shuffle` (marked while shuffle is on), and
  albums in track order, disc by disc.
- **Live visualizer** — what is actually playing: the PCM of amtui's own
  browser, without the sound of other applications, through a
  4096-sample Hann-window FFT into 32 bands (denser at low frequencies), 30 fps.
  PipeWire/PulseAudio monitor. Falls
  back to a clearly labeled simulated animation when live capture is
  unavailable. Three looks, cycled with `v`: Winamp-style **bars**, a spinning
  **torus** whose tube corrugates with the spectrum, and a wireframe **sphere**
  that turns slowly and pumps with the bass.
- **Synced lyrics** — timestamped lines from Apple Music, with
  [LRCLIB](https://lrclib.net) as a fallback (no API keys) and the album cover
  beside them: a real image on sixel terminals, half blocks elsewhere.
- **Last.fm scrobbling** — optional, off until you set it up. Counts time
  actually listened, so seeking to the end does not scrobble a track.
- **MPRIS** — media keys, panel widgets, lock screens and `playerctl`
  drive it like any desktop player. Appears automatically when there is a
  session bus.
- **Themes** — built-in palettes picked in a config file, or the colors your system already uses, overridable per
  color there, plus an `auto` mode that pulls the accent from the artwork.
- **Transport** — play/pause, next/prev, seek, system volume, shuffle, repeat, and a
  progress bar.
- **10-band equalizer** — real Web Audio filters on the playback chain, `Q` to
  pop it up over the screen. `P` lists the presets and your own mix; `Auto`
  picks the preset for the genre of each song, `b`
  switches it off and on to compare, and a click or the wheel sets a band. The
  volume is pulled down as far as the boosts need, and everything is kept across
  runs.
- **Sign-in** — typed into amtui and passed to Apple's own form in the player's
  browser, or done by hand in a browser window. amtui keeps the password in
  memory only while signing in and writes it nowhere.

## How it works

Apple Music has no public streaming API, and grabbing the stream would mean
breaking DRM — off the table. Instead, the browser plays the music legally and
amtui remote-controls it:

```
┌──────────────┐   chromedp (CDP)   ┌───────────────────────────┐
│  amtui (Go)  │ ◄────────────────► │ hidden Chromium           │
│  Bubble Tea  │                    │ music.apple.com, signed in│
└──────────────┘                    │ window.MusicKit (JS API)  │
                                    └───────────────────────────┘
```

One Go binary. It spawns a hidden Chromium with a persistent profile in
`~/.config/amtui/chrome` and talks to `window.MusicKit` in page context —
search, queue, play/pause, seek, now playing. No DOM scraping. Audio goes out
through the system mixer (the web player serves AAC 256; no lossless).

<a id="requirements"></a>

## Requirements

- An active **Apple Music subscription**
- **Go 1.26+** (to build from source)
- **Chrome or Chromium** with Widevine — `google-chrome`, or Chromium with the
  Widevine plugin (e.g. `chromium-widevine` on the AUR)
- **Linux** with `pipewire-pulse` (or plain PulseAudio) for the live visualizer

> Designed for Arch and Ubuntu. With `headless = false` on Hyprland, the window is hidden
> into a special workspace (Wayland forbids offscreen positioning); other
> Wayland compositors may leave the window visible.

## Install

### From source

```sh
git clone https://github.com/YU08142010/applemusic-tui
cd applemusic-tui
./install.sh
```

The script builds from source and installs `amtui` into `~/.local/bin`, adding
it to PATH for zsh / bash / fish. `--prefix DIR` installs elsewhere, `--no-path` leaves your
shell config alone. If Chrome is missing, the installer offers to install it
(the official `.deb` or the AUR). `AMTUI_CHROME` counts as a browser too.

`./install.sh --uninstall` removes `amtui` and the PATH lines the installer
added (give the same `--prefix` if you used one). `~/.config/amtui`, with your
settings and sign-in, is kept.

Prefer doing it by hand? `go build -o amtui .` works too.

Run the test suite with `make test`, or `make verify` for the full check.

`make dist` builds the amd64 and arm64 release archives.

## First run

1. Launch `./amtui`.
2. Type your Apple Account email, password and verification code when asked.
   What you type passes through amtui into Apple's sign-in form, which runs in
   the player's browser. It is held in memory only and is not written to any
   file or log.
3. Done. The session persists in `~/.config/amtui/chrome`, so next launches go
   straight to the player.

To sign in only in a browser window, set this in the config:

```toml
[browser]
terminal_sign_in = false
```

The player's browser is told to save no passwords and remember no form fields,
and amtui turns core dumps off. Nothing you type goes anywhere but Apple's form.
Copies can still be in memory (and so in swap) until they are overwritten, and
what Apple's own page stores in the browser profile is up to Apple.

`Esc` at any step opens a **visible** browser window to sign in by hand instead,
so that nothing is typed into the terminal. The window also opens by itself on a
captcha, a passkey or anything else amtui does not know.


## Keys

### Player

| Key | Action |
| --- | --- |
| `Space` | Play / pause |
| `n` / `p` | Next track / start the song again, or the previous one in its first 3 seconds |
| `1` / `2` | Player tab / Library tab |
| `Tab` | Switch focus: panels → lyrics → transport |
| `h` / `l` | The same as `←` / `→` |
| `j` `k` / `↓` `↑` | Panels: move selection · Lyrics: move through the lines · Transport: system volume down / up |
| `Enter` | Queue: play the selected track · Library: open, or play the list from the selected song · Lyrics: jump to the line |
| `Esc` | Close what was opened from search · Library: back one level |
| `←` / `→` | Transport: seek −5 s / +5 s · Album or playlist: move between `Play` and `Shuffle` · Library: move between the menu and the list |
| `A` / `a` | Play the selected song, album or playlist next / last |
| `x` | Queue: remove the selected upcoming song |
| `Shift` + `↑` / `↓` | Queue: move the selected upcoming song |
| `m` | Menu for the selected song, else the playing one: album, artist, library, favorite, playlist, station, info, delete. Also on an album or playlist |
| `M` | Mute / unmute |
| `t` | Sleep timer |
| `u` | Account and sign out |
| `s` | Toggle shuffle; songs chosen to play next stay next |
| `r` | Cycle repeat mode |
| `?` | Show every key |
| `v` | Cycle visualizer: bars → torus → sphere |
| `R` | Reload the web player if it wedges |
| `/` | Type in the search box at the top (or click it); results drop down over the player, `Esc` closes them |
| `q` / `Ctrl+C` | Quit: `q` asks first, `Ctrl+C` quits at once |

### Mouse

Click a tab to switch to it, a queue row or a library song to play it, an entry
in the library to open it and its title to go back. On an artist's page, click a
song or an album to choose it and `‹ back` to close. Click the progress bar to
seek, and scroll the wheel over a list to move the selection. A right click on
a row opens its `m` menu, a click on a timed lyric line jumps there, the wheel
over the volume changes it, and a click closes the help and account boxes.
Lyrics scrolled by hand go back to the playing line after a few seconds.

### Search

One list of results, each marked Artist, Song, Album or Playlist. While the box
is empty it lists what you chose before (kept in `~/.config/amtui/history`).

| Key | Action |
| --- | --- |
| typing | Edit the query |
| `Enter` | In input: search · In list: play the song, or open the album, playlist or artist on the right |
| `↓` `↑` / `j` `k` | Move through results (`↓` from the input dives into the list) |
| `a` / `A` | Add to the end of the queue / play next |
| `m` | Menu for the chosen result |
| `Esc` | Close search |

In an opened album or playlist, `Enter` plays it from the selected song and
`Esc` closes it.

On an artist's page, `↑` `↓` / `j` `k` move through the latest release, top
songs, albums, singles and similar artists.
`Enter` on a song plays the top songs from that one, `Enter` on an album opens
it (`Esc` comes back to the page), and `Esc` closes the page.

## Visualizer

It listens to amtui's own browser only, ahead of the system volume, so other
applications do not move it and neither does turning the volume down.

Press `v` to cycle three shapes; the choice is remembered in
`~/.config/amtui/vizmode`.

| Mode | What it draws |
| --- | --- |
| `bars` | 32-band spectrum with peak-hold markers. The default. |
| `torus` | A spinning donut. Its tube thickness at each angle comes from the band that owns that slice of the ring, so the shape corrugates with the spectrum. |
| `sphere` | A wireframe globe of latitude rings and meridians, shaded by depth. Frequency maps to latitude symmetrically, so the bass swells its waist. |

The two 3D shapes answer the beat differently. The torus answers with motion: a
bass kick speeds its spin up. The sphere answers with size — it turns at about a
third of that pace and instead swells and contracts on the beat, so the pump is
what you watch rather than the rotation.

Both read the beat as how far the low end rises above its own running average,
not as how loud it is. The bands are normalized over a 63 dB window, so a kick
riding 6 dB above the sustained bass moves the absolute number by a tenth and
across a track the low end sits high and nearly flat — driving anything from it
leaves the shape sitting still.

The bars do neither; they are the spectrum itself. Independent of the mode, the
panel borders pulse with the bass — `visualizer.pulse` turns that off.

Both 3D shapes are plain ASCII over the same 32 bands the bars use, so they cost
no extra audio work and follow the active theme's accent colors.

## MPRIS

amtui publishes itself on D-Bus as `org.mpris.MediaPlayer2.amtui`, so the
desktop can drive it without the terminal being focused:

```sh
playerctl -p amtui play-pause
playerctl -p amtui metadata
```

Media keys, panel applets and lock screens pick it up on their own. Play,
pause, next, previous, seek and volume are wired; there is no track list and
nothing to raise, and both are declared as such. It appears whenever a session
bus is present and is silently skipped when there is not — a TTY or a
container.

## Last.fm

Scrobbling is opt-in. Create an API account at
[last.fm/api/account/create](https://www.last.fm/api/account/create), put the
key and secret under `[lastfm]` in `~/.config/amtui/config.toml`, then run:

```sh
amtui lastfm-auth
```

It prints a link to approve, and saves the session key to
`~/.config/amtui/lastfm` (mode 600) — the key never has to go in the config
file. Nothing is sent until all three parts are present.

Tracks scrobble after half their length or four minutes, whichever comes first,
and never below 30 seconds — Last.fm's own rules. The clock counts time actually
listened rather than the playback position, so dragging the progress bar to the
end does not count as a play.

## Album art

On a terminal with sixel support, such as foot, covers are drawn as real
images. Elsewhere they are half-block characters. To have that mosaic everywhere,
set `mosaic = true` under `[artwork]` in the config.

## Headless browser

The player's Chrome runs with no window at all. A window opens only when
signing in from the terminal is not possible. To use a normal window moved out of sight instead, set
`headless = false` under `[browser]` in the config.

## Lyrics

Lyrics come from Apple Music. Only when it has none is the artist and title sent
to [LRCLIB](https://lrclib.net).

## Country and language

The store used is your account's country. `country` under `[apple]` can choose
another one by its two letters, but Apple then plays only 90 second previews, so
leave it at `"auto"` unless you have a special reason.

Names of songs, artists and albums are shown in English. To use another
language, set it in `~/.config/amtui/config.toml` and restart:

```toml
[apple]
country = "auto"
language = "ja"
```

English is recommended, since lyrics from LRCLIB are found by English names more
often. Apple answers only in the languages the store offers.

## Autoplay

A playlist or album plays only its own tracks. To have Apple Music keep going
with recommended tracks once the queue runs out, add this to
`~/.config/amtui/config.toml` and restart:

```toml
[playback]
autoplay = true
```

## Themes

Themes: `apple` (default), `catppuccin`, `gruvbox`, `nord`, `mono`,
`tokyonight`, `rose-pine`, `everforest`, `kanagawa`, `dracula`, `system` and
`auto`. Pick one in `~/.config/amtui/config.toml` and
restart:

```toml
[theme]
name = "tokyonight"
```

`system` takes the colors in use when amtui starts: those of the Omarchy theme,
or, without Omarchy, the terminal's text, background and blue.

`auto` takes its accent from the dominant color of the current track's album
art. Only the accent changes — background and text stay neutral, so no cover can
make the interface unreadable.

A mistake in the file (an unknown theme or setting, or a value of the wrong
form) is listed in a box at start, with its line number.

To override individual colors, edit the same file. It also switches the peak
markers, the bass pulse and the album art on or off. amtui creates it on first start, as a copy of
[`docs/config.example.toml`](docs/config.example.toml).

## Configuration

`config.toml` in the config directory sets, among other things:

| Setting | Values (default first) | Effect |
| --- | --- | --- |
| `[ui] start_tab` | `player`, `library` | Tab shown at start |
| `[ui] show_queue`, `show_lyrics` | `true`, `false` | Hide a panel; the rest takes its room |
| `[visualizer] enabled` | `true`, `false` | Hide the visualizer |
| `[ui] queue_width` | `42`, `25`–`60` | Width of the left column, in percent |
| `[ui] border` | `rounded`, `square`, `double`, `none` | Shape of the borders |
| `[ui] time` | `total`, `remaining` | What stands after the progress bar |
| `[ui] show_hints` | `true`, `false` | Key hints at the bottom right |
| `[ui] library` | all sections, or a list | Library sections shown, in that order |
| `[ui] start_section` | a section name | Library section chosen at start |
| `[ui] scroll_titles` | `true`, `false` | Scroll long names, or cut them |
| `[ui] scroll_speed` | `normal`, `slow`, `fast` | How fast they scroll |
| `[ui] volume_step` | `5`, `1`–`50` | Volume change for `↑` and `↓` |
| `[ui] nerd_icons` | `true`, `false` | `false` marks explicit songs with a plain `E` |
| `[ui] mouse` | `true`, `false` | Mouse control |
| `[ui] confirm_quit` | `true`, `false` | Ask before `q` quits |
| `[ui] notify` | `true`, `false` | Notification for each new song |
| `[playback] seek_seconds` | `5` | How far the arrows seek |

`[equalizer.genres]` chooses the `Auto` preset for a genre. See
[`docs/config.example.toml`](docs/config.example.toml).

| Environment variable | Effect |
| --- | --- |
| `AMTUI_CHROME` | Path to the Chrome/Chromium binary (overrides auto-detection) |
| `AMTUI_CONFIG_DIR` | Config directory (default `~/.config/amtui`) |
| `AMTUI_DEBUG` | Run the browser visibly, with verbose logging |

## Development

Changes are made by talking them over with Claude Code in the main session. It
summarizes the instructions and hands the implementation to a fork or a
subagent, whichever it chooses, so the conversation can go on while the work is
done. The main session then does the final check of that work.

## License

[MIT](LICENSE)

## Credits

This project started as a fork of
[k1y0miiii/applemusic-tui](https://github.com/k1y0miiii/applemusic-tui) and is
now developed separately, for Linux only.
