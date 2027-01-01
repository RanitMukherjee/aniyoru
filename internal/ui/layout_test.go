package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"aniyoru/internal/reanime"
)

// Every screen must fit the terminal, including with long and wide titles.
func TestScreensFitTheTerminal(t *testing.T) {
	long := strings.Repeat("Re:ゼロから始める異世界生活 ", 6)
	for _, size := range [][2]int{{60, 20}, {95, 24}, {96, 30}, {160, 45}} {
		m := New(Config{SyncplayHost: "syncplay.pl", SyncplayPort: "8999", SyncplayName: "me"})
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.anime = &reanime.AnimeDetail{Slug: "s", Title: long}
		for n := 1; n <= 60; n++ {
			m.anime.Episodes = append(m.anime.Episodes, reanime.Episode{Number: n, Title: long, HasSub: true})
			m.searchResults = append(m.searchResults, reanime.Anime{Title: long, Rating: "8.5", SubCount: "12"})
		}
		m.setResults()
		m.setEpisodes()
		m.groups = reanime.ServerGroups{Sub: []reanime.Server{{Name: "Vidstream-2"}, {Name: "HD"}}}
		m.lang, m.together, m.room = "sub", true, "a-very-long-room-name-for-testing-ep1"
		for _, v := range []viewState{viewSearch, viewAnime, viewServers} {
			m.view = v
			out := m.View()
			name := fmt.Sprintf("view %d at %dx%d", v, size[0], size[1])
			if h := lipgloss.Height(out); h > size[1] {
				t.Errorf("%s: height %d", name, h)
			}
			if w := lipgloss.Width(out); w > size[0] {
				t.Errorf("%s: width %d", name, w)
			}
		}
	}
}
