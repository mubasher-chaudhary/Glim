package runner

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

// DefaultUpgradeAPI lists Tricks's releases, newest first. The
// "latest release" endpoint is not used: it skips prereleases,
// and every Tricks release so far is a prerelease, so it 404s.
const DefaultUpgradeAPI = "https://api.github.com/repos/mubasher-chaudhary/Tricks/releases?per_page=1"

// ReleasesURL is where a human downloads Tricks by hand.
const ReleasesURL = "https://github.com/mubasher-chaudhary/Tricks/releases"

// UpgradeOptions controls tricks upgrade. The zero value talks to the
// real GitHub API; tests point APIURL at a local server and fake
// the installer launch, so no test needs the network.
type UpgradeOptions struct {
	Current   string       // defaults to version.Version
	APIURL    string       // defaults to DefaultUpgradeAPI (or $TRICKS_UPGRADE_API)
	Client    *http.Client // defaults to a 30s-timeout client
	GOOS      string       // defaults to runtime.GOOS
	TempDir   string       // download folder; defaults to os.TempDir()
	Launch    func(path string) error
	Stdout    io.Writer
	CheckOnly bool // report only; never download
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// parseVersion turns "v0.1.0" or "0.1.0" into comparable parts.
func parseVersion(text string) ([]int, error) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "v"))
	if text == "" {
		return nil, fmt.Errorf("empty version")
	}
	parts := strings.Split(text, ".")
	numbers := make([]int, len(parts))
	for i, part := range parts {
		// Drop any pre-release suffix on the last part.
		if dash := strings.IndexByte(part, '-'); dash >= 0 {
			part = part[:dash]
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, fmt.Errorf("version %q is not a number", text)
		}
		numbers[i] = n
	}
	return numbers, nil
}

// compareVersions returns -1, 0 or 1 as a is older, equal or newer.
func compareVersions(a, b string) (int, error) {
	av, err := parseVersion(a)
	if err != nil {
		return 0, err
	}
	bv, err := parseVersion(b)
	if err != nil {
		return 0, err
	}
	for i := 0; i < len(av) || i < len(bv); i++ {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x != y {
			if x < y {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

// Upgrade implements `tricks upgrade [--check]`: ask GitHub for the
// latest release, compare it with this Tricks, and on Windows
// download and launch the installer when a newer one exists.
// Elsewhere (or with --check) it only reports and links.
func Upgrade(opts UpgradeOptions) error {
	if opts.Current == "" {
		opts.Current = version.Version
	}
	if opts.APIURL == "" {
		opts.APIURL = os.Getenv("TRICKS_UPGRADE_API")
	}
	if opts.APIURL == "" {
		opts.APIURL = DefaultUpgradeAPI
	}
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 30 * time.Second}
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.TempDir == "" {
		opts.TempDir = os.TempDir()
	}
	if opts.Launch == nil {
		opts.Launch = launchInstaller
	}

	release, err := fetchLatestRelease(opts)
	if err != nil {
		return err
	}
	latest := strings.TrimPrefix(release.TagName, "v")
	cmp, err := compareVersions(opts.Current, latest)
	if err != nil {
		return fmt.Errorf("Oops — I could not understand the latest version %q.\nFix: download Tricks by hand from %s", release.TagName, ReleasesURL)
	}
	if cmp >= 0 {
		fmt.Fprintf(opts.Stdout, "Tricks %s is up to date (latest release is v%s).\n", opts.Current, latest)
		return nil
	}

	link := release.HTMLURL
	if link == "" {
		link = ReleasesURL
	}
	fmt.Fprintf(opts.Stdout, "Tricks %s is available (you have %s).\n", latest, opts.Current)
	if opts.CheckOnly {
		fmt.Fprintf(opts.Stdout, "Download it from %s\nOr run `tricks upgrade` to install it.\n", link)
		return nil
	}
	if opts.GOOS != "windows" {
		fmt.Fprintf(opts.Stdout, "Automatic upgrade uses the Windows installer; on this system download Tricks from %s\n", link)
		return nil
	}

	assetURL, assetName := "", ""
	for _, asset := range release.Assets {
		if strings.HasPrefix(asset.Name, "tricks-setup-") && strings.HasSuffix(asset.Name, "-windows-amd64.exe") {
			assetURL, assetName = asset.BrowserDownloadURL, asset.Name
			break
		}
	}
	if assetURL == "" {
		return fmt.Errorf("Oops — release v%s has no Windows installer attached.\nFix: download Tricks by hand from %s", latest, link)
	}
	path, err := downloadFile(opts, assetURL, filepath.Join(opts.TempDir, assetName))
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Stdout, "Downloaded %s\nStarting the installer — follow its steps to finish upgrading.\n", path)
	if err := opts.Launch(path); err != nil {
		return fmt.Errorf("Oops — the installer downloaded to %s but would not start: %w\nFix: run that file yourself.", path, err)
	}
	return nil
}

func fetchLatestRelease(opts UpgradeOptions) (*githubRelease, error) {
	req, err := http.NewRequest(http.MethodGet, opts.APIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tricks/"+opts.Current)
	resp, err := opts.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not check for updates: %w\nFix: check your internet connection, or download Tricks from %s", err, ReleasesURL)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Oops — GitHub answered %s when I checked for updates.\nFix: try again in a bit, or download Tricks from %s", resp.Status, ReleasesURL)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	// The list endpoint answers an array; a single-release
	// endpoint (tests, mirrors) answers one object. Accept both.
	var list []githubRelease
	if err := json.Unmarshal(body, &list); err == nil {
		if len(list) == 0 {
			return nil, fmt.Errorf("Oops — GitHub lists no Tricks releases yet.\nFix: download Tricks from %s", ReleasesURL)
		}
		return &list[0], nil
	}
	var release githubRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, fmt.Errorf("Oops — GitHub's update answer did not make sense: %w\nFix: download Tricks from %s", err, ReleasesURL)
	}
	return &release, nil
}

func downloadFile(opts UpgradeOptions, url, path string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "tricks/"+opts.Current)
	resp, err := opts.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("Oops — the installer download failed: %w\nFix: check your internet connection and run `tricks upgrade` again.", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Oops — the installer download answered %s.\nFix: download Tricks by hand from %s", resp.Status, ReleasesURL)
	}
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(file, resp.Body); err != nil {
		file.Close()
		return "", fmt.Errorf("Oops — the installer download was interrupted: %w\nFix: run `tricks upgrade` again.", err)
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return path, nil
}

// launchInstaller starts the downloaded setup program and returns
// once it is running; the installer replaces Tricks in place.
func launchInstaller(path string) error {
	cmd := exec.Command(path)
	return cmd.Start()
}

// Doctor implements `tricks doctor`: a plain-words self-check a new
// user can paste into a bug report. It reports, never changes.
func Doctor(w io.Writer) {
	if w == nil {
		w = os.Stdout
	}
	fmt.Fprintf(w, "Tricks doctor — Write it like you say it.\n\n")
	fmt.Fprintf(w, "[ok] Tricks version: %s (%s/%s)\n", version.Version, runtime.GOOS, runtime.GOARCH)

	if exe, err := os.Executable(); err == nil {
		fmt.Fprintf(w, "[ok] Tricks program: %s\n", exe)
	} else {
		fmt.Fprintf(w, "[!] Could not find the Tricks program path: %v\n", err)
	}
	if onPath, err := exec.LookPath("tricks"); err == nil {
		fmt.Fprintf(w, "[ok] tricks on PATH: %s\n", onPath)
	} else {
		fmt.Fprintf(w, "[!] tricks is not on your PATH.\n")
		fmt.Fprintf(w, "    Fix: open a new terminal first; if it still fails, reinstall Tricks so the installer can add it to PATH.\n")
	}

	if goPath, err := FindGo(); err == nil {
		out, runErr := exec.Command(goPath, "version").Output()
		if runErr == nil {
			fmt.Fprintf(w, "[ok] Go: %s (%s)\n", strings.TrimSpace(string(out)), goPath)
		} else {
			fmt.Fprintf(w, "[!] Go found at %s but would not run: %v\n", goPath, runErr)
		}
	} else {
		fmt.Fprintf(w, "[!] Go not found. Tricks needs Go to compile your programs.\n")
		fmt.Fprintf(w, "    Fix: install Go from https://go.dev/dl/, or reinstall Tricks and let the installer download it.\n")
	}

	if cache, err := DefaultCacheRoot(); err == nil {
		if _, statErr := os.Stat(cache); statErr == nil {
			fmt.Fprintf(w, "[ok] Cache folder: %s\n", cache)
		} else {
			fmt.Fprintf(w, "[ok] Cache folder (created on first run): %s\n", cache)
		}
	} else {
		fmt.Fprintf(w, "[!] Cache folder unknown: %v\n", err)
	}

	fmt.Fprintf(w, "\nNext steps: `tricks new my-app`, then `cd my-app` and `tricks run`.\n")
	fmt.Fprintf(w, "Updates: `tricks upgrade --check`. Help: %s\n", ReleasesURL)
}
