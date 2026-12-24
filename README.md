# applemusic-tui — Apple Music in your terminal, on Linux

![Go 1.26](https://img.shields.io/badge/Go-1.26-555?style=flat-square&logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux-555?style=flat-square)
![License: MIT](https://img.shields.io/badge/license-MIT-555?style=flat-square)

> **amtui is Linux only.**

![amtui playing an album, turning karaoke on and switching layouts](docs/images/demo.gif)

![An artist page in amtui](docs/images/artist.png)

`amtui` is a terminal Apple Music player — a full TUI client with catalog
search, a live audio spectrum visualizer and synced lyrics, running on
**Linux**. It drives the official Apple Music web player inside a
hidden Google Chrome, so playback is the real thing. No DRM hacks: the browser plays
the audio legally, amtui just gives it a terminal face.

## Why amtui

Linux has no Apple Music desktop app, so amtui talks to Apple Music's **web**
player through MusicKit:

- **The full catalog, in the terminal.** Search songs, albums, playlists and
  artists straight from MusicKit — no desktop app in the loop.
- **A real spectrum visualizer.** Actual PCM of what amtui is playing through an
  FFT, not a decorative animation.
- **Synced lyrics** from Apple Music (LRCLIB as a fallback).
- **Sign in from the terminal.** Email, password and verification code go into
  Apple's own sign-in form; a browser window takes over when that form asks for
  anything else.

## Features

- **Full Apple Music catalog** — one search box for artists, songs, albums and
  playlists, and it finds a song by a line of its lyrics.
- **Library** — a second tab with your playlists, artists, albums and songs.
  Artists, albums and songs are sorted by name under A–Z, then a header for
  each writing system (Ελληνικά, Кириллица, العربية, 한글, かな, 漢字 and others),
  then `#`.
  It also has Apple's Made for You, and `f` filters the list
  shown by title or artist, as it does in an album or playlist opened from search
  or an artist's page.
- **Recently played, charts and radio** — also in the Library: the songs,
  albums and playlists you played lately, the charts, shown by their covers (the
  Daily Top 100, Global and by country, then the city charts), and Apple's live
  stations and your recent ones. A live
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
- **Music videos** — optional, played in a window of their own beside the
  terminal ([how](#music-videos)).
- **Artist pages** — an artist found by search has a page with a photo, a short
  biography, top songs, albums and singles. `MORE` pops up the whole biography.
- **Live search** — results appear while you type.
- **Resume** — the last queue, song and position come back, stopped, at the
  next start (`[playback] resume = false` to start empty).
- **Long names** — scroll in the transport bar, on the selected and playing
  rows and in the `info` panel; so do messages too long for the bar.
- **Explicit marks** — explicit songs and albums carry a boxed `E` (a Nerd Font
  glyph).
- **Queue** — says what it was made from, with what is playing, what you chose
  to play next and the rest kept apart. Jump to any track, append to it, or play
  a song, album or playlist next. Replacing the queue while songs are waiting to
  play next asks first, and so does clearing what is up next or the whole queue
  from the `:` list.
- **Albums and playlists** — opened with their cover, `Play` and `Shuffle` (marked while shuffle is on), and
  albums in track order, disc by disc.
- **Live visualizer** — what is actually playing: the PCM of amtui's own
  browser, without the sound of other applications, through a
  4096-sample Hann-window FFT into 32 bands (denser at low frequencies), 30 fps.
  PipeWire/PulseAudio monitor. Falls
  back to a clearly labeled simulated animation when live capture is
  unavailable. Sixteen looks, cycled with `v`: Winamp-style **bars**, a spinning
  **torus**, a wireframe **sphere**, waveforms, a spectrogram, VU meters, fire,
  a starfield and more; choose which ones and where to start.
- **Synced lyrics** — timestamped lines from Apple Music, with
  [LRCLIB](https://lrclib.net) as a fallback (no API keys), and Apple's
  translation under each line if you ask for one. Lines are lit word by word
  where Apple times the words. The timing can be shifted from the `:` list, for
  speakers that sound late.
- **Command palette** — `:` lists every action; type part of its name or another
  word for it. Your own commands and keys go in the config file.
- **Output device** — `:` → Output device moves amtui's own sound to another output (PipeWire).
  Other applications stay where they are, and the system remembers the choice;
  "Default" gives it up and follows the system's output again.
- **Player layout** — place and size the Player tab's panels in a config file,
  name several layouts and switch between them with `L`.
- **More panels** — the album, discography, credits, clock, big lyrics, what you
  have listened to and [others](#more-panels).
- **Player bar** — four rows with the cover, or two (`[ui] player_bar`).
- **Screensaver** — optional: the cover and lyrics over the whole screen when
  nothing is pressed.
- **Last.fm scrobbling** — optional, off until you set it up. Counts time
  actually listened, so seeking to the end does not scrobble a track.
- **MPRIS** — media keys, panel widgets, lock screens and `playerctl`
  drive it like any desktop player. Appears automatically when there is a
  session bus.
- **Themes** — built-in palettes picked in a config file, or the colors your system already uses, overridable per
  color there, plus an `auto` mode that pulls the accent from the artwork and
  separate themes for day and night.
- **Transport** — play/pause, next/prev, seek, system volume, shuffle, repeat, and a
  progress bar. What is on (karaoke, the equalizer's preset, the sleep timer and,
  if you want it, the audio quality) is shown together in the player bar.
- **10-band equalizer** — real Web Audio filters on the playback chain, `:` →
  Equalizer to pop it up over the screen. `P` lists the presets and your own mix; `Auto`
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
│  amtui (Go)  │ ◄────────────────► │ hidden Google Chrome      │
│  Bubble Tea  │                    │ music.apple.com, signed in│
└──────────────┘                    │ window.MusicKit (JS API)  │
                                    └───────────────────────────┘
```

One Go binary. It spawns a hidden Google Chrome with a persistent profile in
`~/.config/amtui/chrome` and talks to `window.MusicKit` in page context —
search, queue, play/pause, seek, now playing. No DOM scraping. Audio goes out
through the system mixer (the web player serves AAC 256; no lossless).

Chrome opens no debugging port. amtui and its browser talk over two pipes that
only they hold, so other users of the computer cannot connect to the signed-in
browser. A program running as you still can read what you can.

<a id="requirements"></a>

## Requirements

- An active **Apple Music subscription**
- **Go 1.26+** (to build from source)
- **Google Chrome**. To use Chromium, Brave, Edge or Vivaldi instead, set
  `require_chrome = false` under `[browser]`; without Widevine they play only
  previews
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
(the official `.deb` or the AUR).

`./install.sh --uninstall` removes `amtui` and the PATH lines the installer
added (give the same `--prefix` if you used one). `~/.config/amtui`, with your
settings and sign-in, is kept.

Prefer doing it by hand? `go build -o amtui .` works too.

Run the test suite with `make test`, or `make verify` for the full check.

`make dist` builds the amd64 and arm64 release archives.

## First run

1. Launch `amtui` (`./amtui` if you built it by hand).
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
| `g` | Switch between the Player and Library tabs |
| `Tab` | Switch focus: queue or Library → lyrics → layout panels → transport |
| `j` `k` / `↓` `↑` | Panels: move selection · Lyrics: move through the lines · Transport: system volume down / up |
| `Enter` | Queue: play the selected track · Library: open, or play the list from the selected song · Lyrics: jump to the line |
| `Esc` | Close what was opened from search · Library: back one level |
| `←` / `→` or `h` / `l` | Transport: seek −5 s / +5 s · Album or playlist: move between `Play` and `Shuffle` · Library: move between the menu and the list |
| `A` / `a` | Play the selected song, album or playlist next / last |
| `x` | Queue: remove the selected upcoming song |
| `Shift` + `↑` / `↓` | Queue: move the selected upcoming song |
| `m` | Menu for the selected song, else the playing one: album, artist, library, favorite, playlist, station, info, delete. Also on an album or playlist |
| `f` | Filter the Library list, album or playlist shown |
| `M` | Mute / unmute |
| `t` | Sleep timer |
| `s` | Toggle shuffle; songs chosen to play next stay next |
| `r` | Cycle repeat mode |
| `?` | Show every key |
| `v` | Cycle the visualizer |
| `K` | [Karaoke](#karaoke) on / off |
| `L` | Layouts: `↑` `↓` or `L` previews, a number or `Enter` keeps, `Esc` goes back |
| `:` | Every action by name: type to filter, `Enter` runs it. Other words and near spellings work, as do `volume 40`, `seek 1:30`, `sleep 20` (minutes; also `90s`, `1h`), `karaoke on`, `karaoke off`, `karaoke 60` (how much voice to take away, until amtui quits). `volume +10` or `seek -30` count from where things are. What fits the moment is listed first, with its key and state |
| `/` | Type in the search box at the top (or click it); results drop down over the player, `Esc` closes them |
| `q` / `Ctrl+C` | Quit: `q` asks first, `Ctrl+C` quits at once |

### Only in the `:` list

These have no key; type part of the name after `:`.

| Command | Action |
| --- | --- |
| Clear up next, Clear queue | Keep only the playing song, or empty the queue and stop; both ask first |
| Theme, Visualizer, Layout, Clock | Choose one by name; a theme or clock style chosen here lasts until amtui quits |
| Equalizer | `←` `→` band, `↑` `↓` gain, `P` presets, `b` off / on, `0` flat, `Esc` close |
| Output device | Where amtui's sound goes; volume keys follow it |
| Account, Sign out | Who is signed in |
| Reload player | Reload the web player if it wedges |
| Translation on / off | Hide or show the lyrics translation |
| Video size | With `[ui] video` |
| Lyrics timing: earlier / later / reset | Shift lyrics and beats in steps of 0.1 s (kept) |
| Settings | Edit `config.toml` in `$VISUAL` or `$EDITOR`; applied on return |
| Reload settings, Check settings | Apply `config.toml` again, or list its mistakes. `[browser]`, `[apple]`, `[playback] autoplay`, `[ui] video` and `[artwork] mosaic` need a restart |
| Restart amtui | Start again, with the queue, song and position |
| Copy link, Open in browser | The Apple Music page of the playing or selected item |
| Save queue as playlist | Asks for a name, then asks before adding it to your library |
| Shuffle library | Play all your songs, shuffled |
| Clear search history | Asks first |
| About amtui | Version and where the config file is |

### Your own keys

Every key above that does something can be changed in a `[keys]` section of the
config file: `action = "key"` or `action = ["key", "key"]`. What is not set keeps
its key, and `Esc`, `Enter`, the arrows and `Ctrl+C` cannot be given away. An
action of the `:` list above can be given a key too, for example
`reload = "R"`. The
help, the hints and the `:` list show your keys.
[`docs/config.example.toml`](docs/config.example.toml) lists every action.

### Your own commands

A `[commands]` section names one action, or several, for the `:` list, as in
`night = ["volume 20", "sleep 45"]`. See
[`docs/config.example.toml`](docs/config.example.toml).

### Mouse

Click a tab to switch to it, a queue row or a library song to play it, an entry
in the library to open it and its title to go back. On an artist's page, click a
song or an album to choose it and `‹ back` to close. Click `⏮`, `▶`/`⏸` and `⏭`
before the progress bar to change songs or pause, click the bar to seek, and scroll the wheel over a list to move the selection. A right click on
a row opens its `m` menu, a click on a timed lyric line jumps there, the wheel
over the volume changes it, and a click closes the help and account boxes.
Lyrics scrolled by hand go back to the playing line after a few seconds.

### Search

One list of results, each marked Artist, Song, Album or Playlist. While the box
is empty it lists what you chose before (kept in `~/.config/amtui/history`).

| Key | Action |
| --- | --- |
| typing | Edit the query; the results follow as you pause |
| `Enter` | In input: move to the results · In list: play the song, or open the album, playlist or artist on the right |
| `Ctrl+U` | Clear what is typed, here, in the list filter, the command palette and a new playlist's name |
| `↓` `↑` / `j` `k` | Move through results (`↓` from the input dives into the list) |
| `a` / `A` | Add to the end of the queue / play next |
| `m` | Menu for the chosen result |
| `Esc` | Close search |

In an opened album or playlist, `Enter` plays it from the selected song and
`Esc` closes it.

On an artist's page, `↑` `↓` / `j` `k` move through the top
songs, albums and singles.
`Enter` on a song plays the top songs from that one, `Enter` on an album opens
it (`Esc` comes back to the page), and `Esc` closes the page.

## Visualizer

It listens to amtui's own browser only, ahead of the system volume, so other
applications do not move it and neither does turning the volume down.

Press `v` to cycle the looks; the choice is remembered in
`~/.config/amtui/vizmode`. To begin every start with the same one, set
`visualizer_style` under `[ui.layout]`. To have `v` go through only some of them,
in an order of your own, name them:

```toml
[visualizer]
styles = ["bars", "mirror", "wave", "vu"]
```

| Mode | What it draws |
| --- | --- |
| `bars` | 32-band spectrum with peak-hold markers. The default. |
| `torus` | A spinning donut. Its tube thickness at each angle comes from the band that owns that slice of the ring, so the shape corrugates with the spectrum. |
| `sphere` | A wireframe globe of latitude rings and meridians, shaded by depth. Frequency maps to latitude symmetrically, so the bass swells its waist. |
| `mirror` | Bars growing up and down from the middle line, the low notes at the centre. |
| `wave` | The waveform as a thin braille line. |
| `wave_filled` | The waveform as a solid shape. |
| `spectrogram` | Time running right to left, low notes at the bottom, shaded `░▒▓█`. |
| `radial` | The spectrum as spokes around a ring. |
| `ellipse` | Rings one inside another, low notes inside, each bent by its part of the spectrum. |
| `lorenz` | A trail running along the butterfly-shaped Lorenz curve. |
| `particles` | Sparks thrown up from the bottom, higher where the band is loud. |
| `starfield` | Stars coming at you, faster when it is loud and streaked on a beat. |
| `waterfall` | Characters raining down, in longer runs where it is loud. |
| `fire` | Flames along the bottom, the bass in the middle. |
| `pulse` | Rings leaving the middle on the bass. |
| `vu` | A level meter each for the left and right channel. |

All of them hold still while nothing plays, apart from the slow turn of the
3D shapes.

The two 3D shapes answer the beat differently. The torus answers with motion: a
bass kick speeds its spin up. The sphere answers with size — it turns at about a
third of that pace and instead swells and contracts on the beat, so the pump is
what you watch rather than the rotation.

Both read the beat as how far the low end rises above its own running average,
not as how loud it is. The bands are normalized over a 63 dB window, so a kick
riding 6 dB above the sustained bass moves the absolute number by a tenth and
across a track the low end sits high and nearly flat — driving anything from it
leaves the shape sitting still.

Independent of the mode, the
panel borders pulse with the bass — `visualizer.pulse` turns that off.

Both 3D shapes are plain ASCII over the same 32 bands the bars use, so they cost
no extra audio work and follow the active theme's accent colors.

## Karaoke

`K` turns karaoke on, and it stays on for the following songs until you press it
again. A song with an instrumental version is swapped for it at the same
position, with a short gap; lyrics, favorites and listening history stay those
of the song, though Apple's own recently played records the instrumental. Other
songs have the singing voice taken out by a model that runs on this computer,
[Open-Unmix](https://github.com/sigsep/open-unmix-pytorch), so how much of the
voice is left differs from song to song. The player bar says which of the two is
in effect. Music videos are left as they are.

The first song that needs the model downloads it and
[onnxruntime-web](https://onnxruntime.ai), which runs it, about 70 MB in all,
and keeps about 51 MB in `~/.cache/amtui/vocal-cut` (under `$XDG_CACHE_HOME` if
that is set). Meanwhile the song plays as it is. While the voice is being cut
the sound comes about a second late, and it takes a little under half of one CPU core.

`[playback] vocal_cut` (`100`, `1`–`100`) sets how much of the voice is taken
away.

After `:`, `karaoke` (or `karaoke toggle`) switches it, `karaoke on` and
`karaoke off` set it, and `karaoke 60` sets the voice cut until amtui quits or
the settings are reloaded. All of them work in [`[commands]`](#your-own-commands),
and `[keys] karaoke` moves the key.

## Music videos

With `[ui] video = true`, music videos show up in search results, on artist
pages and as a Music Videos section of the Library. With `false` they are not
asked for, and those inside an album or playlist are passed over.

A video plays in a window that holds only the picture; the usual keys control
it. It is out of sight while songs play. On Hyprland it opens as a tile beside
the terminal amtui runs in, without taking the keyboard; `:` → Video size changes how much
of the screen it takes, and amtui has its room back when the video ends. The
tile takes no more than amtui can spare; where that is too little, the video
floats in the bottom right corner instead. A
terminal inside tmux or a similar server cannot be found, so the tile then
opens on the workspace in use. Elsewhere it is an ordinary window that amtui
asks to be shown or minimised, Video size makes it fullscreen, and it may appear for a
moment when amtui starts. Closing the window quits the player's browser.

Lyrics do not follow a video: their timing is made for the song, and a video
often adds or cuts parts. They are shown as plain text to scroll through.

With no display, as over SSH, amtui starts without music videos and says so.

The player then needs a browser with a window, so `[browser] headless` has no
effect. The equalizer does not apply to videos, and the queue that resume
brings back holds songs only.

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

`lyrics_translation` under `[ui]`, a language such as `"ja"` or `"en-US"`, puts
Apple's translation under each line, and `:` → Translation hides and shows it. Apple has
translations for some songs and languages only; the rest show the original
alone.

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
`tokyonight`, `rose-pine`, `everforest`, `kanagawa`, `dracula`, `system`,
`random` and `auto`. Pick one in `~/.config/amtui/config.toml` and
restart:

```toml
[theme]
name = "tokyonight"
```

`day` and `night` under `[theme]` name a theme for each, switched at
`day_starts` and `night_starts` while amtui runs. Set one or both; the one left
out uses `name`.

```toml
[theme]
day = "catppuccin"
night = "tokyonight"
```

`random` wears one of the built-in palettes, from `apple` to `dracula`, drawn
when amtui starts. Choosing it again after `:` draws another.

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
| `[playback] vocal_cut` | `100`, `1`–`100` | How much of the voice [karaoke](#karaoke) takes away |
| `[ui] screensaver` | `false`, `true` | Cover and lyrics over the whole screen when nothing is pressed |
| `[ui] screensaver_after` | `5`, `1`–`240` | Minutes before the screensaver |
| `[ui] lyrics_translation` | unset, or a language such as `ja` | Apple's translation under each lyric line, for the songs that have one |
| `[ui] video` | `false`, `true` | [Music videos](#music-videos) in search, artist pages and the Library, played in a window of their own |
| `[theme] day`, `night` | unset, a theme name | Themes switched by the clock; the unset one uses `name` |
| `[theme] day_starts`, `night_starts` | `07:00`, `19:00` | When each begins |
| `[ui] show_queue`, `show_lyrics` | `true`, `false` | Hide a panel; the rest takes its room |
| `[visualizer] enabled` | `true`, `false` | Hide the visualizer |
| `[visualizer] styles` | all of them, or a list | The looks `v` goes through, in that order |
| `[ui] queue_width` | `42`, `25`–`60` | Width of the left column, in percent |
| `[ui] border` | `rounded`, `square`, `double`, `none` | Shape of the borders |
| `[ui] time` | `total`, `remaining` | What stands after the progress bar |
| `[ui] clock_style` | `dots`, `ascii`, `text` | Figures of the clock panel; a small panel shows `text` |
| `[ui] show_hints` | `true`, `false` | Key hints at the bottom right |
| `[ui] short_hints` | `false`, `true` | Only `? keys` in place of the key hints in the player bar; messages still show |
| `[ui] audio_quality` | `false`, `true` | What is loaded, such as `256kbps AAC`, in the player bar; nothing where the player does not say, and for music videos |
| `[ui] smooth_progress` | `true`, `false` | The cell at the playhead fades in; `false` moves the progress bar a whole cell at a time |
| `[ui] player_bar` | `large`, `compact` | Four-row player bar with the cover (a real image on sixel terminals, half blocks elsewhere), or two rows with no cover (always two below 80×28) |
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
| `[ui.layout] columns` or `rows` | the standard layout | Where the Player tab's panels go, see below |
| `[ui.layout] visualizer_style` | the last one chosen | A look to begin every start with |

### Player layout

`[ui.layout]` places the Player tab's panels — `queue`, `lyrics`, `visualizer`
— and `space` for blanks, in columns (with `widths`) or in rows (with
`heights`):

```toml
[ui.layout]
columns = [["space"], ["visualizer 60", "lyrics 40"], ["space"], ["queue"]]
widths = [0, 40, 0, 30]
```

Numbers are percentages of the area between the tabs and the player bar; 0 or
no number is an equal share of the rest, and a panel not named is hidden. A
number after a name is its height in a column, or width in a row. `width=` with
`left`, `center` or `right` makes a panel narrower than its column
(`"visualizer 60 width=50 right"`); in rows it is `height=` with `top`,
`center` or `bottom`.

A list inside a group is split the other way, side by side in a column and
stacked in a row, to any depth. It takes its share like an entry without a
number, and the numbers inside it are percentages of that group, not of the
whole area:

```toml
[ui.layout]
columns = [["queue"], ["visualizer 60", ["lyrics", "space 25"]]]
widths = [30, 70]
```

It takes the place of `show_queue`, `show_lyrics`,
`queue_width` and `[visualizer] enabled`. An opened album or artist stands where
the lyrics and visualizer are. A terminal too small for the layout shows the
named panels the standard way.

`[equalizer.genres]` chooses the `Auto` preset for a genre. See
[`docs/config.example.toml`](docs/config.example.toml).

| Environment variable | Effect |
| --- | --- |
| `AMTUI_CONFIG_DIR` | Config directory (default `~/.config/amtui`). The sign-in stays in `~/.config/amtui/chrome` |
| `AMTUI_DEBUG` | Run the browser in a visible window |

### More panels

A layout can also name these. They are shown only there, and what they show is
read from Apple Music only while they are on the screen.

| Panel | Shows |
| --- | --- |
| `cover` | The playing song's cover |
| `info` | Album, release date, genre and composer of the song |
| `artist` | The artist's biography |
| `album` | The tracks of the playing album |
| `equalizer` | The equalizer |
| `clock` | The time and the sleep timer, in the `clock_style` look |
| `stats` | Today's listening and your days in a row |
| `big_title`, `big_lyric` | The title, or the current lyric line, in large letters |
| `favorites` | The library's favorite songs |
| `credits` | Who performed, wrote and produced the song |
| `editorial` | Apple's note about the album |
| `discography` | The artist's albums and singles by year |
| `key_tempo` | Apple's tempo and key of the song, with its beats lit in time |
| `recently_added` | What was last added to your library |
| `shuffle_pick` | One song of your library at random; `↑↓` picks another |
| `most_played` | The songs you have played most and the artists you have heard longest |
| `rediscover` | Songs you played more than once, not heard for 30 days |
| `heatmap` | A year of listening by day, like GitHub's contribution graph |
| `logo` | The name in the letters of the start screen |

`stats`, `heatmap`, `most_played` and `rediscover` use a
record that amtui keeps itself, in `~/.config/amtui/stats`. It is written only
while a layout has one of these panels, holds only what amtui played from then
on, stays on this computer and is deleted when you sign out.

`Tab` reaches `album`, `artist`, `equalizer`, `favorites`, `credits`, `editorial`,
`discography`, `recently_added`, `shuffle_pick`, `rediscover` and
`most_played`; `↑↓`, `Enter`, `m` and the mouse
work there. In the `equalizer` panel `←` `→` choose a band, `↑` `↓` change it,
and `P`, `b` and `0` work as in the popup. `Esc` goes back to the queue.

### Several layouts

`[ui.layout]` is the standard layout. Name more, written the same way, and `L`
lists them, showing each behind the list as you move; the last one kept comes
back at the next start.

```toml
[ui.layouts.work]
columns = [["queue"], ["album", "discography"], ["clock"]]

[ui.layouts.big]
rows = [["big_title"], ["big_lyric"]]
visualizer_style = "fire"
```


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

Karaoke's vocal cut uses [Open-Unmix](https://github.com/sigsep/open-unmix-pytorch)
(`umxhq` model) and [onnxruntime](https://github.com/microsoft/onnxruntime),
both MIT licensed: see [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
