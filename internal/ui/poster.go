package ui

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/graphics"
	"aniyoru/internal/reanime"
)

// The poster sits at the top of the search details pane. Bubble Tea only knows
// about text, so blank rows are left for it and the image is sent at the end of
// the last line, after those rows have been drawn.

// posterTop is the first screen row inside the panel, counted from 0: header,
// gap, search line and border come before it.
const posterTop = 4

type posterTickMsg struct{ key string }

type posterMsg struct {
	key string
	poster
}

// poster is an encoded image and its width in pixels.
type poster struct {
	data  string
	width int
}

// posterSize is the space reserved for the poster, zero when there is none.
func (m *Model) posterSize() (cols, rows int) {
	_, side := m.panes()
	// Just over half the pane, leaving room for the title and description.
	rows = min(32, m.panelRows()*55/100)
	if !m.cfg.Graphics.Supported() || side == 0 || rows < 6 {
		return 0, 0
	}
	return textWidth(side), rows
}

// posterKey identifies the poster wanted now, empty when none is.
func (m *Model) posterKey() string {
	cols, rows := m.posterSize()
	slug := m.selectedResult()
	if rows == 0 || slug == "" {
		return ""
	}
	return fmt.Sprintf("%s %dx%d", slug, cols, rows)
}

// wantPoster schedules a download once the selection rests on an anime.
func (m *Model) wantPoster() tea.Cmd {
	key := m.posterKey()
	if key == m.posterWanted {
		return nil
	}
	m.posterWanted = key
	if _, known := m.posters[key]; known || key == "" {
		return nil
	}
	return tea.Tick(searchDelay, func(time.Time) tea.Msg { return posterTickMsg{key: key} })
}

func (m *Model) loadPoster(key string) tea.Cmd {
	i := m.results.Index()
	if key != m.posterKey() || m.searchResults[i].Image == "" {
		return nil
	}
	cols, rows := m.posterSize()
	return loadPosterCmd(m.cfg.Client, m.cfg.Graphics, key, m.searchResults[i].Image, cols, rows)
}

func loadPosterCmd(client *reanime.Client, term graphics.Terminal, key, url string, cols, rows int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		file, err := client.Image(ctx, url)
		if err != nil {
			return nil // the poster is optional
		}
		data, width, err := graphics.Encode(file, cols*term.CellW, rows*term.CellH)
		if err != nil {
			return nil
		}
		return posterMsg{key: key, poster: poster{data: data, width: width}}
	}
}

// invisible is a colour set and immediately reset: it shows nothing, but makes a
// line differ, which is what makes Bubble Tea redraw it.
func invisible(parts ...string) string {
	h := fnv.New32a()
	for _, p := range parts {
		_, _ = h.Write([]byte(p))
	}
	v := h.Sum32()
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[0m", byte(v>>16), byte(v>>8), byte(v))
}

// withPoster adds the selected anime's poster to a drawn screen.
func (m *Model) withPoster(screen string) string {
	key := m.posterKey()
	img := m.posters[key]
	if img.data == "" || m.loading {
		return screen
	}
	cols, rows := m.posterSize()
	lines := strings.Split(screen, "\n")
	if len(lines) <= posterTop+rows {
		return screen
	}
	// Mark the rows under the image so that they are rewritten, erasing it,
	// when it changes or goes away.
	for i := posterTop; i < posterTop+rows; i++ {
		lines[i] += invisible(key)
	}
	// Redraw the image whenever one of those rows is redrawn. Cursor save,
	// move, draw, restore.
	main, _ := m.panes()
	cell := m.cfg.Graphics.CellW
	indent := max(0, cols*cell-img.width) / 2 / cell // centre it in the pane
	lines[len(lines)-1] += invisible(lines[posterTop:posterTop+rows]...) +
		fmt.Sprintf("\x1b7\x1b[%d;%dH%s\x1b8", posterTop+1, main+3+indent, img.data)
	return strings.Join(lines, "\n")
}
