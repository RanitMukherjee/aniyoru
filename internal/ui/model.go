package ui

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/graphics"
	"aniyoru/internal/player"
	"aniyoru/internal/reanime"
	"aniyoru/internal/settings"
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
	// Prefs are the remembered choices; SavePrefs stores changes made in the app.
	Prefs           settings.Settings
	SavePrefs       func(settings.Settings) error
	DefaultAutoSkip bool
	DefaultAutoNext bool
	DefaultTogether bool
	DefaultRoom     string
	ConfigDir       string
	CacheDir        string
	BinaryPath      string
	UpdateNotice    string
	Graphics        graphics.Terminal // zero when images are unsupported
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
	nameInput textinput.Model
	results   list.Model
	recent    list.Model
	episodes  list.Model
	searchSeq int
	prefs     settings.Settings

	loading     bool
	loadingText string
	status      string
	errMsg      string

	// search / browse
	searchResults []reanime.Anime
	history       []store.Entry
	showHistory   bool
	showResume    bool
	resume        []resumeItem
	resumeList    list.Model
	historySeen   bool // the first history load picks the start tab
	continuing    bool // go on to the servers once the series has loaded
	searching     bool
	lastQuery     string
	nextPage      int // of the results, 0 when there are no more
	loadingMore   bool
	synopses      map[string]string // by slug
	synopsisKey   string            // selection last considered for fetching
	images        map[string]string // poster address by slug
	detailed      map[string]bool   // slugs whose series page has been read
	posters       map[string]poster // by posterKey
	posterWanted  string

	// anime detail
	anime       *reanime.AnimeDetail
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
	editingRoom  bool
	editingName  bool
	resolving    bool

	// server fallback
	tried        map[string]bool // server IDs that failed this attempt
	firstFailed  string
	fallbackNote string

	// auto-next handoff from the just-finished episode
	autoNextPending   bool
	autoNextResolving bool
	autoNextLang      string
	autoNextServer    string

	// playback tracking
	ipcCancel    context.CancelFunc
	ipcSocket    string
	playMode     string
	progressFile string      // Syncplay progress, written by the mpv script
	playEntry    store.Entry // the episode playing under Syncplay
	playAutoSkip bool
	playOutro    reanime.Segment
	playOutroSet bool
}

type browseMsg struct {
	items   []reanime.Anime
	keyword string
	err     error
	more    bool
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
	search.Placeholder = "type to search"
	search.CharLimit = 100
	search.Width = 60
	search.Prompt = "Search: "
	search.Focus()

	room := textinput.New()
	room.Placeholder = "room name"
	room.CharLimit = 35
	room.Width = 32
	room.Prompt = "Room: "

	name := textinput.New()
	name.Placeholder = "your name"
	name.CharLimit = 32
	name.Width = 32
	name.Prompt = "Name: "

	m := &Model{
		prefs:     cfg.Prefs,
		cfg:       cfg,
		view:      viewSearch,
		spinner:   sp,
		search:    search,
		roomInput: room,
		nameInput: name,
		synopses:  map[string]string{},
		tried:     map[string]bool{},
		posters:   map[string]poster{},
		images:    map[string]string{},
		detailed:  map[string]bool{},
		autoSkip:  cfg.DefaultAutoSkip,
		autoNext:  cfg.DefaultAutoNext,
		together:  cfg.DefaultTogether,
		room:      cfg.DefaultRoom,
	}
	if m.room == "" {
		m.room = newRoomCode()
	}
	m.results, m.recent, m.episodes = newList(false), newList(true), newList(true)
	m.resumeList = newList(false)
	m.episodes.Filter = episodeFilter
	m.resize()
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

// Update handles Bubble Tea messages.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := m.update(msg)
	return model, tea.Batch(cmd, m.wantSynopsis(), m.wantPoster())
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case UpdateNoticeMsg:
		m.cfg.UpdateNotice = string(msg)
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.width > 20 {
			m.search.Width = max(10, min(60, m.width-34))
			m.roomInput.Width = max(8, min(24, m.width-24))
			m.nameInput.Width = m.roomInput.Width
		}
		m.resize()
		return m, nil

	case list.FilterMatchesMsg:
		var cmd tea.Cmd
		if l := m.filterableList(); l != nil {
			*l, cmd = l.Update(msg)
		}
		return m, cmd

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case searchTickMsg:
		return m, m.liveSearch(msg)

	case moreMsg:
		m.addResults(msg)
		return m, nil

	case synopsisTickMsg:
		return m, m.fetchSelected(msg.slug)

	case seriesMsg:
		m.learn(msg.detail)
		m.posterWanted = "" // the poster's address may be new
		return m, nil

	case posterTickMsg:
		return m, m.loadPoster(msg.key)

	case posterMsg:
		m.posters[msg.key] = msg.poster
		return m, nil

	case synopsisMsg:
		m.synopses[msg.slug] = msg.text
		return m, nil

	case browseMsg:
		// Ignore a late response for an old query (for example the initial
		// browse-all request) if the user has already changed the search box.
		if msg.keyword != strings.TrimSpace(m.search.Value()) {
			return m, nil
		}
		m.searching = false
		if msg.err != nil {
			m.errMsg = "Search failed: " + msg.err.Error()
		} else {
			m.errMsg = ""
			m.searchResults = msg.items
			for _, a := range msg.items {
				m.images[a.Slug] = a.Image
			}
			m.setResults()
			m.lastQuery = msg.keyword
			m.nextPage, m.loadingMore = 0, false
			if msg.more {
				m.nextPage = 2
			}
		}
		return m, nil

	case historyMsg:
		var cmd tea.Cmd
		if msg.err == nil {
			m.history = msg.entries
			cmd = tea.Batch(m.setHistory(), m.setResume(), m.setEpisodes())
			// Start on Continue, unless the user has already begun something.
			if !m.historySeen && len(m.history) > 0 && m.view == viewSearch && !m.showHistory && m.search.Value() == "" {
				m.showResume = true
				m.search.Blur()
			}
			m.historySeen = true
		}
		return m, cmd

	case animeLoadedMsg:
		m.loading = false
		continuing := m.continuing
		m.continuing = false
		if msg.err != nil {
			m.errMsg = "Could not load anime: " + msg.err.Error()
			return m, nil
		}
		m.anime = msg.detail
		m.learn(msg.detail)
		m.view = viewAnime
		m.errMsg = ""
		m.episodes.ResetFilter()
		cmd := m.setEpisodes()
		m.episodes.Select(max(0, m.episodeIndex(m.prefEpisode)))
		m.status = ""
		if continuing {
			cmd = tea.Batch(cmd, m.continueEpisode())
		}
		return m, cmd

	case serversLoadedMsg:
		wasAutoNext := m.autoNextPending
		m.loading = false
		m.autoNextPending = false
		if msg.err != nil {
			if wasAutoNext {
				m.view = viewAnime
				if idx := m.episodeIndex(msg.episode.Number); idx >= 0 {
					m.episodes.Select(idx)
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
		} else if m.prefs.Lang != "" && m.groups.Has(m.prefs.Lang) {
			m.lang = m.prefs.Lang
		} else if m.groups.Has("sub") {
			m.lang = "sub"
		} else if m.groups.Has("dub") {
			m.lang = "dub"
		} else {
			m.lang = "sub"
		}
		m.applyServerDefaults()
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
			if cmd, ok := m.tryNextServer(); ok {
				return m, cmd
			}
			if len(m.tried) > 1 {
				msg.err = fmt.Errorf("all %d %s servers failed, last: %w", len(m.tried), m.lang, msg.err)
			}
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
		m.takeProgress()
		if msg.mode == "mpv" && unplayable(msg.err) {
			if cmd, ok := m.tryNextServer(); ok {
				return m, cmd
			}
		}
		if msg.err != nil {
			m.status = "Player exited: " + msg.err.Error()
			m.noteFallback()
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
			m.noteFallback()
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
			m.noteFallback()
			return m, loadHistoryCmd(m.cfg.Store)
		}
		srv, ok := m.selectedServer()
		if !ok {
			m.status = "Playback finished — cannot auto-next without a selected server"
			return m, loadHistoryCmd(m.cfg.Store)
		}

		// Keep language, server, auto-skip, watch-together and room, and start
		// the next episode without showing the server picker.
		m.episodes.Select(nextIdx)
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

	if m.editingName {
		switch keyStr {
		case "enter":
			if name := strings.TrimSpace(m.nameInput.Value()); name != "" {
				m.cfg.SyncplayName = name
				m.prefs.Name = name
				m.savePrefs()
			}
			m.editingName = false
			m.nameInput.Blur()
			return m, nil
		case "esc":
			m.editingName = false
			m.nameInput.Blur()
			return m, nil
		default:
			var cmd tea.Cmd
			m.nameInput, cmd = m.nameInput.Update(msg)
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

// ---- view helpers ----
