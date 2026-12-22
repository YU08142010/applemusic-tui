# applemusic-tui — Apple Music in your terminal, on Linux

![Go 1.26](https://img.shields.io/badge/Go-1.26-555?style=flat-square&logo=go&logoColor=white)
![Platform](https://img.shields.io/badge/platform-Linux-555?style=flat-square)
![License: MIT](https://img.shields.io/badge/license-MIT-555?style=flat-square)

> **amtui is Linux only.**

`amtui` is a terminal Apple Music player — a full TUI client with catalog
search, a live audio spectrum visualizer and synced lyrics, running on
**Linux**. It drives the official Apple Music web player inside a
hidden Chromium, so playback is the real thing. No DRM hacks: the browser plays
the audio legally, amtui just gives it a terminal face.

## Why amtui

Linux has no Apple Music desktop app, so amtui talks to Apple Music's **web**
player through MusicKit:

- **The full catalog, in the terminal.** Search songs, albums and playlists
  straight from MusicKit — no desktop app in the loop.
- **A real spectrum visualizer.** Actual PCM of what amtui is playing through an
  FFT, not a decorative animation.
- **Synced lyrics** from Apple Music (LRCLIB as a fallback), with the album cover rendered next to them.
- **Your credentials stay out of the terminal.** You sign in inside a real
  browser window, so 2FA and captcha just work.

## Features

- **Full Apple Music catalog** — search songs, albums and playlists, plus your
  recently played, straight from MusicKit.
- **Queue** — jump to any track, append to queue, play next.
- **Recently played** — a cover grid under the queue: your last ten albums,
  playlists and singles as cover art, arrow keys to pick, `↵` to play. A
  playlist without artwork gets its initial on a coloured tile.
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
  swap the visualizer for it, presets cycled with `P`, gains persisted across
  runs.
- **Safe sign-in** — you log in inside a real browser window; your Apple ID
  credentials never touch the terminal.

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
(the official `.deb` or the AUR).

Prefer doing it by hand? `go build -o amtui .` works too.

Run the test suite with `make test`, or `make verify` for the full check.

`make dist` builds the amd64 and arm64 release archives.

## First run

1. Launch `./amtui` — a **visible** browser window opens on music.apple.com.
2. Sign in with your Apple ID. It is a normal browser, so 2FA and captcha
   just work.
3. Done — the window hides and the TUI takes over. The session persists in
   `~/.config/amtui/chrome`, so next launches go straight to the player.


## Keys

### Player

| Key | Action |
| --- | --- |
| `Space` | Play / pause |
| `n` / `p` | Next / previous track |
| `Tab` | Cycle focus: queue → recently played → transport |
| `j` `k` / `↓` `↑` | Queue: move selection · Recent: move a grid row · Transport: system volume down / up |
| `Enter` | Play the selected queue track or recently-played cover |
| `←` / `→` | Recent: previous / next cover · Transport: seek −5 s / +5 s |
| `s` | Toggle shuffle |
| `r` | Cycle repeat mode |
| `?` | Show every key |
| `v` | Cycle visualizer: bars → torus → sphere |
| `R` | Reload the web player if it wedges |
| `/` | Type in the search box at the top (or click it); results drop down over the player, `Esc` closes them |
| `q` / `Ctrl+C` | Quit: `q` asks first, `Ctrl+C` quits at once |

### Mouse

Click a queue row or a cover to play it, click the progress bar to seek, and
scroll the wheel over the queue or the cover grid to move the selection.

### Search

| Key | Action |
| --- | --- |
| typing | Edit the query |
| `Enter` | In input: search (empty query — your library) · In list: play selection |
| `Tab` | Next tab: RECENT / SONGS / ALBUMS / PLAYLISTS |
| `↓` `↑` / `j` `k` | Move through results (`↓` from the input dives into the list) |
| `a` / `A` | Add to the end of the queue / play next |
| `Esc` | Close search |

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

The player's Chrome runs with no window at all. A window still opens when you
have to sign in. To use a normal window moved out of sight instead, set
`headless = false` under `[browser]` in the config.

## Lyrics

Lyrics come from Apple Music. Only when it has none is the artist and title sent
to [LRCLIB](https://lrclib.net).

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

| Environment variable | Effect |
| --- | --- |
| `AMTUI_CHROME` | Path to the Chrome/Chromium binary (overrides auto-detection) |
| `AMTUI_CONFIG_DIR` | Config directory (default `~/.config/amtui`) |
| `AMTUI_DEBUG` | Run the browser visibly, with verbose logging |

## License

[MIT](LICENSE)

## Credits

This project started as a fork of
[k1y0miiii/applemusic-tui](https://github.com/k1y0miiii/applemusic-tui) and is
now developed separately, for Linux only.
