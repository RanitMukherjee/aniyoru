package ui

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/player"
	"aniyoru/internal/reanime"
	"aniyoru/internal/store"
)

func loadBrowseCmd(c *reanime.Client, keyword string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		items, more, err := c.Search(ctx, keyword, 1)
		return browseMsg{items: items, keyword: keyword, err: err, more: more}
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
