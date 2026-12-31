package player

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"aniyoru/internal/reanime"
)

func containsArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func TestBuildMPVArgs(t *testing.T) {
	media := &reanime.Media{
		URL:     "https://cdn.example/master.m3u8",
		Referer: "https://megaplay.buzz/",
		Skip: reanime.Skip{
			Intro: &reanime.Segment{Start: 93, End: 182},
			Outro: &reanime.Segment{Start: 1330, End: 1420},
		},
	}
	o := PlayOptions{
		Media:      media,
		Subtitles:  []SubtitleFile{{Label: "English", Path: "/tmp/en.vtt"}},
		SkipScript: "/tmp/aniyoru_skip.lua",
		AutoSkip:   true,
		WatchURL:   "https://reanime.com.ro/watch/slug/ep-2",
		Lang:       "sub",
		Server:     "Vidstream-2",
		Binary:     "/usr/local/bin/aniyoru",
		Socket:     "/tmp/mpv.sock",
		Start:      10.1,
		Title:      "slug — Episode 2",
	}
	args := BuildMPVArgs(o)
	wantOpts := "aniyoru_skip-intro=93.000-182.000,aniyoru_skip-outro=1330.000-1420.000," +
		"aniyoru_skip-bin=/usr/local/bin/aniyoru," +
		"aniyoru_skip-watch=https://reanime.com.ro/watch/slug/ep-2," +
		"aniyoru_skip-lang=sub,aniyoru_skip-server=Vidstream-2"
	for _, want := range []string{
		"--ytdl=no",
		"--force-window=yes",
		"--sub-auto=no",
		"--referrer=https://megaplay.buzz/",
		"--script=/tmp/aniyoru_skip.lua",
		"--script-opts=" + wantOpts,
		"--title=slug — Episode 2",
		"--sub-file=/tmp/en.vtt",
		"--sid=1",
		"--input-ipc-server=/tmp/mpv.sock",
		"--start=10.100",
		media.URL,
	} {
		if !containsArg(args, want) {
			t.Errorf("missing arg %q in %v", want, args)
		}
	}
	if args[len(args)-1] != media.URL {
		t.Errorf("media URL should be last, got %q", args[len(args)-1])
	}
}

func TestBuildMPVArgsAutoSkipOff(t *testing.T) {
	media := &reanime.Media{
		URL:  "https://cdn.example/video.mp4",
		Skip: reanime.Skip{Intro: &reanime.Segment{Start: 0, End: 89}},
	}
	args := BuildMPVArgs(PlayOptions{Media: media, SkipScript: "/tmp/s.lua"})
	if containsArg(args, "--script-opts=aniyoru_skip-intro=0.000-89.000") || containsArg(args, "--start=0.000") {
		t.Errorf("auto-skip off should not pass ranges/start: %v", args)
	}
	if !containsArg(args, "--script=/tmp/s.lua") {
		t.Errorf("script should still load for URL refresh: %v", args)
	}
}

func TestBuildSyncplayArgs(t *testing.T) {
	media := &reanime.Media{
		URL:     "https://cdn.example/master.m3u8?t=sub",
		Referer: "https://megaplay.buzz/",
		Skip:    reanime.Skip{Intro: &reanime.Segment{Start: 93, End: 182}},
	}
	o := PlayOptions{
		Media:      media,
		SkipScript: "/tmp/aniyoru_skip.lua",
		AutoSkip:   true,
		WatchURL:   "https://reanime.com.ro/watch/slug/ep-2",
		Lang:       "sub",
		Server:     "Vidstream-2",
		Binary:     "/usr/local/bin/aniyoru",
	}
	sync := SyncOptions{
		MPVPath:  "/usr/bin/mpv",
		Host:     "syncplay.pl",
		Port:     "8999",
		Name:     "alice",
		Password: "secret",
		Room:     "slug-ep2",
	}
	args := BuildSyncplayArgs(o, sync)

	wantPrefix := []string{"--no-gui", "--host", "syncplay.pl:8999", "--room", "slug-ep2", "--name", "alice", "--password", "secret", "--player-path", "/usr/bin/mpv", "--"}
	if !reflect.DeepEqual(args[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("prefix = %v, want %v", args[:len(wantPrefix)], wantPrefix)
	}
	if args[len(wantPrefix)] != media.URL {
		t.Errorf("media URL should follow --, got %q", args[len(wantPrefix)])
	}
	if !containsArg(args, "--referrer=https://megaplay.buzz/") || !containsArg(args, "--ytdl=no") {
		t.Errorf("common mpv args missing: %v", args)
	}
	for _, a := range args {
		if strings.HasPrefix(a, "--input-ipc-server") || strings.HasPrefix(a, "--start=") {
			t.Errorf("syncplay args should not include solo-only flag %q", a)
		}
	}
}

func TestBuildSyncplayArgsHostWithPort(t *testing.T) {
	args := BuildSyncplayArgs(PlayOptions{}, SyncOptions{Host: "127.0.0.1:9000", Port: "8999"})
	if !containsArg(args, "127.0.0.1:9000") {
		t.Errorf("host with existing port should not be appended: %v", args)
	}
}

func TestDownloadSubtitlesConcurrentAndDefaultFirst(t *testing.T) {
	var mu sync.Mutex
	hit := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hit[r.URL.Path]++
		mu.Unlock()
		// Simulate a CDN that only accepts the player origin.
		if r.Header.Get("Referer") != "https://megaplay.buzz/" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/slow.vtt" {
			w.Write([]byte("WEBVTT\n"))
			return
		}
		w.Write([]byte("WEBVTT\n"))
	}))
	defer srv.Close()

	media := &reanime.Media{
		Referer: "https://megaplay.buzz/embed/abc",
		Subtitles: []reanime.Subtitle{
			{Label: "French", URL: srv.URL + "/fr.vtt"},
			{Label: "English", URL: srv.URL + "/slow.vtt", Default: true},
			{Label: "Bad label / with spaces", URL: srv.URL + "/de.vtt"},
		},
	}
	dir := t.TempDir()
	subs, err := DownloadSubtitles(context.Background(), srv.Client(), dir, "slug", 2, media)
	if err != nil {
		t.Fatalf("DownloadSubtitles: %v", err)
	}
	if len(subs) != 3 {
		t.Fatalf("got %d subtitles, want 3", len(subs))
	}
	if subs[0].Label != "English" {
		t.Errorf("default track should be first, got %q", subs[0].Label)
	}
	for _, s := range subs {
		data, err := os.ReadFile(s.Path)
		if err != nil || string(data) != "WEBVTT\n" {
			t.Errorf("subtitle %q not written correctly: %v", s.Label, err)
		}
	}
	if !strings.Contains(subs[2].Path, "Bad-label-with-spaces") {
		t.Errorf("unsafe label not sanitized: %q", subs[2].Path)
	}
}
