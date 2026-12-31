package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"aniyoru/internal/player"
	"aniyoru/internal/reanime"
	"aniyoru/internal/store"
)

type viewState int

const (
	viewSearch viewState = iota
	viewAnime
	viewServers
)

// Config holds runtime dependencies and defaults for the TUI.
type Config struct {
	Client           *reanime.Client
	Store            *store.Store
	MPVPath          string
	SyncplayPath     string
	SyncplayHost     string
	SyncplayPort     string
	SyncplayName     string
	SyncplayPassword string
	SubLang          string
	DefaultAutoSkip  bool
	DefaultAutoNext  bool
	DefaultTogether  bool
	DefaultRoom      string
	ConfigDir        string
	CacheDir         string
	BinaryPath       string
	UpdateNotice     string
}

// Model is the Bubble Tea model.
type Model struct {
	cfg Config

	width  int
	height int
	view   viewState

	spinner   spinner.Model
	search    textinput.Model
	roomInput textinput.Model

	loading     bool
	loadingText string
	status      string
	errMsg      string

	// search / browse
	searchResults []reanime.Anime
	searchCursor  int
	history       []store.Entry
	historyCursor int
	showHistory   bool
	searching     bool
	lastQuery     string

	// anime detail
	anime       *reanime.AnimeDetail
	epCursor    int
	prefEpisode int
	prefLang    string
	prefServer  string

	// servers
	episode      reanime.Episode
	groups       reanime.ServerGroups
	lang         string
	serverCursor int
	autoSkip     bool
	autoNext     bool
	together     bool
	room         string
	roomCustom   bool
	editingRoom  bool
	resolving    bool

	// auto-next handoff from the just-finished episode
	autoNextPending   bool
	autoNextResolving bool
	autoNextLang      string
	autoNextServer    string

	// playback tracking
	ipcCancel    context.CancelFunc
	ipcSocket    string
	playMode     string
	playAutoSkip bool
	playOutro    reanime.Segment
	playOutroSet bool
}

type browseMsg struct {
	items   []reanime.Anime
	keyword string
	err     error
}

type historyMsg struct {
	entries []store.Entry
	err     error
}

type animeLoadedMsg struct {
	detail *reanime.AnimeDetail
	err    error
}

type serversLoadedMsg struct {
	episode reanime.Episode
	groups  reanime.ServerGroups
	err     error
}

type resolvedMsg struct {
	media      *reanime.Media
	subtitles  []player.SubtitleFile
	skipScript string
	watchURL   string
	lang       string
	server     string
	room       string
	together   bool
	autoSkip   bool
	warn       string
	err        error
}

type playbackDoneMsg struct {
	err  error
	mode string
}

// New builds the initial TUI model.
// UpdateNoticeMsg reports the result of the background update check.
type UpdateNoticeMsg string

func New(cfg Config) *Model {
	sp := spinner.New(spinner.WithSpinner(spinner.Dot))

	search := textinput.New()
	search.Placeholder = "Search anime (leave empty for browse)"
	search.CharLimit = 100
	search.Width = 60
	search.Prompt = "Search: "
	search.Focus()

	room := textinput.New()
	room.Placeholder = "room name"
	room.CharLimit = 80
	room.Width = 32
	room.Prompt = "Room: "

	m := &Model{
		cfg:       cfg,
		view:      viewSearch,
		spinner:   sp,
		search:    search,
		roomInput: room,
		autoSkip:  cfg.DefaultAutoSkip,
		autoNext:  cfg.DefaultAutoNext,
		together:  cfg.DefaultTogether,
		room:      cfg.DefaultRoom,
	}
	if cfg.DefaultRoom != "" {
		m.roomCustom = true
	}
	return m
}

// Init starts the spinner, initial browse list, and history load.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		textinput.Blink,
		loadBrowseCmd(m.cfg.Client, ""),
		loadHistoryCmd(m.cfg.Store),
	)
}

func loadBrowseCmd(c *reanime.Client, keyword string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items, err := c.Search(ctx, keyword)
		return browseMsg{items: items, keyword: keyword, err: err}
	}
}

func loadHistoryCmd(st *store.Store) tea.Cmd {
	return func() tea.Msg {
		if st == nil {
			return historyMsg{}
		}
		entries, err := st.Recent(50)
		return historyMsg{entries: entries, err: err}
	}
}

func loadAnimeCmd(c *reanime.Client, slug string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		detail, err := c.AnimeDetails(ctx, slug)
		return animeLoadedMsg{detail: detail, err: err}
	}
}

func loadServersCmd(c *reanime.Client, slug string, ep reanime.Episode) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		watchURL := fmt.Sprintf("%s/watch/%s/ep-%d", reanime.BaseURL, slug, ep.Number)
		groups, err := c.ServerGroups(ctx, ep.Token, watchURL)
		return serversLoadedMsg{episode: ep, groups: groups, err: err}
	}
}

func resolveCmd(cfg Config, slug, animeTitle string, ep reanime.Episode, lang, serverID, serverName string, autoSkip, together bool, room string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		watchURL := fmt.Sprintf("%s/watch/%s/ep-%d", reanime.BaseURL, slug, ep.Number)
		embed, err := cfg.Client.ResolveServer(ctx, serverID, watchURL)
		if err != nil {
			return resolvedMsg{err: err}
		}
		media, err := cfg.Client.ResolveMedia(ctx, embed, lang, watchURL)
		if err != nil {
			return resolvedMsg{err: err}
		}
		media.Server = serverName
		media.Lang = lang
		media.WatchURL = watchURL

		var warn string
		subs, subErr := player.DownloadSubtitles(ctx, nil, cfg.CacheDir, slug, ep.Number, cfg.SubLang, media)
		if subErr != nil {
			warn = "subtitle download failed: " + subErr.Error()
		}
		skipScript, err := player.EnsureSkipScript(cfg.ConfigDir)
		if err != nil {
			return resolvedMsg{err: fmt.Errorf("write skip script: %w", err)}
		}
		return resolvedMsg{
			media:      media,
			subtitles:  subs,
			skipScript: skipScript,
			watchURL:   watchURL,
			lang:       lang,
			server:     serverName,
			room:       room,
			together:   together,
			autoSkip:   autoSkip,
			warn:       warn,
		}
	}
}

func defaultRoomName(slug string, ep int) string {
	if slug == "" {
		return fmt.Sprintf("reanime-ep-%d", ep)
	}
	return fmt.Sprintf("%s-ep%d", slug, ep)
}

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
	if idx := findServerIndex(servers, m.prefServer); idx >= 0 {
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
// episode. For solo mpv, the last saved IPC position decides; a clean exit
// with no duration data is treated as finished. Syncplay has no local IPC
// progress, so a clean exit is treated as finished.
func playbackCompleted(mode string, entry store.Entry, hasEntry bool, autoSkip bool, outro *reanime.Segment) bool {
	if mode == "syncplay" {
		return true
	}
	if !hasEntry || entry.Duration <= 0 {
		return true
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
		m.epCursor = idx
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
	if m.anime != nil && (!m.roomCustom || m.room == "") {
		m.room = defaultRoomName(m.anime.Slug, m.episode.Number)
	}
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

// Update handles Bubble Tea messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case UpdateNoticeMsg:
		m.cfg.UpdateNotice = string(msg)
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width > 20 {
			m.search.Width = min(60, m.width-14)
			m.roomInput.Width = min(40, m.width-24)
		}
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case browseMsg:
		// Ignore a late response for an old query (for example the initial
		// browse-all request) if the user has already changed the search box.
		if !m.showHistory && msg.keyword != strings.TrimSpace(m.search.Value()) {
			return m, nil
		}
		m.searching = false
		if msg.err != nil {
			m.errMsg = "Search failed: " + msg.err.Error()
		} else {
			m.errMsg = ""
			m.searchResults = msg.items
			m.searchCursor = 0
			m.lastQuery = msg.keyword
		}
		return m, nil

	case historyMsg:
		m.searching = false
		if msg.err == nil {
			m.history = msg.entries
			if m.historyCursor >= len(m.history) {
				m.historyCursor = max(0, len(m.history)-1)
			}
		}
		return m, nil

	case animeLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = "Could not load anime: " + msg.err.Error()
			return m, nil
		}
		m.anime = msg.detail
		m.view = viewAnime
		m.errMsg = ""
		m.epCursor = 0
		if m.prefEpisode > 0 {
			for i, ep := range m.anime.Episodes {
				if ep.Number == m.prefEpisode {
					m.epCursor = i
					break
				}
			}
		}
		m.status = episodeCountLabel(len(m.anime.Episodes))
		return m, nil

	case serversLoadedMsg:
		wasAutoNext := m.autoNextPending
		m.loading = false
		m.autoNextPending = false
		if msg.err != nil {
			if wasAutoNext {
				m.view = viewAnime
				if idx := m.episodeIndex(msg.episode.Number); idx >= 0 {
					m.epCursor = idx
				}
				m.errMsg = fmt.Sprintf("Auto-next stopped: could not load server list for episode %d: %v", msg.episode.Number, msg.err)
				m.status = ""
				return m, nil
			}
			m.errMsg = "Could not load servers: " + msg.err.Error()
			return m, nil
		}
		m.episode = msg.episode
		m.groups = msg.groups
		if wasAutoNext {
			return m.startAutoNextResolve()
		}
		if m.prefLang != "" && m.groups.Has(m.prefLang) {
			m.lang = m.prefLang
		} else if m.groups.Has("sub") {
			m.lang = "sub"
		} else if m.groups.Has("dub") {
			m.lang = "dub"
		} else {
			m.lang = "sub"
		}
		m.applyServerDefaults()
		if m.anime != nil {
			if !m.roomCustom || m.room == "" {
				m.room = defaultRoomName(m.anime.Slug, m.episode.Number)
			}
		}
		m.prefEpisode = 0
		m.prefLang = ""
		m.prefServer = ""
		m.view = viewServers
		m.errMsg = ""
		m.status = ""
		return m, nil

	case resolvedMsg:
		m.resolving = false
		m.loading = false
		if msg.err != nil {
			if m.autoNextResolving {
				m.autoNextResolving = false
				m.errMsg = "Auto-next failed: " + msg.err.Error() + ". Pick another option or press Enter to retry."
			} else {
				m.errMsg = "Resolve failed: " + msg.err.Error()
			}
			return m, nil
		}
		m.autoNextResolving = false
		return m, m.launchPlayback(msg)

	case playbackDoneMsg:
		if m.ipcCancel != nil {
			m.ipcCancel()
			m.ipcCancel = nil
		}
		if m.ipcSocket != "" {
			_ = os.Remove(m.ipcSocket)
			m.ipcSocket = ""
		}
		m.resolving = false
		m.playMode = ""
		if msg.err != nil {
			m.status = "Player exited: " + msg.err.Error()
			return m, loadHistoryCmd(m.cfg.Store)
		}

		// Solo playback reports real progress over IPC. Only auto-advance if
		// the episode actually reached its end (quitting mpv mid-episode stops
		// the chain). Syncplay does not expose our IPC socket, so a clean
		// exit is treated as finished.
		var entry store.Entry
		hasEntry := false
		if m.cfg.Store != nil && m.anime != nil {
			if e, ok, err := m.cfg.Store.Get(m.anime.Slug, m.episode.Number); err == nil && ok {
				entry, hasEntry = e, true
			}
		}
		var outro *reanime.Segment
		if m.playOutroSet {
			outro = &m.playOutro
		}
		if !playbackCompleted(msg.mode, entry, hasEntry, m.playAutoSkip, outro) {
			m.status = "Playback stopped"
			m.playAutoSkip = false
			m.playOutroSet = false
			return m, loadHistoryCmd(m.cfg.Store)
		}
		m.playAutoSkip = false
		m.playOutroSet = false

		next, nextIdx, hasNext := m.nextEpisode()
		if !m.autoNext || !hasNext {
			if hasNext {
				m.status = "Playback finished"
			} else {
				m.status = "Playback finished — no next episode"
			}
			return m, loadHistoryCmd(m.cfg.Store)
		}
		srv, ok := m.selectedServer()
		if !ok {
			m.status = "Playback finished — cannot auto-next without a selected server"
			return m, loadHistoryCmd(m.cfg.Store)
		}

		// Keep language, server, auto-skip, watch-together and room, and start
		// the next episode without showing the server picker.
		m.epCursor = nextIdx
		m.prefEpisode = 0
		m.prefLang = ""
		m.prefServer = ""
		m.autoNextPending = true
		m.autoNextResolving = false
		m.autoNextLang = m.lang
		m.autoNextServer = srv.Name
		m.loading = true
		m.loadingText = fmt.Sprintf("Auto-next: episode %d (%s / %s)...", next.Number, srv.Name, m.lang)
		m.errMsg = ""
		m.status = ""
		return m, tea.Batch(
			loadHistoryCmd(m.cfg.Store),
			loadServersCmd(m.cfg.Client, m.anime.Slug, next),
		)
	}

	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	keyStr := key.String()

	if keyStr == "ctrl+c" || keyStr == "ctrl+q" {
		if m.ipcCancel != nil {
			m.ipcCancel()
		}
		return m, tea.Quit
	}

	if m.editingRoom {
		switch keyStr {
		case "enter":
			room := strings.TrimSpace(m.roomInput.Value())
			if room != "" {
				m.room = room
				m.roomCustom = true
			}
			m.editingRoom = false
			m.roomInput.Blur()
			return m, nil
		case "esc":
			m.editingRoom = false
			m.roomInput.Blur()
			return m, nil
		default:
			var cmd tea.Cmd
			m.roomInput, cmd = m.roomInput.Update(msg)
			return m, cmd
		}
	}

	if m.loading || m.resolving {
		return m, nil
	}

	switch m.view {
	case viewSearch:
		return m.updateSearch(key, keyStr)
	case viewAnime:
		return m.updateAnime(key, keyStr)
	case viewServers:
		return m.updateServers(key, keyStr)
	}
	return m, nil
}

func (m *Model) updateSearch(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	if m.showHistory {
		return m.updateHistory(keyStr)
	}
	switch keyStr {
	case "tab":
		m.showHistory = true
		m.search.Blur()
		m.errMsg = ""
		m.status = ""
		if m.historyCursor >= len(m.history) {
			m.historyCursor = max(0, len(m.history)-1)
		}
		return m, loadHistoryCmd(m.cfg.Store)
	case "up":
		if m.searchCursor > 0 {
			m.searchCursor--
		}
		return m, nil
	case "down":
		if m.searchCursor < len(m.searchResults)-1 {
			m.searchCursor++
		}
		return m, nil
	case "enter":
		if m.searching {
			return m, nil
		}
		query := strings.TrimSpace(m.search.Value())
		if query != m.lastQuery {
			m.searching = true
			m.errMsg = ""
			m.status = ""
			return m, loadBrowseCmd(m.cfg.Client, query)
		}
		if len(m.searchResults) == 0 {
			return m, nil
		}
		item := m.searchResults[m.searchCursor]
		m.prefEpisode = 0
		m.prefLang = ""
		m.prefServer = ""
		m.loading = true
		m.loadingText = "Loading " + item.Title + "..."
		m.errMsg = ""
		return m, loadAnimeCmd(m.cfg.Client, item.Slug)
	case "ctrl+r":
		m.errMsg = ""
		m.searching = true
		return m, loadBrowseCmd(m.cfg.Client, strings.TrimSpace(m.search.Value()))
	case "esc":
		m.errMsg = ""
		m.status = ""
		if strings.TrimSpace(m.search.Value()) != "" {
			m.search.SetValue("")
			m.searching = true
			return m, loadBrowseCmd(m.cfg.Client, "")
		}
		return m, nil
	}
	// Every other key, including j/k/r/q, is text while the search field is
	// focused. Vim navigation and single-letter shortcuts only apply in the
	// history list and the other views.
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(key)
	return m, cmd
}

// updateHistory handles keys while the History tab is active. The search
// field is blurred here, so j/k/r/q can safely act as shortcuts.
func (m *Model) updateHistory(keyStr string) (tea.Model, tea.Cmd) {
	page := max(1, m.listRows()-1)
	switch keyStr {
	case "tab", "esc", "left", "shift+tab":
		m.showHistory = false
		m.errMsg = ""
		m.status = ""
		return m, m.search.Focus()
	case "up", "k":
		if m.historyCursor > 0 {
			m.historyCursor--
		}
		return m, nil
	case "down", "j":
		if m.historyCursor < len(m.history)-1 {
			m.historyCursor++
		}
		return m, nil
	case "pgup":
		m.historyCursor = max(0, m.historyCursor-page)
		return m, nil
	case "pgdown":
		m.historyCursor = min(max(0, len(m.history)-1), m.historyCursor+page)
		return m, nil
	case "home":
		m.historyCursor = 0
		return m, nil
	case "end":
		m.historyCursor = max(0, len(m.history)-1)
		return m, nil
	case "enter":
		if len(m.history) == 0 {
			return m, nil
		}
		entry := m.history[m.historyCursor]
		m.prefEpisode = entry.Episode
		m.prefLang = entry.Lang
		m.prefServer = entry.Server
		m.loading = true
		m.loadingText = "Loading " + entry.AnimeTitle + "..."
		m.errMsg = ""
		return m, loadAnimeCmd(m.cfg.Client, entry.Slug)
	case "r":
		m.errMsg = ""
		return m, loadHistoryCmd(m.cfg.Store)
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) updateAnime(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	switch keyStr {
	case "esc":
		m.view = viewSearch
		m.errMsg = ""
		m.status = ""
		return m, nil
	case "up", "k":
		if m.epCursor > 0 {
			m.epCursor--
		}
		return m, nil
	case "down", "j":
		if m.anime != nil && m.epCursor < len(m.anime.Episodes)-1 {
			m.epCursor++
		}
		return m, nil
	case "q":
		return m, tea.Quit
	case "enter":
		if m.anime == nil || m.epCursor < 0 || m.epCursor >= len(m.anime.Episodes) {
			return m, nil
		}
		ep := m.anime.Episodes[m.epCursor]
		if ep.Number != m.prefEpisode {
			m.prefLang = ""
			m.prefServer = ""
		}
		m.loading = true
		m.loadingText = fmt.Sprintf("Loading servers for episode %d...", ep.Number)
		m.errMsg = ""
		return m, loadServersCmd(m.cfg.Client, m.anime.Slug, ep)
	}
	return m, nil
}

func (m *Model) updateServers(key tea.KeyMsg, keyStr string) (tea.Model, tea.Cmd) {
	servers := m.currentServers()
	switch keyStr {
	case "esc":
		m.view = viewAnime
		m.errMsg = ""
		m.status = ""
		return m, nil
	case "q":
		return m, tea.Quit
	case "up", "k":
		if m.serverCursor > 0 {
			m.serverCursor--
		}
		return m, nil
	case "down", "j":
		if m.serverCursor < len(servers)-1 {
			m.serverCursor++
		}
		return m, nil
	case "l":
		other := "dub"
		if m.lang == "dub" {
			other = "sub"
		}
		if !m.groups.Has(other) {
			m.status = fmt.Sprintf("No %s servers for this episode", other)
			return m, nil
		}
		currentName := ""
		if srv, ok := m.selectedServer(); ok {
			currentName = srv.Name
		}
		m.lang = other
		newServers := m.currentServers()
		if idx := findServerIndex(newServers, currentName); idx >= 0 {
			m.serverCursor = idx
		} else {
			m.serverCursor = preferredServerIndex(newServers)
		}
		m.status = ""
		return m, nil
	case "a":
		m.autoSkip = !m.autoSkip
		return m, nil
	case "n":
		m.autoNext = !m.autoNext
		return m, nil
	case "t":
		m.together = !m.together
		if m.together && (!m.roomCustom || m.room == "") && m.anime != nil {
			m.room = defaultRoomName(m.anime.Slug, m.episode.Number)
		}
		return m, nil
	case "r":
		m.roomInput.SetValue(m.room)
		m.roomInput.Focus()
		m.editingRoom = true
		return m, textinput.Blink
	case "enter":
		srv, ok := m.selectedServer()
		if !ok {
			return m, nil
		}
		if m.together {
			if m.room == "" && m.anime != nil {
				m.room = defaultRoomName(m.anime.Slug, m.episode.Number)
			}
		}
		m.resolving = true
		m.errMsg = ""
		m.status = ""
		animeTitle := ""
		slug := ""
		if m.anime != nil {
			animeTitle = m.anime.Title
			slug = m.anime.Slug
		}
		return m, resolveCmd(m.cfg, slug, animeTitle, m.episode, m.lang, srv.ID, srv.Name, m.autoSkip, m.together, m.room)
	}
	return m, nil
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

// ---- view helpers ----

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	headerStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("57")).Padding(0, 1)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230")).Background(lipgloss.Color("62"))
	normalStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	okStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	keyStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("212"))
	errStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	badgeStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	sectionStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
)

func (m *Model) widthOrDefault() int {
	if m.width > 20 {
		return m.width
	}
	return 100
}

func (m *Model) listRows() int {
	h := m.height
	if h <= 0 {
		h = 30
	}
	rows := h - 12
	if rows < 5 {
		rows = 5
	}
	return rows
}

func truncatePlain(s string, w int) string {
	if w <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w <= 1 {
		return string(r[:w])
	}
	return string(r[:w-1]) + "…"
}

func episodeCountLabel(n int) string {
	if n == 1 {
		return "1 episode"
	}
	return fmt.Sprintf("%d episodes", n)
}

func formatTime(sec float64) string {
	if sec <= 0 {
		return "0:00"
	}
	t := int(sec)
	h := t / 3600
	mm := (t % 3600) / 60
	ss := t % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, mm, ss)
	}
	return fmt.Sprintf("%d:%02d", mm, ss)
}

func windowStart(cursor, n, maxRows int) int {
	if maxRows < 1 {
		maxRows = 1
	}
	if n <= maxRows {
		return 0
	}
	start := cursor - maxRows/2
	if start < 0 {
		start = 0
	}
	if start+maxRows > n {
		start = n - maxRows
	}
	return start
}

type listItem struct {
	Label string
	Meta  string
}

func (m *Model) rowWidth() int {
	w := m.widthOrDefault() - 2
	if w < 24 {
		w = 24
	}
	return w
}

// renderList draws items as two-column rows. Label is left aligned, Meta is
// right aligned, and the selected row spans the full row width.
func (m *Model) renderList(items []listItem, cursor, maxRows int) string {
	if len(items) == 0 {
		return dimStyle.Render("   (nothing here)")
	}
	if maxRows < 1 {
		maxRows = 1
	}
	start := windowStart(cursor, len(items), maxRows)
	end := min(len(items), start+maxRows)
	rowW := m.rowWidth()
	var b strings.Builder
	for i := start; i < end; i++ {
		it := items[i]
		meta := it.Meta
		maxMeta := rowW - 3 - 14 - 2
		if maxMeta < 0 {
			maxMeta = 0
		}
		meta = truncatePlain(meta, maxMeta)
		metaW := lipgloss.Width(meta)
		labelW := rowW - 3
		if metaW > 0 {
			labelW = rowW - 3 - metaW - 2
			if labelW < 4 {
				labelW = 4
			}
		}
		label := truncatePlain(it.Label, labelW)
		gap := 0
		if metaW > 0 {
			gap = rowW - 3 - lipgloss.Width(label) - metaW
			if gap < 2 {
				gap = 2
			}
		}
		if i == cursor {
			text := " ▸ " + label
			if metaW > 0 {
				text += strings.Repeat(" ", gap) + meta
			}
			b.WriteString(selectedStyle.Width(rowW).Render(text))
		} else {
			b.WriteString("   " + normalStyle.Render(label))
			if metaW > 0 {
				b.WriteString(strings.Repeat(" ", gap) + dimStyle.Render(meta))
			}
		}
		if i < end-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// listHeading renders a section title plus list count and scroll position.
func (m *Model) listHeading(title string, cursor, total, maxRows int) string {
	line := "  " + sectionStyle.Render(title)
	if total <= 0 {
		return line
	}
	var details string
	if total > maxRows && maxRows > 0 {
		start := windowStart(cursor, total, maxRows)
		end := min(total, start+maxRows)
		details = fmt.Sprintf("showing %d–%d of %d", start+1, end, total)
		if start > 0 && end < total {
			details += fmt.Sprintf("  ·  ↑ %d above, ↓ %d below", start, total-end)
		} else if start > 0 {
			details += fmt.Sprintf("  ·  ↑ %d above", start)
		} else if end < total {
			details += fmt.Sprintf("  ·  ↓ %d below", total-end)
		}
	} else {
		details = fmt.Sprintf("%d total", total)
	}
	room := m.widthOrDefault() - 4 - lipgloss.Width(title) - 2
	if room < 6 {
		return line
	}
	return line + "  " + dimStyle.Render(truncatePlain(details, room))
}

func (m *Model) headerLine(parts ...string) string {
	left := " aniyoru "
	line := headerStyle.Render(left)
	if len(parts) > 0 {
		line += " " + dimStyle.Render(strings.Join(parts, "  ›  "))
	}
	return line
}

func (m *Model) footer(keys [][2]string) string {
	parts := make([]string, 0, len(keys))
	for _, kv := range keys {
		parts = append(parts, keyStyle.Render(kv[0])+" "+dimStyle.Render(kv[1]))
	}
	return dimStyle.Render(" ") + strings.Join(parts, dimStyle.Render(" • "))
}

func (m *Model) statusLines() string {
	var b strings.Builder
	if m.errMsg != "" {
		b.WriteString("\n" + errStyle.Render(truncatePlain("Error: "+m.errMsg, m.widthOrDefault()-2)))
	}
	if m.status != "" {
		b.WriteString("\n" + okStyle.Render(truncatePlain(m.status, m.widthOrDefault()-2)))
	}
	if m.searching {
		b.WriteString("\n" + dimStyle.Render(m.spinner.View()+" searching..."))
	}
	if m.cfg.UpdateNotice != "" {
		b.WriteString("\n" + badgeStyle.Render(truncatePlain(m.cfg.UpdateNotice, m.widthOrDefault()-2)))
	}
	return b.String()
}

func (m *Model) renderTabs(activeHistory bool) string {
	searchTab := " Search "
	historyTab := " History "
	var b strings.Builder
	if activeHistory {
		b.WriteString(normalStyle.Render(searchTab))
		b.WriteString("  ")
		b.WriteString(selectedStyle.Render(historyTab))
	} else {
		b.WriteString(selectedStyle.Render(searchTab))
		b.WriteString("  ")
		b.WriteString(normalStyle.Render(historyTab))
	}
	b.WriteString(dimStyle.Render("   tab switches"))
	return b.String()
}

// View renders the TUI.
func (m *Model) View() string {
	if m.loading {
		return fmt.Sprintf("%s\n\n  %s %s\n\n%s",
			m.headerLine("loading"),
			m.spinner.View(),
			normalStyle.Render(m.loadingText),
			dimStyle.Render(" ctrl+c quit"),
		)
	}
	switch m.view {
	case viewAnime:
		return m.viewAnime()
	case viewServers:
		return m.viewServers()
	default:
		return m.viewSearch()
	}
}

func (m *Model) viewSearch() string {
	var b strings.Builder
	b.WriteString(m.headerLine("browse"))
	b.WriteString("\n\n ")
	b.WriteString(m.renderTabs(m.showHistory))
	b.WriteString("\n\n")

	if m.showHistory {
		rows := make([]listItem, 0, len(m.history))
		for _, e := range m.history {
			label := fmt.Sprintf("%s  ·  EP %d", e.AnimeTitle, e.Episode)
			if e.EpisodeTitle != "" {
				label += "  —  " + e.EpisodeTitle
			}
			meta := make([]string, 0, 2)
			if e.Lang != "" || e.Server != "" {
				meta = append(meta, strings.Trim(e.Lang+" / "+e.Server, " /"))
			}
			if e.Position > 0 || e.Duration > 0 {
				prog := "▶ " + formatTime(e.Position)
				if e.Duration > 0 {
					prog += " / " + formatTime(e.Duration)
				}
				if e.Duration > 0 && e.Position >= e.Duration-15 {
					prog = "✓ watched"
				}
				meta = append(meta, prog)
			}
			rows = append(rows, listItem{Label: label, Meta: strings.Join(meta, "  ·  ")})
		}
		b.WriteString(" " + m.listHeading("Recently watched", m.historyCursor, len(rows), m.listRows()))
		b.WriteString("\n")
		if len(rows) == 0 {
			b.WriteString("   " + dimStyle.Render("No history yet — watch something first."))
		} else {
			b.WriteString(m.renderList(rows, m.historyCursor, m.listRows()))
		}
		b.WriteString("\n")
		b.WriteString(m.statusLines())
		b.WriteString("\n\n")
		b.WriteString(m.footer([][2]string{
			{"enter", "open"},
			{"tab/esc", "search"},
			{"↑/↓", "move"},
			{"r", "reload"},
			{"q", "quit"},
		}))
		return b.String()
	}

	b.WriteString(" " + m.search.View())
	b.WriteString("\n")

	query := strings.TrimSpace(m.search.Value())
	hint := "Type a title and press Enter to search; Enter again on a result opens it."
	switch {
	case m.searching:
		hint = "Searching for results…"
	case query != "" && query != m.lastQuery:
		hint = fmt.Sprintf("Press Enter to search for “%s”.", truncatePlain(query, 50))
	case m.lastQuery != "":
		hint = fmt.Sprintf("Results for “%s”. Edit the query and press Enter to search again.", truncatePlain(m.lastQuery, 50))
	}
	b.WriteString(" " + dimStyle.Render(truncatePlain(hint, max(10, m.widthOrDefault()-4))))
	b.WriteString("\n\n")

	rows := make([]listItem, 0, len(m.searchResults))
	for _, a := range m.searchResults {
		title := a.Title
		if title == "" {
			title = a.Slug
		}
		meta := make([]string, 0, 3)
		if a.Rating != "" {
			meta = append(meta, "★ "+a.Rating)
		}
		if a.SubCount != "" {
			meta = append(meta, a.SubCount+" sub")
		}
		if a.DubCount != "" {
			meta = append(meta, a.DubCount+" dub")
		}
		rows = append(rows, listItem{Label: title, Meta: strings.Join(meta, "  ·  ")})
	}
	listTitle := "Browse all anime"
	if m.lastQuery != "" {
		listTitle = fmt.Sprintf("Results for “%s”", truncatePlain(m.lastQuery, 42))
	}
	b.WriteString(" " + m.listHeading(listTitle, m.searchCursor, len(rows), m.listRows()))
	b.WriteString("\n")
	if len(rows) == 0 {
		if m.searching {
			b.WriteString("   " + dimStyle.Render("Searching…"))
		} else {
			b.WriteString("   " + dimStyle.Render("No results. Try another title, or clear the box and press Enter to browse all anime."))
		}
	} else {
		b.WriteString(m.renderList(rows, m.searchCursor, m.listRows()))
	}
	b.WriteString("\n")
	b.WriteString(m.statusLines())
	b.WriteString("\n\n")
	b.WriteString(m.footer([][2]string{
		{"enter", "search/open"},
		{"tab", "history"},
		{"↑/↓", "select"},
		{"esc", "clear"},
		{"ctrl+c", "quit"},
	}))
	return b.String()
}

func (m *Model) viewAnime() string {
	var b strings.Builder
	if m.anime == nil {
		b.WriteString(m.headerLine("anime"))
		b.WriteString("\n\n" + dimStyle.Render("  No anime loaded."))
		return b.String()
	}
	b.WriteString(m.headerLine("browse", truncatePlain(m.anime.Title, 50)))
	b.WriteString("\n\n ")
	b.WriteString(titleStyle.Render(truncatePlain(m.anime.Title, max(10, m.widthOrDefault()-4))))
	b.WriteString("\n ")
	b.WriteString(dimStyle.Render(episodeCountLabel(len(m.anime.Episodes))))
	b.WriteString("\n\n")

	progress := make(map[int]store.Entry)
	for _, e := range m.history {
		if e.Slug == m.anime.Slug {
			progress[e.Episode] = e
		}
	}
	rows := make([]listItem, 0, len(m.anime.Episodes))
	for _, ep := range m.anime.Episodes {
		langs := make([]string, 0, 2)
		if ep.HasSub {
			langs = append(langs, "sub")
		}
		if ep.HasDub {
			langs = append(langs, "dub")
		}
		label := fmt.Sprintf("EP %02d", ep.Number)
		if ep.Title != "" {
			label += "  " + ep.Title
		}
		meta := make([]string, 0, 2)
		if e, ok := progress[ep.Number]; ok && e.Position > 5 {
			if e.Duration > 0 && e.Position >= e.Duration-15 {
				meta = append(meta, "✓ watched")
			} else {
				prog := "▶ " + formatTime(e.Position)
				if e.Duration > 0 {
					prog += " / " + formatTime(e.Duration)
				}
				meta = append(meta, prog)
			}
		}
		if len(langs) > 0 {
			meta = append(meta, strings.Join(langs, "/"))
		}
		rows = append(rows, listItem{Label: label, Meta: strings.Join(meta, "  ·  ")})
	}
	b.WriteString(" " + m.listHeading("Episodes", m.epCursor, len(rows), m.listRows()))
	b.WriteString("\n")
	if len(rows) == 0 {
		b.WriteString("   " + dimStyle.Render("No episodes found on the series page."))
	} else {
		b.WriteString(m.renderList(rows, m.epCursor, m.listRows()))
	}
	b.WriteString("\n")
	b.WriteString(m.statusLines())
	b.WriteString("\n\n")
	b.WriteString(m.footer([][2]string{
		{"enter", "choose servers"},
		{"↑/↓", "move"},
		{"esc", "back"},
		{"q", "quit"},
	}))
	return b.String()
}

func serverMeta(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "vidstream"):
		return "intro/outro skip timings"
	case strings.Contains(lower, "hoshi"):
		return "skip timings on some episodes"
	case strings.Contains(lower, "hd"):
		return "no skip timings"
	default:
		return ""
	}
}

func (m *Model) viewServers() string {
	var b strings.Builder
	animeTitle := ""
	if m.anime != nil {
		animeTitle = m.anime.Title
	}
	b.WriteString(m.headerLine("browse", truncatePlain(animeTitle, 30), fmt.Sprintf("episode %d", m.episode.Number)))
	b.WriteString("\n\n ")
	b.WriteString(titleStyle.Render(truncatePlain(animeTitle, max(10, m.widthOrDefault()-4))))
	epTitle := fmt.Sprintf("Episode %d", m.episode.Number)
	if m.episode.Title != "" {
		epTitle += ": " + m.episode.Title
	}
	b.WriteString("\n ")
	b.WriteString(normalStyle.Render(truncatePlain(epTitle, max(10, m.widthOrDefault()-4))))
	b.WriteString("\n\n ")

	// Language selector
	subLabel := " Sub "
	dubLabel := " Dub "
	if m.lang == "sub" {
		b.WriteString(selectedStyle.Render(subLabel))
	} else if m.groups.Has("sub") {
		b.WriteString(normalStyle.Render(subLabel))
	} else {
		b.WriteString(dimStyle.Render(subLabel))
	}
	b.WriteString("  ")
	if m.lang == "dub" {
		b.WriteString(selectedStyle.Render(dubLabel))
	} else if m.groups.Has("dub") {
		b.WriteString(normalStyle.Render(dubLabel))
	} else {
		b.WriteString(dimStyle.Render(dubLabel))
	}
	b.WriteString(dimStyle.Render("   [l] switch language"))
	b.WriteString("\n\n ")

	servers := m.currentServers()
	rows := make([]listItem, 0, len(servers))
	for _, s := range servers {
		rows = append(rows, listItem{Label: s.Name, Meta: serverMeta(s.Name)})
	}
	maxRows := max(3, min(len(rows), 8))
	b.WriteString(m.listHeading("Servers", m.serverCursor, len(rows), maxRows))
	b.WriteString("\n")
	if len(rows) == 0 {
		b.WriteString("   " + dimStyle.Render("No servers available for this language."))
	} else {
		b.WriteString(m.renderList(rows, m.serverCursor, maxRows))
	}
	b.WriteString("\n ")
	b.WriteString(dimStyle.Render(truncatePlain("Vidstream uses Re:ANIME's own intro/outro timings; HD has none.", max(10, m.widthOrDefault()-4))))
	b.WriteString("\n\n ")

	// Options
	if m.autoSkip {
		b.WriteString(okStyle.Render("Auto-skip: ON"))
	} else {
		b.WriteString(dimStyle.Render("Auto-skip: OFF"))
	}
	b.WriteString(dimStyle.Render("  [a]"))
	b.WriteString("   ")
	if m.autoNext {
		b.WriteString(okStyle.Render("Auto-next: ON"))
	} else {
		b.WriteString(dimStyle.Render("Auto-next: OFF"))
	}
	b.WriteString(dimStyle.Render("  [n]"))
	b.WriteString("   ")
	if m.together {
		b.WriteString(okStyle.Render("Watch together: ON"))
	} else {
		b.WriteString(dimStyle.Render("Watch together: OFF"))
	}
	b.WriteString(dimStyle.Render("  [t]"))
	b.WriteString("\n ")

	if m.together {
		b.WriteString(normalStyle.Render("Room: "))
		if m.editingRoom {
			b.WriteString(m.roomInput.View())
		} else {
			b.WriteString(titleStyle.Render(m.room))
			b.WriteString(dimStyle.Render("  [r] edit"))
		}
		b.WriteString("\n ")
		host := m.cfg.SyncplayHost
		if m.cfg.SyncplayPort != "" && !strings.Contains(host, ":") {
			host += ":" + m.cfg.SyncplayPort
		}
		b.WriteString(dimStyle.Render(fmt.Sprintf("Syncplay: %s as %s — both peers must join the same room.", host, m.cfg.SyncplayName)))
		b.WriteString("\n ")
	}

	b.WriteString(m.statusLines())
	if m.resolving {
		b.WriteString("\n " + dimStyle.Render(m.spinner.View()+" resolving stream..."))
	}
	b.WriteString("\n\n")
	if m.editingRoom {
		b.WriteString(m.footer([][2]string{{"enter", "save room"}, {"esc", "cancel"}}))
	} else {
		b.WriteString(m.footer([][2]string{
			{"enter", "play"},
			{"↑/↓", "server"},
			{"esc", "back"},
		}))
	}
	return b.String()
}
