package reanime

// Anime is a search / browse result card.
type Anime struct {
	ID       string // numeric site ID, used for the hover preview
	Slug     string
	Title    string
	Image    string
	Rating   string
	SubCount string
	DubCount string
}

// Episode is one entry in a series' episode list.
type Episode struct {
	Number int
	Title  string
	ID     string
	Token  string
	HasSub bool
	HasDub bool
}

// AnimeDetail is the series page with its episode list.
type AnimeDetail struct {
	Slug     string
	Title    string
	Image    string
	Synopsis string
	Episodes []Episode
}

// Server is a streaming server option for an episode.
type Server struct {
	ID   string
	Name string
}

// ServerGroups holds the sub and dub server lists for an episode.
type ServerGroups struct {
	Sub []Server
	Dub []Server
}

// For returns the servers available for a language ("sub" or "dub").
func (g ServerGroups) For(lang string) []Server {
	if lang == "dub" {
		return g.Dub
	}
	return g.Sub
}

// Has reports whether the language has at least one server.
func (g ServerGroups) Has(lang string) bool {
	return len(g.For(lang)) > 0
}

// Segment is a time range in seconds.
type Segment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Skip holds the intro/outro ranges exposed by the player.
type Skip struct {
	Intro *Segment `json:"intro,omitempty"`
	Outro *Segment `json:"outro,omitempty"`
}

// Empty reports whether there are no usable skip segments.
func (s Skip) Empty() bool {
	return s.Intro == nil && s.Outro == nil
}

// Subtitle is an external subtitle track.
type Subtitle struct {
	Label   string `json:"label"`
	URL     string `json:"url"`
	Default bool   `json:"default,omitempty"`
}

// Media is a resolved, playable stream.
type Media struct {
	URL       string     `json:"url"`
	Referer   string     `json:"referer"`
	HLS       bool       `json:"hls"`
	Subtitles []Subtitle `json:"subtitles,omitempty"`
	Skip      Skip       `json:"skip"`
	Duration  float64    `json:"duration,omitempty"`
	EmbedURL  string     `json:"embed_url,omitempty"`
	WatchURL  string     `json:"watch_url,omitempty"`
	Server    string     `json:"server,omitempty"`
	Lang      string     `json:"lang,omitempty"`
	Type      string     `json:"type,omitempty"`
}
