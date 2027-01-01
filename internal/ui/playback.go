package ui

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/player"
	"aniyoru/internal/reanime"
	"aniyoru/internal/store"
)

func (m *Model) currentServers() []reanime.Server {
	return m.groups.For(m.lang)
}

func preferredServerIndex(servers []reanime.Server) int {
	if len(servers) == 0 {
		return 0
	}
	for _, want := range []string{"Vidstream-2", "Vidstream-1", "Hoshi", "HD"} {
		for i, s := range servers {
			if strings.EqualFold(s.Name, want) {
				return i
			}
		}
	}
	return 0
}

func findServerIndex(servers []reanime.Server, name string) int {
	for i, s := range servers {
		if strings.EqualFold(s.Name, name) {
			return i
		}
	}
	return -1
}

func (m *Model) selectedServer() (reanime.Server, bool) {
	servers := m.currentServers()
	if len(servers) == 0 || m.serverCursor < 0 || m.serverCursor >= len(servers) {
		return reanime.Server{}, false
	}
	return servers[m.serverCursor], true
}

func (m *Model) applyServerDefaults() {
	if m.lang == "" {
		if m.groups.Has("sub") {
			m.lang = "sub"
		} else if m.groups.Has("dub") {
			m.lang = "dub"
		}
	}
	servers := m.currentServers()
	if len(servers) == 0 {
		m.serverCursor = 0
		return
	}
	if idx := findServerIndex(servers, cmp.Or(m.prefServer, m.prefs.Server)); idx >= 0 {
		m.serverCursor = idx
	} else {
		m.serverCursor = preferredServerIndex(servers)
	}
}

func (m *Model) episodeIndex(number int) int {
	if m.anime == nil {
		return -1
	}
	for i, ep := range m.anime.Episodes {
		if ep.Number == number {
			return i
		}
	}
	return -1
}

// nextEpisode returns the episode after the currently playing one in series
// order.
func (m *Model) nextEpisode() (reanime.Episode, int, bool) {
	if m.anime == nil {
		return reanime.Episode{}, -1, false
	}
	for i, ep := range m.anime.Episodes {
		if ep.Number == m.episode.Number {
			if i+1 < len(m.anime.Episodes) {
				return m.anime.Episodes[i+1], i + 1, true
			}
			return reanime.Episode{}, -1, false
		}
	}
	return reanime.Episode{}, -1, false
}

// playbackCompleted reports whether a player session reached the end of the
// episode. The last saved position decides, and no duration means mpv was closed
// before the video loaded. On Windows solo mpv reports no progress, so a clean
// exit is treated as finished.
func playbackCompleted(mode string, entry store.Entry, hasEntry bool, autoSkip bool, outro *reanime.Segment) bool {
	if !hasEntry || entry.Duration <= 0 {
		return runtime.GOOS == "windows"
	}
	threshold := entry.Duration * 0.9
	if entry.Duration-20 > threshold {
		threshold = entry.Duration - 20
	}
	// Auto-skip can jump from the start of the outro straight to the end, so
	// the last IPC snapshot may be just before the outro even though playback
	// finished. Only use this shortcut when the outro reaches the episode end.
	if autoSkip && outro != nil && outro.End > outro.Start && outro.End >= entry.Duration-30 {
		t := outro.Start - 5
		if t < 0 {
			t = 0
		}
		if t < threshold {
			threshold = t
		}
	}
	return entry.Position >= threshold
}

// startAutoNextResolve continues with the server/language from the previous
// episode. If either is unavailable it stops on the next episode's server
// screen with an explanation instead of silently switching configuration.
func (m *Model) startAutoNextResolve() (tea.Model, tea.Cmd) {
	targetLang := m.autoNextLang
	targetServer := m.autoNextServer
	if idx := m.episodeIndex(m.episode.Number); idx >= 0 {
		m.episodes.Select(idx)
	}
	m.prefEpisode = 0
	m.prefLang = ""
	m.prefServer = ""
	if m.groups.Has("sub") {
		m.lang = "sub"
	} else if m.groups.Has("dub") {
		m.lang = "dub"
	} else {
		m.lang = "sub"
	}
	m.serverCursor = preferredServerIndex(m.currentServers())
	m.view = viewServers
	m.status = ""

	servers := m.groups.For(targetLang)
	srvIdx := -1
	if targetLang != "" && m.groups.Has(targetLang) {
		srvIdx = findServerIndex(servers, targetServer)
	}
	if srvIdx < 0 {
		m.autoNextResolving = false
		switch {
		case targetLang != "" && !m.groups.Has(targetLang):
			m.errMsg = fmt.Sprintf("Auto-next stopped: episode %d has no %s servers. Pick another option to continue.", m.episode.Number, targetLang)
		default:
			m.errMsg = fmt.Sprintf("Auto-next stopped: %s is not available for episode %d (%s). Pick another option to continue.", targetServer, m.episode.Number, targetLang)
		}
		return m, nil
	}

	m.lang = targetLang
	m.serverCursor = srvIdx
	m.resetFallback()
	m.errMsg = ""
	m.resolving = true
	m.autoNextResolving = true
	m.loading = true
	m.loadingText = fmt.Sprintf("Starting episode %d with %s (%s)...", m.episode.Number, servers[srvIdx].Name, m.lang)
	slug, animeTitle := "", ""
	if m.anime != nil {
		slug, animeTitle = m.anime.Slug, m.anime.Title
	}
	return m, resolveCmd(m.cfg, slug, animeTitle, m.episode, m.lang, servers[srvIdx].ID, servers[srvIdx].Name, m.autoSkip, m.together, m.room)
}

// launchPlayback starts mpv or Syncplay after a successful resolve.
func (m *Model) launchPlayback(msg resolvedMsg) tea.Cmd {
	if m.anime == nil || msg.media == nil {
		m.errMsg = "missing media or anime details"
		return nil
	}
	slug := m.anime.Slug
	ep := m.episode
	existing, hasExisting, _ := m.cfg.Store.Get(slug, ep.Number)

	start := 0.0
	if !msg.together && hasExisting && existing.Position > 10 {
		if existing.Duration == 0 || existing.Position < existing.Duration-15 {
			start = existing.Position
		}
	}
	duration := 0.0
	if hasExisting {
		duration = existing.Duration
	}
	entry := store.Entry{
		Slug:         slug,
		AnimeTitle:   m.anime.Title,
		Episode:      ep.Number,
		EpisodeTitle: ep.Title,
		Lang:         msg.lang,
		Server:       msg.server,
		Position:     start,
		Duration:     duration,
		UpdatedAt:    time.Now().Unix(),
	}
	title := fmt.Sprintf("%s — Episode %d", m.anime.Title, ep.Number)
	if ep.Title != "" {
		title += ": " + ep.Title
	}
	opts := player.PlayOptions{
		Media:      msg.media,
		Subtitles:  msg.subtitles,
		SkipScript: msg.skipScript,
		AutoSkip:   msg.autoSkip,
		WatchURL:   msg.watchURL,
		Lang:       msg.lang,
		Server:     msg.server,
		Binary:     m.cfg.BinaryPath,
		Title:      title,
		Start:      start,
	}
	m.playAutoSkip = msg.autoSkip
	m.playOutro = reanime.Segment{}
	m.playOutroSet = false
	if msg.autoSkip && msg.media.Skip.Outro != nil {
		m.playOutro = *msg.media.Skip.Outro
		m.playOutroSet = true
	}
	if msg.warn != "" {
		m.status = msg.warn
	}

	if msg.together {
		syncPath, err := exec.LookPath(m.cfg.SyncplayPath)
		if err != nil {
			m.errMsg = fmt.Sprintf("Syncplay not found (%s). Install Syncplay or turn off watch together.", m.cfg.SyncplayPath)
			return nil
		}
		mpvAbs, err := exec.LookPath(m.cfg.MPVPath)
		if err != nil {
			m.errMsg = fmt.Sprintf("mpv not found (%s).", m.cfg.MPVPath)
			return nil
		}
		if err := m.cfg.Store.SaveMeta(entry); err != nil {
			m.errMsg = "history: " + err.Error()
			return nil
		}
		opts.Socket = ""
		opts.Start = 0
		// Syncplay keeps mpv's IPC socket, so the mpv script reports progress.
		opts.ProgressFile = player.NewIPCSocketPath() + ".progress"
		m.progressFile, m.playEntry = opts.ProgressFile, entry
		syncOpts := player.SyncOptions{
			Path:     syncPath,
			MPVPath:  mpvAbs,
			Host:     m.cfg.SyncplayHost,
			Port:     m.cfg.SyncplayPort,
			Name:     m.cfg.SyncplayName,
			Password: m.cfg.SyncplayPassword,
			Room:     msg.room,
		}
		args := player.BuildSyncplayArgs(opts, syncOpts)
		cmd := exec.Command(syncPath, args...)
		if cmd.Dir, err = player.SyncplayDir(m.cfg.ConfigDir); err != nil {
			m.errMsg = "syncplay settings: " + err.Error()
			return nil
		}
		// With an open terminal Syncplay waits for typed commands and stays
		// running after mpv has quit. Empty input lets it exit.
		cmd.Stdin = strings.NewReader("")
		m.playMode = "syncplay"
		return tea.ExecProcess(cmd, func(err error) tea.Msg {
			return playbackDoneMsg{err: err, mode: "syncplay"}
		})
	}

	mpvPath, err := exec.LookPath(m.cfg.MPVPath)
	if err != nil {
		m.errMsg = fmt.Sprintf("mpv not found (%s). Install mpv first.", m.cfg.MPVPath)
		return nil
	}
	socket := player.NewIPCSocketPath()
	opts.Socket = socket
	opts.Start = start
	if err := m.cfg.Store.SaveProgress(entry); err != nil {
		m.errMsg = "history: " + err.Error()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.ipcCancel = cancel
	m.ipcSocket = socket
	m.playMode = "mpv"
	pollEntry := entry
	go player.TrackIPC(ctx, socket, time.Second, func(pos, dur float64) {
		e := pollEntry
		e.Position = pos
		e.Duration = dur
		e.UpdatedAt = time.Now().Unix()
		_ = m.cfg.Store.SaveProgress(e)
	})
	args := player.BuildMPVArgs(opts)
	cmd := exec.Command(mpvPath, args...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return playbackDoneMsg{err: err, mode: "mpv"}
	})
}

// takeProgress saves what the mpv script reported during a Syncplay session.
func (m *Model) takeProgress() {
	if m.progressFile == "" {
		return
	}
	pos, dur, ok := player.ReadProgress(m.progressFile)
	_ = os.Remove(m.progressFile)
	m.progressFile = ""
	if !ok || m.cfg.Store == nil {
		return
	}
	e := m.playEntry
	e.Position, e.Duration, e.UpdatedAt = pos, dur, time.Now().Unix()
	_ = m.cfg.Store.SaveProgress(e)
}
