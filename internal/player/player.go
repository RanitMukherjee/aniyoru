package player

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"aniyoru/internal/reanime"
)

//go:embed skip.lua
var skipLua string

// EnsureSkipScript writes the bundled mpv Lua script into configDir.
func EnsureSkipScript(configDir string) (string, error) {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(configDir, "aniyoru_skip.lua")
	// Remove the old hyphenated filename from earlier builds.
	_ = os.Remove(filepath.Join(configDir, "reanime-skip.lua"))
	existing, err := os.ReadFile(path)
	if err != nil || string(existing) != skipLua {
		if err := os.WriteFile(path, []byte(skipLua), 0o644); err != nil {
			return "", err
		}
	}
	return path, nil
}

// SubtitleFile is a downloaded local subtitle track.
type SubtitleFile struct {
	Label string
	Path  string
}

var unsafeNameRE = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// pickSubtitle chooses the one track to load: the wanted language, otherwise
// English, otherwise the default track, otherwise the first. Among equal
// matches the site's default wins.
func pickSubtitle(subs []reanime.Subtitle, lang string) reanime.Subtitle {
	lang = strings.ToLower(strings.TrimSpace(lang))
	best, score := subs[0], -1
	for _, sub := range subs {
		label := strings.ToLower(sub.Label)
		n := 0
		if lang != "" && strings.HasPrefix(label, lang) {
			n += 4
		}
		if strings.HasPrefix(label, "english") {
			n += 2
		}
		if sub.Default {
			n++
		}
		if n > score {
			best, score = sub, n
		}
	}
	return best
}

// subtitleMaxAge is how long a downloaded subtitle is kept. Playing an episode
// rewrites its file, so this counts from the last time it was watched.
const subtitleMaxAge = 7 * 24 * time.Hour

// pruneSubtitles removes old .vtt files from dir. It is best effort: a file
// that cannot be removed is left for next time.
func pruneSubtitles(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ".vtt" {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > subtitleMaxAge {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// DownloadSubtitles fetches one subtitle track, in lang when available, to
// cacheDir and returns its local path.
func DownloadSubtitles(ctx context.Context, httpClient *http.Client, cacheDir, slug string, episode int, lang string, media *reanime.Media) ([]SubtitleFile, error) {
	if len(media.Subtitles) == 0 {
		return nil, nil
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 12 * time.Second}
	}
	dir := filepath.Join(cacheDir, "subs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	pruneSubtitles(dir, time.Now())
	sub := pickSubtitle(media.Subtitles, lang)
	origin := ""
	if u, err := url.Parse(media.Referer); err == nil && u.Scheme != "" && u.Host != "" {
		origin = u.Scheme + "://" + u.Host + "/"
	}
	fetch := func(referer string) ([]byte, int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, sub.URL, nil)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("User-Agent", reanime.UserAgent)
		req.Header.Set("Accept", "*/*")
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		return data, resp.StatusCode, err
	}

	data, status, err := fetch(media.Referer)
	// Subtitle CDNs often expect the player origin rather than the embed URL.
	if (err != nil || status < 200 || status >= 300) && origin != "" && origin != media.Referer {
		if data2, status2, err2 := fetch(origin); err2 == nil && status2 >= 200 && status2 < 300 {
			data, status, err = data2, status2, nil
		}
	}
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("subtitle %s: HTTP %d", sub.Label, status)
	}
	label := sub.Label
	if label == "" {
		label = "Subtitle"
	}
	safe := strings.Trim(unsafeNameRE.ReplaceAllString(label, "-"), "-")
	if safe == "" {
		safe = "sub"
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-ep%d-%s.vtt", slug, episode, safe))
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	return []SubtitleFile{{Label: label, Path: path}}, nil
}

// PlayOptions carries everything needed to build a player command.
type PlayOptions struct {
	Media      *reanime.Media
	Subtitles  []SubtitleFile
	SkipScript string
	AutoSkip   bool
	WatchURL   string
	Lang       string
	Server     string
	Binary     string
	Socket     string
	Start      float64
	Title      string
	UserAgent  string
	// ProgressFile, if set, is where the mpv script reports the position, for
	// players such as Syncplay that keep mpv's IPC socket to themselves.
	ProgressFile string
}

// SyncOptions configures the Syncplay wrapper command.
type SyncOptions struct {
	Path     string
	MPVPath  string
	Host     string
	Port     string
	Name     string
	Password string
	Room     string
}

func formatSec(v float64) string {
	return strconv.FormatFloat(v, 'f', 3, 64)
}

func scriptOpts(o PlayOptions) string {
	parts := make([]string, 0, 8)
	if o.AutoSkip && o.Media != nil {
		if s := o.Media.Skip.Intro; s != nil && s.End > s.Start {
			parts = append(parts, "aniyoru_skip-intro="+formatSec(s.Start)+"-"+formatSec(s.End))
		}
		if s := o.Media.Skip.Outro; s != nil && s.End > s.Start {
			parts = append(parts, "aniyoru_skip-outro="+formatSec(s.Start)+"-"+formatSec(s.End))
		}
	}
	if o.Binary != "" && o.WatchURL != "" {
		parts = append(parts,
			"aniyoru_skip-bin="+o.Binary,
			"aniyoru_skip-watch="+o.WatchURL,
			"aniyoru_skip-lang="+o.Lang,
			"aniyoru_skip-server="+o.Server,
		)
	}
	if o.ProgressFile != "" {
		parts = append(parts, "aniyoru_skip-progress="+o.ProgressFile)
	}
	return strings.Join(parts, ",")
}

// syncplayConfig turns off the shared playlist. With it on, whoever joins a room
// second is switched to the first person's stream link, which Syncplay refuses
// to open, and so gets no video.
const syncplayConfig = "[client_settings]\nsharedPlaylistEnabled = False\n"

// SyncplayDir prepares the folder to start Syncplay in. Syncplay reads the
// syncplay.ini there on top of the user's own settings, which stay untouched.
func SyncplayDir(configDir string) (string, error) {
	dir := filepath.Join(configDir, "syncplay")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(dir, "syncplay.ini"), []byte(syncplayConfig), 0o644)
}

// ReadProgress reads the position and duration the mpv script last reported.
func ReadProgress(path string) (pos, dur float64, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, false
	}
	if _, err := fmt.Sscanf(string(data), "%f %f", &pos, &dur); err != nil {
		return 0, 0, false
	}
	return pos, dur, pos > 0 && dur > 0
}

// commonMPVArgs are mpv flags shared by solo playback and Syncplay.
func commonMPVArgs(o PlayOptions) []string {
	args := []string{
		"--ytdl=no",
		"--force-window=yes",
		"--sub-auto=no",
	}
	ua := o.UserAgent
	if ua == "" {
		ua = reanime.UserAgent
	}
	args = append(args, "--user-agent="+ua)
	if o.Media != nil && o.Media.Referer != "" {
		args = append(args, "--referrer="+o.Media.Referer)
	}
	if o.SkipScript != "" {
		args = append(args, "--script="+o.SkipScript)
		if opts := scriptOpts(o); opts != "" {
			args = append(args, "--script-opts="+opts)
		}
	}
	title := o.Title
	if title == "" && o.Media != nil {
		title = o.Media.Server + " - " + o.Media.Lang
	}
	if title != "" {
		args = append(args, "--title="+title)
	}
	for _, sub := range o.Subtitles {
		args = append(args, "--sub-file="+sub.Path)
	}
	if len(o.Subtitles) > 0 {
		args = append(args, "--sid=1")
	}
	return args
}

// BuildMPVArgs builds a standalone mpv command line.
func BuildMPVArgs(o PlayOptions) []string {
	args := commonMPVArgs(o)
	if o.Socket != "" {
		args = append(args, "--input-ipc-server="+o.Socket)
	}
	if o.Start > 1 {
		args = append(args, "--start="+formatSec(o.Start))
	}
	if o.Media != nil {
		args = append(args, o.Media.URL)
	}
	return args
}

// BuildSyncplayArgs builds a Syncplay command line. Each peer resolves its own
// signed stream URL and Syncplay synchronises the mpv instances.
func BuildSyncplayArgs(o PlayOptions, sync SyncOptions) []string {
	args := []string{"--no-gui"}
	host := sync.Host
	if host == "" {
		host = "syncplay.pl"
	}
	if sync.Port != "" && !strings.Contains(host, ":") {
		host += ":" + sync.Port
	}
	args = append(args, "--host", host)
	if sync.Room != "" {
		args = append(args, "--room", sync.Room)
	}
	if sync.Name != "" {
		args = append(args, "--name", sync.Name)
	}
	if sync.Password != "" {
		args = append(args, "--password", sync.Password)
	}
	mpvPath := sync.MPVPath
	if mpvPath == "" {
		mpvPath = "mpv"
	}
	args = append(args, "--player-path", mpvPath)
	args = append(args, "--")
	if o.Media != nil {
		args = append(args, o.Media.URL)
	}
	// Syncplay loads its own mpv script with --script and lets ours replace it,
	// which breaks its control of the player. Appending keeps both.
	for _, arg := range commonMPVArgs(o) {
		if path, ok := strings.CutPrefix(arg, "--script="); ok {
			arg = "--scripts-append=" + path
		}
		args = append(args, arg)
	}
	return args
}

// NewIPCSocketPath returns a unique Unix socket path for mpv's JSON IPC.
func NewIPCSocketPath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("aniyoru-%d-%d.sock", os.Getpid(), time.Now().UnixNano()))
}

// TrackIPC polls mpv's JSON IPC socket for time-pos and duration.
func TrackIPC(ctx context.Context, socket string, interval time.Duration, cb func(pos, dur float64)) {
	if interval <= 0 {
		interval = time.Second
	}
	var conn net.Conn
	for {
		c, err := net.DialTimeout("unix", socket, 300*time.Millisecond)
		if err == nil {
			conn = c
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	defer conn.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-done:
		}
	}()

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if _, err := fmt.Fprintf(conn, "{\"command\":[\"get_property\",\"time-pos\"],\"request_id\":1}\n{\"command\":[\"get_property\",\"duration\"],\"request_id\":2}\n"); err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		var pos, dur float64
		got := 0
		for got < 2 {
			if !scanner.Scan() {
				return
			}
			var resp struct {
				RequestID int             `json:"request_id"`
				Data      json.RawMessage `json:"data"`
				Error     string          `json:"error"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
				continue
			}
			switch resp.RequestID {
			case 1:
				var v float64
				if json.Unmarshal(resp.Data, &v) == nil {
					pos = v
				}
				got++
			case 2:
				var v float64
				if json.Unmarshal(resp.Data, &v) == nil {
					dur = v
				}
				got++
			}
		}
		if pos > 0 {
			cb(pos, dur)
		}
	}
}

// ErrNoPlayer is returned when the requested player binary is missing.
var ErrNoPlayer = errors.New("player binary not found")
