package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Entry is one watched episode row.
type Entry struct {
	Slug         string
	AnimeTitle   string
	Episode      int
	EpisodeTitle string
	Lang         string
	Server       string
	Position     float64
	Duration     float64
	UpdatedAt    int64
}

// Store is a tiny SQLite-backed history store.
type Store struct {
	db *sql.DB
	mu sync.Mutex
}

const schema = `
CREATE TABLE IF NOT EXISTS history (
	anime_slug    TEXT NOT NULL,
	episode       INTEGER NOT NULL,
	anime_title   TEXT NOT NULL DEFAULT '',
	episode_title TEXT NOT NULL DEFAULT '',
	lang          TEXT NOT NULL DEFAULT 'sub',
	server        TEXT NOT NULL DEFAULT '',
	position      REAL NOT NULL DEFAULT 0,
	duration      REAL NOT NULL DEFAULT 0,
	updated_at    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (anime_slug, episode)
);
CREATE INDEX IF NOT EXISTS idx_history_updated ON history(updated_at DESC);
`

// Open creates the database file and schema if needed.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("init history db: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Get returns one history row if present.
func (s *Store) Get(slug string, episode int) (Entry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row := s.db.QueryRow(`SELECT anime_slug, anime_title, episode, episode_title, lang, server, position, duration, updated_at
		FROM history WHERE anime_slug = ? AND episode = ?`, slug, episode)
	var e Entry
	err := row.Scan(&e.Slug, &e.AnimeTitle, &e.Episode, &e.EpisodeTitle, &e.Lang, &e.Server, &e.Position, &e.Duration, &e.UpdatedAt)
	if err == sql.ErrNoRows {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, err
	}
	return e, true, nil
}

// SaveMeta records episode/server/language selection without touching resume progress.
func (s *Store) SaveMeta(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Lang == "" {
		e.Lang = "sub"
	}
	_, err := s.db.Exec(`INSERT INTO history
		(anime_slug, anime_title, episode, episode_title, lang, server, position, duration, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, 0, ?)
		ON CONFLICT(anime_slug, episode) DO UPDATE SET
			anime_title = excluded.anime_title,
			episode_title = excluded.episode_title,
			lang = excluded.lang,
			server = excluded.server,
			updated_at = excluded.updated_at`,
		e.Slug, e.AnimeTitle, e.Episode, e.EpisodeTitle, e.Lang, e.Server, time.Now().Unix())
	return err
}

// SaveProgress upserts the row with playback position and duration.
func (s *Store) SaveProgress(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Lang == "" {
		e.Lang = "sub"
	}
	updated := e.UpdatedAt
	if updated == 0 {
		updated = time.Now().Unix()
	}
	_, err := s.db.Exec(`INSERT INTO history
		(anime_slug, anime_title, episode, episode_title, lang, server, position, duration, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(anime_slug, episode) DO UPDATE SET
			anime_title = excluded.anime_title,
			episode_title = excluded.episode_title,
			lang = excluded.lang,
			server = excluded.server,
			position = excluded.position,
			duration = excluded.duration,
			updated_at = excluded.updated_at`,
		e.Slug, e.AnimeTitle, e.Episode, e.EpisodeTitle, e.Lang, e.Server, e.Position, e.Duration, updated)
	return err
}

// Recent returns recently watched episodes, newest first.
func (s *Store) Recent(limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 50
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT anime_slug, anime_title, episode, episode_title, lang, server, position, duration, updated_at
		FROM history ORDER BY updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Entry, 0)
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Slug, &e.AnimeTitle, &e.Episode, &e.EpisodeTitle, &e.Lang, &e.Server, &e.Position, &e.Duration, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
