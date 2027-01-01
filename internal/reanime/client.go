package reanime

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	BaseURL   = "https://reanime.com.ro"
	UserAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"

	// megaplay.buzz player constants (e1-player.min.js).
	megaSourceKey      = "i?LMTAx0Q6,:}50U"
	megaSourceIV       = "W0;27ToaUpl_P%'c"
	megaCdnTokenSecret = "MpCdnT0k3n!9f2K#xQ7vL5mR8wN1pY4s"
	megaCdnTokenTTL    = 90
)

// Client talks to Re:ANIME and its embedded player hosts.
type Client struct {
	HTTP      *http.Client
	BaseURL   string
	UserAgent string
}

// NewClient returns a Client with sane defaults.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		BaseURL:   BaseURL,
		UserAgent: UserAgent,
	}
}

func (c *Client) ua() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return UserAgent
}

func (c *Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return BaseURL
}

func (c *Client) do(ctx context.Context, rawurl string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawurl, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.ua())
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 180 {
			snippet = snippet[:180]
		}
		return body, fmt.Errorf("GET %s: HTTP %d: %s", rawurl, resp.StatusCode, snippet)
	}
	return body, nil
}

func ajaxHeaders(referer string) map[string]string {
	return map[string]string{
		"Accept":           "application/json, text/javascript, */*; q=0.01",
		"Referer":          referer,
		"X-Requested-With": "XMLHttpRequest",
	}
}

func attr(tag, name string) string {
	re := regexp.MustCompile(`(?is)\b` + regexp.QuoteMeta(name) + `\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	m := re.FindStringSubmatch(tag)
	if m == nil {
		return ""
	}
	if m[1] != "" {
		return html.UnescapeString(m[1])
	}
	return html.UnescapeString(m[2])
}

var tagRE = regexp.MustCompile(`(?s)<[^>]*>`)

func cleanText(s string) string {
	s = tagRE.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

var synopsisRE = regexp.MustCompile(`(?is)<p\b[^>]*\bitemprop="description"[^>]*>(.*?)</p>`)

func parseSynopsis(page string) string {
	if m := synopsisRE.FindStringSubmatch(page); m != nil {
		return cleanText(m[1])
	}
	return ""
}

var previewRE = regexp.MustCompile(`(?is)<div\b[^>]*\bclass="desc\b[^"]*"[^>]*>(.*?)</div>`)

func parsePreview(fragment string) string {
	if m := previewRE.FindStringSubmatch(fragment); m != nil {
		return cleanText(m[1])
	}
	return ""
}

// Preview returns the short description from the site's hover popup. It is cut
// off by the site but is far smaller to fetch than the series page.
func (c *Client) Preview(ctx context.Context, id string) (string, error) {
	u := c.base() + "/ajax/anime/tooltip/" + url.PathEscape(id)
	body, err := c.do(ctx, u, ajaxHeaders(c.base()+"/filter"))
	if err != nil {
		return "", err
	}
	return parsePreview(string(body)), nil
}

func parseAnimeCards(page string) []Anime {
	reStart := regexp.MustCompile(`<div class="aitem\b`)
	locs := reStart.FindAllStringIndex(page, -1)
	hrefRE := regexp.MustCompile(`href="([^"]*/anime/([^"/?#]+))"`)
	titleRE := regexp.MustCompile(`(?s)<a\b[^>]*class="[^"]*\btitle\b[^"]*"[^>]*>(.*?)</a>`)
	imgRE := regexp.MustCompile(`(?s)<img\b[^>]*>`)
	ratingRE := regexp.MustCompile(`(?s)leading-none tabular-nums">\s*([^<]+?)\s*</span>`)
	subRE := regexp.MustCompile(`(?s)<span class="sub\b[^>]*>.*?(\d+)\s*</span>`)
	dubRE := regexp.MustCompile(`(?s)<span class="dub\b[^>]*>.*?(\d+)\s*</span>`)

	idRE := regexp.MustCompile(`class="favourite\b[^"]*"[^>]*\bdata-id="(\d+)"`)

	seen := make(map[string]bool)
	out := make([]Anime, 0)
	for i, loc := range locs {
		end := len(page)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		block := page[loc[0]:end]
		hm := hrefRE.FindStringSubmatch(block)
		if hm == nil {
			continue
		}
		slug := hm[2]
		if seen[slug] {
			continue
		}
		seen[slug] = true
		a := Anime{Slug: slug, Title: slug}
		if im := idRE.FindStringSubmatch(block); im != nil {
			a.ID = im[1]
		}
		if tm := titleRE.FindStringSubmatch(block); tm != nil {
			a.Title = cleanText(tm[1])
		}
		if im := imgRE.FindString(block); im != "" {
			if src := attr(im, "src"); src != "" {
				a.Image = src
			}
			if a.Title == slug || a.Title == "" {
				if alt := attr(im, "alt"); alt != "" {
					a.Title = alt
				}
			}
		}
		if rm := ratingRE.FindStringSubmatch(block); rm != nil {
			a.Rating = strings.TrimSpace(rm[1])
		}
		if sm := subRE.FindStringSubmatch(block); sm != nil {
			a.SubCount = sm[1]
		}
		if dm := dubRE.FindStringSubmatch(block); dm != nil {
			a.DubCount = dm[1]
		}
		out = append(out, a)
	}
	return out
}

var nextPageRE = regexp.MustCompile(`(?i)<a\b[^>]*\brel="next"`)

// Search returns one page (from 1) of browse results when keyword is empty,
// otherwise of search results, and reports whether another page follows.
func (c *Client) Search(ctx context.Context, keyword string, page int) ([]Anime, bool, error) {
	q := url.Values{}
	if strings.TrimSpace(keyword) != "" {
		q.Set("keyword", keyword)
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	u := c.base() + "/filter"
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	body, err := c.do(ctx, u, nil)
	if err != nil {
		return nil, false, err
	}
	return parseAnimeCards(string(body)), nextPageRE.Match(body), nil
}

// Image downloads a poster.
func (c *Client) Image(ctx context.Context, url string) ([]byte, error) {
	return c.do(ctx, url, map[string]string{"Accept": "image/webp,image/*", "Referer": c.base() + "/"})
}

func parseEpisodes(page, slug string) []Episode {
	re := regexp.MustCompile(`(?is)<a\b[^>]*href="([^"]*/watch/` + regexp.QuoteMeta(slug) + `/ep-(\d+))"[^>]*>(.*?)</a>`)
	spanTitleRE := regexp.MustCompile(`(?s)<span[^>]*class="[^"]*d-title[^"]*"[^>]*>(.*?)</span>`)
	liTitleRE := regexp.MustCompile(`(?is)<li\b[^>]*\btitle="([^"]*)"[^>]*>\s*$`)

	byNum := make(map[int]Episode)
	for _, m := range re.FindAllStringSubmatchIndex(page, -1) {
		full := page[m[0]:m[1]]
		gt := strings.Index(full, ">")
		if gt < 0 {
			continue
		}
		tag := full[:gt+1]
		inner := page[m[6]:m[7]]
		token := attr(tag, "data-ids")
		if token == "" {
			continue
		}
		numStr := page[m[4]:m[5]]
		num, err := strconv.Atoi(numStr)
		if err != nil || num <= 0 {
			continue
		}
		if _, exists := byNum[num]; exists {
			continue
		}
		ep := Episode{
			Number: num,
			ID:     attr(tag, "data-id"),
			Token:  token,
			HasSub: attr(tag, "data-sub") != "0",
			HasDub: attr(tag, "data-dub") != "0",
		}
		if tm := spanTitleRE.FindStringSubmatch(inner); tm != nil {
			ep.Title = cleanText(tm[1])
		}
		if ep.Title == "" {
			// Fall back to the enclosing <li title="..."> when the span is absent.
			prefix := page[max(0, m[0]-400):m[0]]
			if lm := liTitleRE.FindStringSubmatch(prefix); lm != nil {
				ep.Title = html.UnescapeString(lm[1])
			}
		}
		byNum[num] = ep
	}
	eps := make([]Episode, 0, len(byNum))
	for _, ep := range byNum {
		eps = append(eps, ep)
	}
	sort.Slice(eps, func(i, j int) bool { return eps[i].Number < eps[j].Number })
	return eps
}

func seriesTitle(page string) string {
	h1 := regexp.MustCompile(`(?is)<h1[^>]*\bitemprop="name"[^>]*>(.*?)</h1>`)
	if m := h1.FindStringSubmatch(page); m != nil {
		if t := cleanText(m[1]); t != "" {
			return t
		}
	}
	og := regexp.MustCompile(`(?is)<meta\b[^>]*\bproperty="og:title"[^>]*\bcontent="([^"]*)"`)
	if m := og.FindStringSubmatch(page); m != nil {
		return html.UnescapeString(m[1])
	}
	return ""
}

// AnimeDetails loads a series page and returns its title and episode list.
func (c *Client) AnimeDetails(ctx context.Context, slug string) (*AnimeDetail, error) {
	u := c.base() + "/anime/" + url.PathEscape(slug)
	body, err := c.do(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	page := string(body)
	title := seriesTitle(page)
	if title == "" {
		title = slug
	}
	d := &AnimeDetail{Slug: slug, Title: title, Synopsis: parseSynopsis(page), Episodes: parseEpisodes(page, slug)}
	imgRE := regexp.MustCompile(`(?is)<meta\b[^>]*\bproperty="og:image"[^>]*\bcontent="([^"]*)"`)
	if m := imgRE.FindStringSubmatch(page); m != nil {
		d.Image = html.UnescapeString(m[1])
	}
	return d, nil
}

// EpisodeFromWatch resolves the episode token from a watch URL. It mirrors the
// plugin's fallback through /ajax/episode/list if the watch page lacks the link.
func (c *Client) EpisodeFromWatch(ctx context.Context, watchURL, slug string, epNum int) (Episode, error) {
	body, err := c.do(ctx, watchURL, nil)
	if err != nil {
		return Episode{}, err
	}
	page := string(body)
	for _, ep := range parseEpisodes(page, slug) {
		if ep.Number == epNum {
			return ep, nil
		}
	}

	mainRE := regexp.MustCompile(`(?is)<main[^>]*\bid="watch-main"[^>]*\bdata-id="(\d+)"`)
	m := mainRE.FindStringSubmatch(page)
	if m == nil {
		return Episode{}, fmt.Errorf("episode %d token not found on watch page", epNum)
	}
	api := c.base() + "/ajax/episode/list/" + m[1]
	epBody, err := c.do(ctx, api, ajaxHeaders(watchURL))
	if err != nil {
		return Episode{}, err
	}
	var resp struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(epBody, &resp); err != nil {
		return Episode{}, fmt.Errorf("episode list JSON: %w", err)
	}
	for _, ep := range parseEpisodes(resp.Result, slug) {
		if ep.Number == epNum {
			return ep, nil
		}
	}
	return Episode{}, fmt.Errorf("episode %d token not found in episode list", epNum)
}

func parseServerGroups(serverHTML string) ServerGroups {
	parseLang := func(lang string) []Server {
		re := regexp.MustCompile(`(?is)<div[^>]*class="[^"]*server-items[^"]*"[^>]*data-type="` + lang + `"[^>]*>(.*?)</div>`)
		group := ""
		if m := re.FindStringSubmatch(serverHTML); m != nil {
			group = m[1]
		}
		if group == "" {
			// Some layouts put data-type before class.
			re2 := regexp.MustCompile(`(?is)<div[^>]*\bdata-type="` + lang + `"[^>]*class="[^"]*server-items[^"]*"[^>]*>(.*?)</div>`)
			if m := re2.FindStringSubmatch(serverHTML); m != nil {
				group = m[1]
			}
		}
		servers := make([]Server, 0)
		liRE := regexp.MustCompile(`(?is)<li\b[^>]*>`)
		nameRE := regexp.MustCompile(`(?is)\bSwitch to (.+?) server\b`)
		for _, tag := range liRE.FindAllString(group, -1) {
			id := attr(tag, "data-link-id")
			if id == "" {
				continue
			}
			aria := attr(tag, "aria-label")
			name := ""
			if m := nameRE.FindStringSubmatch(aria); m != nil {
				name = cleanText(m[1])
			}
			if name == "" {
				continue
			}
			servers = append(servers, Server{ID: id, Name: name})
		}
		return servers
	}
	return ServerGroups{Sub: parseLang("sub"), Dub: parseLang("dub")}
}

// ServerGroups fetches the available servers for an episode token.
func (c *Client) ServerGroups(ctx context.Context, token, watchURL string) (ServerGroups, error) {
	u := c.base() + "/ajax/server/list?servers=" + url.QueryEscape(token)
	body, err := c.do(ctx, u, ajaxHeaders(watchURL))
	if err != nil {
		return ServerGroups{}, err
	}
	var resp struct {
		Status  int    `json:"status"`
		Result  string `json:"result"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return ServerGroups{}, fmt.Errorf("server list JSON: %w", err)
	}
	if resp.Status != 200 {
		msg := resp.Message
		if msg == "" {
			msg = fmt.Sprintf("status %d", resp.Status)
		}
		return ServerGroups{}, fmt.Errorf("server list: %s", msg)
	}
	return parseServerGroups(resp.Result), nil
}

// ResolveServer turns a server link id into the embed URL.
func (c *Client) ResolveServer(ctx context.Context, linkID, watchURL string) (string, error) {
	u := c.base() + "/ajax/server?get=" + url.QueryEscape(linkID)
	body, err := c.do(ctx, u, ajaxHeaders(watchURL))
	if err != nil {
		return "", err
	}
	var resp struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		Result  struct {
			URL      string          `json:"url"`
			SkipData json.RawMessage `json:"skip_data"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("server JSON: %w", err)
	}
	if resp.Status != 200 {
		msg := resp.Message
		if msg == "" {
			msg = fmt.Sprintf("status %d", resp.Status)
		}
		return "", fmt.Errorf("server resolve: %s", msg)
	}
	if resp.Result.URL == "" {
		return "", errors.New("server response has no embed URL")
	}
	return resp.Result.URL, nil
}

// SelectServer picks the requested server name, or a sensible default.
func SelectServer(servers []Server, requested string) (Server, error) {
	if len(servers) == 0 {
		return Server{}, errors.New("no servers available")
	}
	if requested != "" {
		for _, s := range servers {
			if strings.EqualFold(s.Name, requested) {
				return s, nil
			}
		}
		names := make([]string, 0, len(servers))
		for _, s := range servers {
			names = append(names, s.Name)
		}
		return Server{}, fmt.Errorf("server %q not available; choose one of: %s", requested, strings.Join(names, ", "))
	}
	// Prefer Vidstream servers: they carry the site's skip timings.
	for _, want := range []string{"Vidstream-2", "Vidstream-1", "Hoshi", "HD"} {
		for _, s := range servers {
			if strings.EqualFold(s.Name, want) {
				return s, nil
			}
		}
	}
	return servers[0], nil
}

func finalizeSubtitles(subs []Subtitle) []Subtitle {
	if len(subs) == 0 {
		return nil
	}
	for _, s := range subs {
		if s.Default {
			return subs
		}
	}
	// Prefer English when the player did not mark a default track.
	for i := range subs {
		if strings.Contains(strings.ToLower(subs[i].Label), "english") {
			subs[i].Default = true
			return subs
		}
	}
	subs[0].Default = true
	return subs
}

// ResolveMedia resolves an embed URL to a direct playable stream.
func (c *Client) ResolveMedia(ctx context.Context, embedURL, lang, watchURL string) (*Media, error) {
	embedURL = strings.TrimSpace(embedURL)
	lower := strings.ToLower(embedURL)
	switch {
	case strings.Contains(lower, "megavid.buzz"):
		return c.resolveMegavid(ctx, embedURL, watchURL)
	case strings.Contains(lower, "megaplay.buzz"):
		return c.resolveMegaplay(ctx, embedURL, lang, watchURL)
	case strings.Contains(lower, "play.anihoshi.tv"):
		return c.resolveHoshi(ctx, embedURL, lang, watchURL)
	}
	if u, err := url.Parse(embedURL); err == nil {
		switch strings.ToLower(extOf(u.Path)) {
		case ".mp4", ".m3u8", ".webm", ".mkv":
			return &Media{
				URL:      embedURL,
				Referer:  watchURL,
				HLS:      strings.HasSuffix(strings.ToLower(u.Path), ".m3u8"),
				EmbedURL: embedURL,
				WatchURL: watchURL,
				Lang:     lang,
				Type:     "direct",
			}, nil
		}
	}
	return nil, fmt.Errorf("unsupported embed host: %s", embedURL)
}

func extOf(p string) string {
	i := strings.LastIndex(p, ".")
	if i < 0 {
		return ""
	}
	return p[i:]
}

func originURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return raw
	}
	return u.Scheme + "://" + u.Host + "/"
}

func isHLS(u string) bool {
	parsed, err := url.Parse(u)
	if err == nil {
		if strings.HasSuffix(strings.ToLower(parsed.Path), ".m3u8") {
			return true
		}
	}
	return strings.Contains(strings.ToLower(u), ".m3u8")
}

type megavidTrack struct {
	File  string `json:"file"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type megavidSource struct {
	Status   string            `json:"status"`
	Source   string            `json:"source"`
	Type     string            `json:"type"`
	Tracks   []megavidTrack    `json:"tracks"`
	Chapters []json.RawMessage `json:"chapters"`
	Message  string            `json:"message"`
}

func (c *Client) resolveMegavid(ctx context.Context, embedURL, watchURL string) (*Media, error) {
	sourceURL := strings.TrimRight(embedURL, "/") + "/source"
	fetch := func(u string) (*megavidSource, error) {
		body, err := c.do(ctx, u, map[string]string{
			"Accept":  "application/json",
			"Referer": embedURL,
		})
		if err != nil {
			return nil, err
		}
		var src megavidSource
		if err := json.Unmarshal(body, &src); err != nil {
			return nil, fmt.Errorf("megavid source JSON: %w", err)
		}
		return &src, nil
	}

	src, err := fetch(sourceURL)
	if err != nil || src.Status != "ok" || src.Source == "" {
		// Fall back to the embed page's player-payload sourceUrl.
		pageBody, pageErr := c.do(ctx, embedURL, map[string]string{"Referer": watchURL})
		if pageErr != nil {
			if err != nil {
				return nil, err
			}
			return nil, pageErr
		}
		payloadRE := regexp.MustCompile(`(?is)<script[^>]*\bid="player-payload"[^>]*>(.*?)</script>`)
		m := payloadRE.FindSubmatch(pageBody)
		if m == nil {
			if err != nil {
				return nil, err
			}
			if src != nil && src.Message != "" {
				return nil, fmt.Errorf("megavid: %s", src.Message)
			}
			return nil, errors.New("megavid: player payload not found")
		}
		var payload struct {
			SourceURL string `json:"sourceUrl"`
		}
		if err := json.Unmarshal(m[1], &payload); err != nil {
			return nil, fmt.Errorf("megavid player payload JSON: %w", err)
		}
		if payload.SourceURL == "" {
			return nil, errors.New("megavid: player payload has no sourceUrl")
		}
		base, _ := url.Parse(embedURL)
		ref, err := url.Parse(payload.SourceURL)
		if err != nil {
			return nil, fmt.Errorf("megavid sourceUrl: %w", err)
		}
		resolved := base.ResolveReference(ref).String()
		src, err = fetch(resolved)
		if err != nil {
			return nil, err
		}
	}
	if src.Status != "ok" || src.Source == "" {
		msg := src.Message
		if msg == "" {
			msg = src.Status
		}
		return nil, fmt.Errorf("megavid did not return a playable source: %s", msg)
	}
	if _, err := url.ParseRequestURI(src.Source); err != nil {
		return nil, fmt.Errorf("megavid returned invalid source URL: %w", err)
	}
	media := &Media{
		URL:      src.Source,
		Referer:  embedURL,
		HLS:      isHLS(src.Source),
		EmbedURL: embedURL,
		WatchURL: watchURL,
		Type:     src.Type,
	}
	for _, t := range src.Tracks {
		if t.File == "" {
			continue
		}
		if strings.EqualFold(t.Kind, "thumbnails") {
			continue
		}
		label := cleanText(t.Label)
		if label == "" {
			label = "English"
		}
		media.Subtitles = append(media.Subtitles, Subtitle{Label: label, URL: t.File, Default: false})
	}
	media.Subtitles = finalizeSubtitles(media.Subtitles)
	return media, nil
}

type megaTrack struct {
	File    string `json:"file"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	Default bool   `json:"default"`
}

type megaSegment struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type megaGetSources struct {
	Tracks  []megaTrack     `json:"tracks"`
	Intro   *megaSegment    `json:"intro"`
	Outro   *megaSegment    `json:"outro"`
	Server  json.RawMessage `json:"server"`
	Image   string          `json:"image"`
	Enc     string          `json:"enc"`
	Sources []struct {
		File  string `json:"file"`
		Type  string `json:"type"`
		Label string `json:"label"`
	} `json:"sources"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

func decryptMegaSources(enc string) ([]byte, error) {
	enc = strings.TrimSpace(enc)
	enc = strings.TrimRight(enc, "=")
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		// Tolerate standard base64 too.
		raw, err = base64.RawStdEncoding.DecodeString(enc)
		if err != nil {
			return nil, fmt.Errorf("base64 decode: %w", err)
		}
	}
	key := make([]byte, 32)
	copy(key, []byte(megaSourceKey))
	iv := make([]byte, 16)
	copy(iv, []byte(megaSourceIV))
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return nil, errors.New("encrypted payload has invalid length")
	}
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, raw)
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(out) {
		return nil, errors.New("invalid padding in encrypted payload")
	}
	for _, b := range out[len(out)-pad:] {
		if int(b) != pad {
			return nil, errors.New("invalid padding in encrypted payload")
		}
	}
	return out[:len(out)-pad], nil
}

func (c *Client) megaplaySources(ctx context.Context, dataID, embedURL string) (*megaGetSources, error) {
	u := "https://megaplay.buzz/stream/getSources?id=" + url.QueryEscape(dataID) + "&platform=OTHER&st=other"
	body, err := c.do(ctx, u, map[string]string{
		"Accept":           "application/json, text/javascript, */*; q=0.01",
		"Referer":          embedURL,
		"X-Requested-With": "XMLHttpRequest",
	})
	if err != nil {
		return nil, err
	}
	var gs megaGetSources
	if err := json.Unmarshal(body, &gs); err != nil {
		return nil, fmt.Errorf("megaplay getSources JSON: %w", err)
	}
	if gs.Error != "" {
		return nil, fmt.Errorf("megaplay: %s", gs.Error)
	}
	if gs.Message != "" && gs.Enc == "" && len(gs.Sources) == 0 {
		return nil, fmt.Errorf("megaplay: %s", gs.Message)
	}
	return &gs, nil
}

func megaplayFile(gs *megaGetSources) (string, error) {
	if gs.Enc != "" {
		plain, err := decryptMegaSources(gs.Enc)
		if err != nil {
			return "", fmt.Errorf("megaplay decrypt: %w", err)
		}
		var payload struct {
			File string `json:"file"`
		}
		if err := json.Unmarshal(plain, &payload); err != nil {
			return "", fmt.Errorf("megaplay decrypted payload JSON: %w", err)
		}
		if payload.File == "" {
			return "", errors.New("megaplay decrypted payload has no file")
		}
		return payload.File, nil
	}
	for _, s := range gs.Sources {
		if s.File != "" {
			return s.File, nil
		}
	}
	return "", errors.New("megaplay returned no sources")
}

var megaCdnPathRE = regexp.MustCompile(`/([a-fA-F0-9]{32})/([a-fA-F0-9]{32})`)

func maybeAttachMegaCdnToken(file string, enabled bool) string {
	if !enabled || file == "" {
		return file
	}
	if strings.Contains(file, "token=") {
		return file
	}
	m := megaCdnPathRE.FindStringSubmatch(file)
	if m == nil {
		return file
	}
	key := strings.ToLower(m[1]) + "/" + strings.ToLower(m[2])
	exp := time.Now().Unix() + megaCdnTokenTTL
	msg := strconv.FormatInt(exp, 10) + "|" + key
	mac := hmac.New(sha256.New, []byte(megaCdnTokenSecret))
	mac.Write([]byte(msg))
	sig := mac.Sum(nil)
	token := base64.RawURLEncoding.EncodeToString([]byte(msg)) + "." + base64.RawURLEncoding.EncodeToString(sig)
	sep := "?"
	if strings.Contains(file, "?") {
		sep = "&"
	}
	return file + sep + "token=" + url.QueryEscape(token)
}

func withAudioType(file, lang string) string {
	lang = strings.ToLower(lang)
	if lang != "sub" && lang != "dub" {
		return file
	}
	if !strings.Contains(file, "/master.m3u8") {
		return file
	}
	u, err := url.Parse(file)
	if err != nil {
		return file
	}
	q := u.Query()
	if q.Has("t") {
		return file
	}
	q.Set("t", lang)
	u.RawQuery = q.Encode()
	return u.String()
}

func (c *Client) resolveMegaplay(ctx context.Context, embedURL, lang, watchURL string) (*Media, error) {
	pageBody, err := c.do(ctx, embedURL, map[string]string{"Referer": watchURL})
	if err != nil {
		return nil, err
	}
	page := string(pageBody)
	dataID := ""
	if m := regexp.MustCompile(`(?is)\bdata-id="(\d+)"`).FindStringSubmatch(page); m != nil {
		dataID = m[1]
	}
	if dataID == "" {
		return nil, errors.New("megaplay: data-id not found on embed page")
	}
	// Language can come from the page settings, the URL path, or our argument.
	pageLang := lang
	if m := regexp.MustCompile(`(?is)\btype\s*:\s*['"]([^'"]+)['"]`).FindStringSubmatch(page); m != nil {
		if m[1] == "sub" || m[1] == "dub" {
			pageLang = m[1]
		}
	}
	if pageLang == "" {
		if strings.HasSuffix(strings.TrimRight(embedURL, "/"), "/dub") {
			pageLang = "dub"
		} else {
			pageLang = "sub"
		}
	}
	cdnEnabled := regexp.MustCompile(`(?is)\bcdnTokenEnable\s*:\s*(?:true|!0|1|["']1["']|["']true["'])`).MatchString(page)

	gs, err := c.megaplaySources(ctx, dataID, embedURL)
	if err != nil {
		return nil, err
	}
	file, err := megaplayFile(gs)
	if err != nil {
		return nil, err
	}
	file = withAudioType(file, pageLang)
	file = maybeAttachMegaCdnToken(file, cdnEnabled)

	media := &Media{
		URL:      file,
		Referer:  originURL(embedURL),
		HLS:      isHLS(file),
		EmbedURL: embedURL,
		WatchURL: watchURL,
		Lang:     pageLang,
		Type:     "hls",
	}
	if gs.Intro != nil && gs.Intro.End > gs.Intro.Start {
		media.Skip.Intro = &Segment{Start: gs.Intro.Start, End: gs.Intro.End}
	}
	if gs.Outro != nil && gs.Outro.End > gs.Outro.Start {
		media.Skip.Outro = &Segment{Start: gs.Outro.Start, End: gs.Outro.End}
	}
	for _, t := range gs.Tracks {
		if t.File == "" {
			continue
		}
		if strings.EqualFold(t.Kind, "thumbnails") {
			continue
		}
		label := cleanText(t.Label)
		if label == "" {
			label = "English"
		}
		media.Subtitles = append(media.Subtitles, Subtitle{
			Label:   label,
			URL:     t.File,
			Default: t.Default,
		})
	}
	media.Subtitles = finalizeSubtitles(media.Subtitles)
	return media, nil
}

type hoshiPart struct {
	URL      string  `json:"url"`
	Duration float64 `json:"duration"`
}

type hoshiProvider struct {
	Type  string      `json:"type"`
	Parts []hoshiPart `json:"parts"`
}

type hoshiAudio struct {
	Audio     string          `json:"audio"`
	Duration  float64         `json:"duration"`
	Providers []hoshiProvider `json:"providers"`
	Subtitles []struct {
		Label   string `json:"label"`
		URL     string `json:"url"`
		Default bool   `json:"default"`
	} `json:"subtitles"`
	Skip map[string][]float64 `json:"skip"`
}

type hoshiSource struct {
	OK     bool                  `json:"ok"`
	Audios map[string]hoshiAudio `json:"audios"`
}

func (c *Client) resolveHoshi(ctx context.Context, embedURL, lang, watchURL string) (*Media, error) {
	pageBody, err := c.do(ctx, embedURL, map[string]string{"Referer": watchURL})
	if err != nil {
		return nil, err
	}
	m := regexp.MustCompile(`(?is)\bsourceUrl\s*:\s*"((?:\\.|[^"])*)"`).FindSubmatch(pageBody)
	if m == nil {
		return nil, errors.New("hoshi: sourceUrl not found on embed page")
	}
	quoted := `"` + string(m[1]) + `"`
	rawURL, err := strconv.Unquote(quoted)
	if err != nil {
		rawURL = strings.ReplaceAll(string(m[1]), `\/`, `/`)
		rawURL = strings.ReplaceAll(rawURL, `\u0026`, "&")
	}
	base, _ := url.Parse(embedURL)
	ref, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("hoshi sourceUrl: %w", err)
	}
	sourceURL := base.ResolveReference(ref).String()
	body, err := c.do(ctx, sourceURL, map[string]string{
		"Accept":  "application/json",
		"Referer": embedURL,
	})
	if err != nil {
		return nil, err
	}
	var src hoshiSource
	if err := json.Unmarshal(body, &src); err != nil {
		return nil, fmt.Errorf("hoshi source JSON: %w", err)
	}
	if !src.OK || len(src.Audios) == 0 {
		return nil, errors.New("hoshi: source response not ok")
	}
	chosenLang := strings.ToLower(lang)
	audio, ok := src.Audios[chosenLang]
	if !ok {
		for k, v := range src.Audios {
			chosenLang = k
			audio = v
			break
		}
	}
	var mediaURL string
	for _, p := range audio.Providers {
		for _, part := range p.Parts {
			if part.URL != "" {
				mediaURL = part.URL
				break
			}
		}
		if mediaURL != "" {
			break
		}
	}
	if mediaURL == "" {
		return nil, errors.New("hoshi: no media URL in source")
	}
	media := &Media{
		URL:      mediaURL,
		Referer:  embedURL,
		HLS:      isHLS(mediaURL),
		Duration: audio.Duration,
		EmbedURL: embedURL,
		WatchURL: watchURL,
		Lang:     chosenLang,
		Type:     "mp4",
	}
	for _, seg := range []struct {
		name string
		dst  **Segment
	}{{"intro", &media.Skip.Intro}, {"outro", &media.Skip.Outro}} {
		if r, ok := audio.Skip[seg.name]; ok && len(r) >= 2 && r[1] > r[0] {
			*seg.dst = &Segment{Start: r[0], End: r[1]}
		}
	}
	for _, s := range audio.Subtitles {
		if s.URL == "" {
			continue
		}
		label := cleanText(s.Label)
		if label == "" {
			label = "English"
		}
		media.Subtitles = append(media.Subtitles, Subtitle{Label: label, URL: s.URL, Default: s.Default})
	}
	media.Subtitles = finalizeSubtitles(media.Subtitles)
	return media, nil
}

// ResolveWatch resolves a full watch URL end-to-end (used by the resolve CLI).
func (c *Client) ResolveWatch(ctx context.Context, watchURL, lang, serverName string) (*Media, error) {
	u, err := url.Parse(watchURL)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "watch" {
		return nil, fmt.Errorf("not a Re:ANIME watch URL: %s", watchURL)
	}
	slug := parts[1]
	epNum := 1
	if len(parts) >= 3 && strings.HasPrefix(parts[2], "ep-") {
		n, err := strconv.Atoi(strings.TrimPrefix(parts[2], "ep-"))
		if err == nil && n > 0 {
			epNum = n
		}
	}
	canonical := fmt.Sprintf("%s/watch/%s/ep-%d", c.base(), slug, epNum)
	ep, err := c.EpisodeFromWatch(ctx, canonical, slug, epNum)
	if err != nil {
		return nil, err
	}
	groups, err := c.ServerGroups(ctx, ep.Token, canonical)
	if err != nil {
		return nil, err
	}
	lang = strings.ToLower(lang)
	if lang != "dub" {
		lang = "sub"
	}
	servers := groups.For(lang)
	if len(servers) == 0 {
		other := "sub"
		if lang == "sub" {
			other = "dub"
		}
		if len(groups.For(other)) > 0 {
			return nil, fmt.Errorf("no %s servers available; try --lang %s", lang, other)
		}
		return nil, fmt.Errorf("no servers available for episode %d", epNum)
	}
	srv, err := SelectServer(servers, serverName)
	if err != nil {
		return nil, err
	}
	embed, err := c.ResolveServer(ctx, srv.ID, canonical)
	if err != nil {
		return nil, err
	}
	media, err := c.ResolveMedia(ctx, embed, lang, canonical)
	if err != nil {
		return nil, err
	}
	media.Server = srv.Name
	media.Lang = lang
	media.WatchURL = canonical
	media.Subtitles = finalizeSubtitles(media.Subtitles)
	return media, nil
}
