package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"aniyoru/internal/graphics"
	"aniyoru/internal/player"
	"aniyoru/internal/reanime"
	"aniyoru/internal/settings"
	"aniyoru/internal/store"
	"aniyoru/internal/ui"
	"aniyoru/internal/update"
)

// version and repo are overridden by release builds with:
//
//	-ldflags "-X main.version=0.2.0 -X main.repo=owner/aniyoru"
var version = "0.1.0"

// repo is the GitHub "owner/name" used for self-updates.
var repo = ""

func configDir() string {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "aniyoru")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "aniyoru")
}

func dataDir() string {
	if v := os.Getenv("XDG_DATA_HOME"); v != "" {
		return filepath.Join(v, "aniyoru")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "aniyoru")
}

func cacheDir() string {
	if v := os.Getenv("XDG_CACHE_HOME"); v != "" {
		return filepath.Join(v, "aniyoru")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cache", "aniyoru")
}

func settingsPath() string { return filepath.Join(configDir(), "settings.json") }

func rememberedSubLang() string {
	s, _ := settings.Load(settingsPath())
	return s.SubLang
}

func defaultName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	if v := os.Getenv("USER"); v != "" {
		return v
	}
	return "viewer"
}

func executablePath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved, nil
	}
	return p, nil
}

func selfPath() string {
	p, err := executablePath()
	if err != nil {
		return "aniyoru"
	}
	return p
}

// resolveRepo picks the GitHub repository from an explicit flag, the
// ANIYORU_REPO environment variable, or the value baked in at build time.
func resolveRepo(flagValue string) string {
	for _, v := range []string{flagValue, os.Getenv("ANIYORU_REPO"), repo} {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "resolve":
			runResolve(args[1:])
			return
		case "play":
			runPlay(args[1:])
			return
		case "update":
			runUpdate(args[1:])
			return
		}
	}

	prefsPath := settingsPath()
	prefs, prefsErr := settings.Load(prefsPath)
	if prefsErr != nil {
		fmt.Fprintln(os.Stderr, "warning: using default settings:", prefsErr)
	}

	fs := flag.NewFlagSet("aniyoru", flag.ExitOnError)
	mpvPath := fs.String("mpv", "mpv", "mpv executable")
	syncplayPath := fs.String("syncplay", "syncplay", "Syncplay executable")
	syncHost := fs.String("syncplay-host", "syncplay.pl", "Syncplay server host")
	syncPort := fs.String("syncplay-port", "8999", "Syncplay server port")
	name := fs.String("name", cmp.Or(prefs.Name, defaultName()), "Syncplay username (remembered)")
	password := fs.String("password", "", "Syncplay server password")
	room := fs.String("room", "", "Syncplay room (default: a random code for this run)")
	subLang := fs.String("sub-lang", prefs.SubLang, "subtitle language, falls back to English (remembered)")
	autoSkip := fs.Bool("auto-skip", prefs.AutoSkip, "Enable intro/outro auto-skip when timings exist")
	autoNext := fs.Bool("auto-next", prefs.AutoNext, "Automatically play the next episode with the same settings")
	together := fs.Bool("together", prefs.Together, "Start in watch-together (Syncplay) mode")
	autoUpdate := fs.Bool("auto-update", true, "Check GitHub releases and install updates automatically")
	repoFlag := fs.String("repo", "", "GitHub repository owner/name for updates (default: built-in or ANIYORU_REPO)")
	showVersion := fs.Bool("version", false, "print version and exit")
	_ = fs.Parse(args)
	if *showVersion {
		fmt.Println("aniyoru", version)
		return
	}

	// Passing --name or --sub-lang saves it. Other flags apply to this run only.
	remember := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			prefs.Name, remember = *name, true
		case "sub-lang":
			prefs.SubLang, remember = *subLang, true
		}
	})
	// A damaged settings file is left for the user to fix, not overwritten.
	var savePrefs func(settings.Settings) error
	if prefsErr == nil {
		savePrefs = func(s settings.Settings) error { return settings.Save(prefsPath, s) }
		if remember {
			if err := savePrefs(prefs); err != nil {
				fmt.Fprintln(os.Stderr, "warning: could not save settings:", err)
			}
		}
	}

	st, err := store.Open(filepath.Join(dataDir(), "history.db"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "history db:", err)
		os.Exit(1)
	}
	defer st.Close()

	cfg := ui.Config{
		Client:           reanime.NewClient(),
		Store:            st,
		MPVPath:          *mpvPath,
		SyncplayPath:     *syncplayPath,
		SyncplayHost:     *syncHost,
		SyncplayPort:     *syncPort,
		SyncplayName:     *name,
		SyncplayPassword: *password,
		SubLang:          *subLang,
		Prefs:            prefs,
		SavePrefs:        savePrefs,
		DefaultAutoSkip:  *autoSkip,
		DefaultAutoNext:  *autoNext,
		DefaultTogether:  *together,
		DefaultRoom:      *room,
		ConfigDir:        configDir(),
		CacheDir:         cacheDir(),
		BinaryPath:       selfPath(),
		// Asked before Bubble Tea starts reading the terminal.
		Graphics: graphics.Detect(),
	}
	m := ui.New(cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())

	// Check for updates in the background so the TUI opens immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		slug := resolveRepo(*repoFlag)
		exePath, err := executablePath()
		if !*autoUpdate || err != nil || slug == "" || version == "" || version == "dev" {
			return
		}
		res, _ := update.AutoUpdate(ctx, &http.Client{}, slug, version, exePath)
		if res.Updated {
			p.Send(ui.UpdateNoticeMsg(fmt.Sprintf("Updated to %s. It will be used the next time you start aniyoru.", res.Version)))
		} else if res.Notice != "" {
			p.Send(ui.UpdateNoticeMsg(res.Notice))
		}
	}()

	_, runErr := p.Run()
	// Stop an unfinished download and let it remove its temporary file.
	cancel()
	<-done
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "error:", runErr)
		os.Exit(1)
	}
}

func runUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	checkOnly := fs.Bool("check", false, "check for a newer release without installing it")
	repoFlag := fs.String("repo", "", "GitHub repository owner/name (default: built-in or ANIYORU_REPO)")
	_ = fs.Parse(args)

	slug := resolveRepo(*repoFlag)
	if slug == "" {
		fmt.Fprintln(os.Stderr, "update: GitHub repository not configured. Pass --repo owner/name or build with -X main.repo=owner/name.")
		os.Exit(2)
	}
	exePath, err := executablePath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "update: locate executable:", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client := &http.Client{}

	rel, err := update.Latest(ctx, client, slug)
	if err != nil {
		fmt.Fprintln(os.Stderr, "update check:", err)
		os.Exit(1)
	}
	latest := update.CleanVersion(rel.TagName)
	if !update.Newer(version, rel.TagName) {
		fmt.Printf("aniyoru %s is up to date (latest %s).\n", version, latest)
		return
	}
	if *checkOnly {
		fmt.Printf("Update available: %s → %s\nRun `aniyoru update` to install it.\n", version, latest)
		return
	}
	installed, err := update.Apply(ctx, client, rel, exePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "update failed:", err)
		os.Exit(1)
	}
	fmt.Printf("Updated aniyoru %s → %s.\n", version, installed)
}

func resolveFlags(fs *flag.FlagSet) (lang, server, format, watchURL *string) {
	lang = fs.String("lang", "sub", "language: sub or dub")
	server = fs.String("server", "", "server name (default: prefer Vidstream, then Hoshi/HD)")
	format = fs.String("format", "url", "output format: url or json")
	watchURL = fs.String("url", "", "watch URL (or pass it as the positional argument)")
	return
}

func runResolve(args []string) {
	fs := flag.NewFlagSet("resolve", flag.ExitOnError)
	lang, server, format, urlFlag := resolveFlags(fs)
	_ = fs.Parse(args)
	watchURL := *urlFlag
	if watchURL == "" && fs.NArg() > 0 {
		watchURL = fs.Arg(0)
	}
	if watchURL == "" {
		fmt.Fprintln(os.Stderr, "usage: aniyoru resolve [--lang sub|dub] [--server NAME] [--format url|json] <watch-url>")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	media, err := reanime.NewClient().ResolveWatch(ctx, watchURL, *lang, *server)
	if err != nil {
		fmt.Fprintln(os.Stderr, "resolve:", err)
		os.Exit(1)
	}
	switch strings.ToLower(*format) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(media); err != nil {
			fmt.Fprintln(os.Stderr, "encode:", err)
			os.Exit(1)
		}
	default:
		fmt.Println(media.URL)
	}
}

func runPlay(args []string) {
	fs := flag.NewFlagSet("play", flag.ExitOnError)
	lang, server, _, urlFlag := resolveFlags(fs)
	mpvPath := fs.String("mpv", "mpv", "mpv executable")
	subLang := fs.String("sub-lang", rememberedSubLang(), "subtitle language")
	noSkip := fs.Bool("no-skip", false, "disable intro/outro auto-skip")
	dryRun := fs.Bool("dry-run", false, "print the mpv command and exit")
	_ = fs.Parse(args)
	watchURL := *urlFlag
	if watchURL == "" && fs.NArg() > 0 {
		watchURL = fs.Arg(0)
	}
	if watchURL == "" {
		fmt.Fprintln(os.Stderr, "usage: aniyoru play [--lang sub|dub] [--server NAME] [--no-skip] [--dry-run] <watch-url>")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := reanime.NewClient()
	media, err := client.ResolveWatch(ctx, watchURL, *lang, *server)
	if err != nil {
		fmt.Fprintln(os.Stderr, "resolve:", err)
		os.Exit(1)
	}
	u := strings.TrimRight(watchURL, "/")
	parts := strings.Split(u, "/")
	slug := "episode"
	ep := 1
	for i, p := range parts {
		if p == "watch" && i+1 < len(parts) {
			slug = parts[i+1]
		}
		if strings.HasPrefix(p, "ep-") {
			if n, err := fmt.Sscanf(p, "ep-%d", &ep); err != nil || n != 1 {
				ep = 1
			}
		}
	}
	subs, subErr := player.DownloadSubtitles(ctx, nil, cacheDir(), slug, ep, *subLang, media)
	if subErr != nil {
		fmt.Fprintln(os.Stderr, "warning: subtitles:", subErr)
	}
	skipScript, err := player.EnsureSkipScript(configDir())
	if err != nil {
		fmt.Fprintln(os.Stderr, "skip script:", err)
		os.Exit(1)
	}
	opts := player.PlayOptions{
		Media:      media,
		Subtitles:  subs,
		SkipScript: skipScript,
		AutoSkip:   !*noSkip,
		WatchURL:   media.WatchURL,
		Lang:       media.Lang,
		Server:     media.Server,
		Binary:     selfPath(),
		Title:      fmt.Sprintf("%s — Episode %d", slug, ep),
	}
	if *dryRun {
		mpvArgs := player.BuildMPVArgs(opts)
		fmt.Println(shellJoin(append([]string{*mpvPath}, mpvArgs...)))
		return
	}
	mpvBin, err := exec.LookPath(*mpvPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mpv not found:", err)
		os.Exit(1)
	}
	cmd := exec.Command(mpvBin, player.BuildMPVArgs(opts)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "mpv:", err)
		os.Exit(1)
	}
}

func shellJoin(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		if a != "" && !strings.ContainsAny(a, " \t\n'\"\\$`!&|;<>()*?[]{}~") {
			quoted[i] = a
			continue
		}
		quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(quoted, " ")
}
