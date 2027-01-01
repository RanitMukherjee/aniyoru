# aniyoru

A terminal UI for browsing and watching anime from **reanime.com.ro**, with
resume, auto-next, intro/outro skipping and optional watch-together through
Syncplay. It plays in mpv and needs no Python or yt-dlp.

## Install

You need [mpv](https://mpv.io), plus [Syncplay](https://syncplay.pl) if you want
to watch together. Release binaries are built for Linux x86-64.

```bash
mkdir -p ~/.local/bin
curl -L -o ~/.local/bin/aniyoru \
  https://github.com/RanitMukherjee/aniyoru/releases/latest/download/aniyoru-linux-amd64
chmod +x ~/.local/bin/aniyoru
aniyoru
```

Make sure `~/.local/bin` is on your `PATH`.

To build from source instead (Go 1.27.5 or newer):

```bash
git clone https://github.com/RanitMukherjee/aniyoru.git
cd aniyoru
go build -o aniyoru .
```

## Updates

Release builds check GitHub on every launch, in the background. A newer version
is downloaded, verified against its SHA-256 checksum and installed, and is used
**the next time you start** aniyoru. If you quit mid-download, it tries again
on a later launch.

```bash
aniyoru update --check        # is there a newer release?
aniyoru update                # install it now
aniyoru --auto-update=false   # skip the startup check
```

The binary's folder must be writable by your user. Source builds do not
auto-update.

## Finding things and settings

- aniyoru opens on **Continue watching**: press `Enter` to go on where you left
  off, or just start typing to search.
- Search results update as you type.
- In terminals with Sixel support, such as foot, the Continue and search screens
  show posters.
- Downloaded subtitles are deleted after a week without being watched.
- Press `/` to filter the episode or history list. A number jumps to that
  episode.
- Sub or dub, server, auto-skip, auto-next and watch together are remembered
  between launches, as are `--name` and `--sub-lang` once passed. They are kept
  in `~/.config/aniyoru/settings.json`.

## Watch together

1. Both people run `aniyoru` and open the same anime and episode.
2. Pick the same language and server (Vidstream-1 and Vidstream-2 match).
3. Press `t`. One of you sends the room code shown (such as `quiet-otter-4821`)
   to the other, who presses `r` and types it. Press `u` to change your name.
4. Both press `Enter`.

The code is new each time aniyoru starts and stays the same across episodes
until you quit.

Syncplay's typed terminal commands are not available; chat from inside mpv.

Each person resolves their own stream and subtitles. The default Syncplay server
is the public `syncplay.pl:8999`; use `--syncplay-host`, `--syncplay-port` and
`--password` for a private one. Keep auto-next on for both, so that you move to
the next episode together.

## Auto-next and skipping

- The next episode starts with the same server, language, skip and
  watch-together settings. If they are not available, aniyoru stops on the
  server screen and says why.
- Quitting mpv mid-episode does not advance.
- If a server fails, the next one in the same language is tried.
- Intro and outro times come from the site's player, so some episodes and
  servers have none.
- If a stream link expires, press `Ctrl+R` inside mpv to refresh it.

## Options

```text
--mpv PATH                 mpv executable (default: mpv)
--syncplay PATH            Syncplay executable (default: syncplay)
--syncplay-host HOST       Syncplay server host (default: syncplay.pl)
--syncplay-port PORT       Syncplay server port (default: 8999)
--name NAME                Syncplay nickname (default: OS username)
--password PW              Syncplay server password
--room ROOM                Room name (default: a random code for this run)
--sub-lang NAME            Subtitle language (default: english)
--together                 Start with watch-together on
--auto-skip=true|false     Skip intro/outro (default: true)
--auto-next=true|false     Play the next episode (default: true)
--auto-update=true|false   Check for updates on startup (default: true)
--repo OWNER/NAME          Use another repository for updates
--version                  Print version
```

Scripting helpers:

```bash
aniyoru resolve --lang sub --server Vidstream-2 <watch-url>   # print stream URL
aniyoru play --dry-run <watch-url>                            # show mpv command
```

## Disclaimer

aniyoru is an unofficial client and is not affiliated with Re:ANIME or any
player or CDN it connects to. It hosts and distributes no video or subtitle
content; everything is served by third parties. You are responsible for how you
use it, including following the laws where you live and the terms of the sites
you access.

## License

MIT. See [LICENSE](LICENSE). The license covers this code only, not any content
accessed with it.
