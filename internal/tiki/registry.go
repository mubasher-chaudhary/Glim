package tiki

// The Tiki registry (Phase 2): one JSON index of published
// libraries, curated by pull request against the Tricks
// repository, so a bare name resolves pip-style:
//
//	tiki install greet
//	tiki search greet
//
// The index lives at registry/index.json in the Tricks repo and
// is fetched over https, cached in the user cache for an hour,
// and usable stale when offline. TRICKS_REGISTRY overrides the
// location (an https URL, or a local file path for tests and
// offline mirrors). Installing from the registry records the
// library's repository as the lock source, so a locked project
// keeps reproducing even if the index later moves or vanishes.
//
// Trust model, honestly: the registry is curated by maintainer
// review of pull requests, not by cryptography. The checksum in
// an index entry pins the exact bytes a version must have, and
// tricks.lock pins them again in every project. Installing
// still never runs code. A signed index is future work.

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultRegistryURL is the official registry index.
const DefaultRegistryURL = "https://raw.githubusercontent.com/mubasher-chaudhary/Tricks/main/registry/index.json"

// RegistryCacheTTL is how long a fetched index is reused before
// Tiki fetches it again. --refresh forces a fetch; a stale index
// is still used when the network is gone.
const RegistryCacheTTL = time.Hour

// MaxRegistryBytes caps the index download: it is a list of
// names, not a data file.
const MaxRegistryBytes = 4 << 20 // 4 MiB

// RegistryIndex is the whole registry document.
type RegistryIndex struct {
	Version    int                 `json:"version"`
	Libraries  []RegistryLib       `json:"libraries"`
	Components []RegistryComponent `json:"components,omitempty"`
}

// RegistryComponent is one copy-in component in the index:
// tiki add @tui/sidebar copies the file at Path (relative to
// the Tricks repository root) into the project's components/
// folder, after verifying Checksum against its exact bytes.
type RegistryComponent struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Checksum    string `json:"checksum"`
	Path        string `json:"path"`
}

// FindComponent returns the index entry for a component name.
func (index *RegistryIndex) FindComponent(name string) (RegistryComponent, bool) {
	for _, component := range index.Components {
		if component.Name == name {
			return component, true
		}
	}
	return RegistryComponent{}, false
}

// RegistryLib is one published library in the index.
type RegistryLib struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Repo        string   `json:"repo"`           // owner/repo on GitHub
	Path        string   `json:"path,omitempty"` // subfolder in the repo, "" = root
	Docs        string   `json:"docs,omitempty"` // documentation URL
	Keywords    []string `json:"keywords,omitempty"`
	// Native marks a Go-backed library: installing it needs
	// explicit --allow-native consent, unless it is official.
	// The downloaded library's own tricks.info is what install
	// actually trusts.
	Native bool `json:"native,omitempty"`
	// Official marks a reviewed Official Library (web, and
	// greet): it installs with a simple tiki install <name>,
	// no --allow-native flag. Validation only accepts official
	// entries that live in the Tricks repository itself with a
	// checksum on every version, so the flag cannot be claimed
	// by a third-party entry in a copied index.
	Official bool              `json:"official,omitempty"`
	Versions []RegistryVersion `json:"versions"`
}

// Source is the install source a registry entry resolves to:
// owner/repo, or owner/repo/path for a library in a subfolder.
func (lib RegistryLib) Source() string {
	if lib.Path == "" {
		return lib.Repo
	}
	return lib.Repo + "/" + strings.Trim(lib.Path, "/")
}

// RegistryVersion is one published version. In JSON it may be a
// plain string ("1.0.0") or an object carrying the git ref to
// fetch and the checksum the downloaded library must match:
//
//	{"version": "1.0.0", "ref": "main", "checksum": "abc123..."}
//
// Ref defaults to the tag v<version> (then <version>), matching
// a direct GitHub install. Checksum is optional in the schema
// but required by review for official entries; when present a
// mismatch is a hard error.
type RegistryVersion struct {
	Version  string `json:"version"`
	Ref      string `json:"ref,omitempty"`
	Checksum string `json:"checksum,omitempty"`
}

func (v *RegistryVersion) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		v.Version = text
		return nil
	}
	type plain RegistryVersion
	return json.Unmarshal(data, (*plain)(v))
}

// Find returns the index entry for name, if any.
func (index *RegistryIndex) Find(name string) (RegistryLib, bool) {
	for _, lib := range index.Libraries {
		if lib.Name == name {
			return lib, true
		}
	}
	return RegistryLib{}, false
}

// ParseRegistryIndex parses and validates an index document. A
// malformed index is a friendly error, never a panic.
func ParseRegistryIndex(data []byte) (*RegistryIndex, error) {
	if len(data) > MaxRegistryBytes {
		return nil, fmt.Errorf("Oops — the registry index is larger than %d bytes, so I will not trust it.\nFix: check TRICKS_REGISTRY, or try again later.", MaxRegistryBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var index RegistryIndex
	if err := decoder.Decode(&index); err != nil {
		return nil, fmt.Errorf("Oops — the registry index is not valid JSON (%v).\nFix: check your internet connection and TRICKS_REGISTRY, then try again with --refresh.", err)
	}
	if err := ValidateRegistryIndex(&index); err != nil {
		return nil, err
	}
	return &index, nil
}

// ValidateRegistryIndex checks the schema rules the client
// relies on: supported index version, unique valid non-reserved
// names, an owner/repo source, a safe subfolder path, and
// semver versions with well-formed checksums.
func ValidateRegistryIndex(index *RegistryIndex) error {
	bad := func(format string, args ...any) error {
		return fmt.Errorf("Oops — the registry index is not one Tiki can trust: "+format+
			"\nFix: check TRICKS_REGISTRY, or try again later with --refresh.", args...)
	}
	if index.Version != 1 {
		return bad("its version is %d, and this Tiki understands version 1.", index.Version)
	}
	seen := map[string]bool{}
	for _, lib := range index.Libraries {
		if !ValidLibName(lib.Name) {
			return bad("%q is not a library name.", lib.Name)
		}
		if IsReserved(lib.Name) {
			return bad("%q is a built-in Tricks module, so it cannot be a registry library.", lib.Name)
		}
		if IsOfficialName(lib.Name) && !lib.Official {
			return bad("the library %s uses an Official Library name but is not marked official, so it is not the official %s.", lib.Name, lib.Name)
		}
		if lib.Official {
			if lib.Repo != OfficialRepo {
				return bad("the library %s claims to be official but lives in %q, not the Tricks repository.", lib.Name, lib.Repo)
			}
			for _, version := range lib.Versions {
				if version.Checksum == "" {
					return bad("the official library %s version %s has no checksum, so its contents are not pinned.", lib.Name, version.Version)
				}
			}
		}
		if seen[lib.Name] {
			return bad("the library %s is listed twice.", lib.Name)
		}
		seen[lib.Name] = true
		if strings.TrimSpace(lib.Description) == "" {
			return bad("the library %s has no description.", lib.Name)
		}
		if owner, repo, sub, ok := githubParts(lib.Repo); !ok || sub != "" || owner == "" || repo == "" {
			return bad("the library %s has repo %q, which is not owner/repo.", lib.Name, lib.Repo)
		}
		if lib.Path != "" && !validRegistryPath(lib.Path) {
			return bad("the library %s has path %q, which is not a safe folder inside its repo.", lib.Name, lib.Path)
		}
		if lib.Docs != "" && !strings.HasPrefix(lib.Docs, "https://") {
			return bad("the library %s has a docs link that is not https.", lib.Name)
		}
		if len(lib.Versions) == 0 {
			return bad("the library %s lists no versions.", lib.Name)
		}
		seenVersion := map[string]bool{}
		for _, version := range lib.Versions {
			if _, err := ParseVersion(version.Version); err != nil {
				return bad("the library %s lists version %q, which is not a version like 1.2.0.", lib.Name, version.Version)
			}
			if seenVersion[version.Version] {
				return bad("the library %s lists version %s twice.", lib.Name, version.Version)
			}
			seenVersion[version.Version] = true
			if version.Checksum != "" {
				if len(version.Checksum) != 64 {
					return bad("the checksum of %s %s is not a SHA-256 checksum.", lib.Name, version.Version)
				}
				if _, err := hex.DecodeString(version.Checksum); err != nil {
					return bad("the checksum of %s %s is not a SHA-256 checksum.", lib.Name, version.Version)
				}
			}
			if strings.Contains(version.Ref, "..") || strings.Contains(version.Ref, " ") {
				return bad("the ref of %s %s is not a git ref Tiki will fetch.", lib.Name, version.Version)
			}
		}
	}
	seenComponent := map[string]bool{}
	for _, component := range index.Components {
		if !ValidComponentName(component.Name) {
			return bad("%q is not a copy-in component name.", component.Name)
		}
		if seenComponent[component.Name] {
			return bad("the component %s is listed twice.", component.Name)
		}
		seenComponent[component.Name] = true
		if strings.TrimSpace(component.Description) == "" {
			return bad("the component %s has no description.", component.Name)
		}
		if _, err := ParseVersion(component.Version); err != nil {
			return bad("the component %s lists version %q, which is not a version like 1.2.0.", component.Name, component.Version)
		}
		if len(component.Checksum) != 64 {
			return bad("the checksum of the component %s is not a SHA-256 checksum.", component.Name)
		}
		if _, err := hex.DecodeString(component.Checksum); err != nil {
			return bad("the checksum of the component %s is not a SHA-256 checksum.", component.Name)
		}
		if component.Path != "components/"+component.Name+".trx" {
			return bad("the component %s has path %q, which is not components/%s.trx.", component.Name, component.Path, component.Name)
		}
	}
	return nil
}

// validRegistryPath reports whether path is a plain relative
// folder inside a repository: no leading slash, no .., no
// backslashes.
func validRegistryPath(path string) bool {
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// SelectVersion picks the version to install for a constraint:
// the highest matching stable version. A prerelease is picked
// only when the constraint names it exactly.
func SelectVersion(lib RegistryLib, constraint string) (RegistryVersion, error) {
	var best *RegistryVersion
	var bestParsed Version
	for i := range lib.Versions {
		candidate := lib.Versions[i]
		parsed, err := ParseVersion(candidate.Version)
		if err != nil {
			continue
		}
		if parsed.IsPrerelease() && constraint != candidate.Version {
			continue
		}
		if !AllowsText(constraint, candidate.Version) {
			continue
		}
		if best == nil || parsed.Compare(bestParsed) > 0 {
			best = &lib.Versions[i]
			bestParsed = parsed
		}
	}
	if best == nil {
		if constraint != "" {
			return RegistryVersion{}, fmt.Errorf("Oops — the registry has no %s version matching %s.\nFix: tricks tiki info %s lists the versions that exist.", lib.Name, constraint, lib.Name)
		}
		return RegistryVersion{}, fmt.Errorf("Oops — the registry lists %s but no stable version of it.\nFix: ask for a prerelease exactly, like: tricks tiki install %s@%s", lib.Name, lib.Name, lib.Versions[0].Version)
	}
	return *best, nil
}

// LatestStable is the newest non-prerelease version, or "".
func (lib RegistryLib) LatestStable() string {
	selected, err := SelectVersion(lib, "")
	if err != nil {
		return ""
	}
	return selected.Version
}

// SortedVersions lists version strings newest first.
func (lib RegistryLib) SortedVersions() []string {
	versions := append([]RegistryVersion(nil), lib.Versions...)
	sort.Slice(versions, func(i, j int) bool {
		a, _ := ParseVersion(versions[i].Version)
		b, _ := ParseVersion(versions[j].Version)
		return a.Compare(b) > 0
	})
	texts := make([]string, len(versions))
	for i, version := range versions {
		texts[i] = version.Version
	}
	return texts
}

// registrySource is where the index comes from: the explicit
// option, else TRICKS_REGISTRY, else the official index.
func (o *Options) registrySource() string {
	if o.RegistryURL != "" {
		return o.RegistryURL
	}
	if env := os.Getenv("TRICKS_REGISTRY"); env != "" {
		return env
	}
	return DefaultRegistryURL
}

func (o *Options) now() time.Time {
	if o.nowFunc != nil {
		return o.nowFunc()
	}
	return time.Now()
}

// registryCachePath is the cached index in the user cache.
func (o *Options) registryCachePath() (string, error) {
	cache, err := o.cacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "registry", "index.json"), nil
}

// LoadRegistry returns the registry index: a local file when
// TRICKS_REGISTRY names one, else the cached index while it is
// fresh, else a fetch over https. When the fetch fails and a
// stale cached index exists, the stale index is used with a
// printed note. With no cache and no network it is a friendly
// error naming the fix.
func LoadRegistry(opts Options) (*RegistryIndex, error) {
	source := opts.registrySource()
	if !strings.Contains(source, "://") {
		// A local file: tests and offline mirrors.
		data, err := os.ReadFile(source)
		if err != nil {
			return nil, fmt.Errorf("Oops — I could not read the registry index at %q.\nFix: check TRICKS_REGISTRY points at an index.json file, or unset it to use the official registry.", source)
		}
		return ParseRegistryIndex(data)
	}
	if err := checkRegistryURL(source); err != nil {
		return nil, err
	}

	cachePath, cacheErr := opts.registryCachePath()
	var cached *RegistryIndex
	var cachedAt time.Time
	if cacheErr == nil {
		if stat, err := os.Stat(cachePath); err == nil {
			if data, err := os.ReadFile(cachePath); err == nil {
				if index, err := ParseRegistryIndex(data); err == nil {
					cached = index
					cachedAt = stat.ModTime()
				}
			}
		}
	}
	if cached != nil && !opts.RegistryRefresh &&
		opts.now().Sub(cachedAt) < RegistryCacheTTL {
		return cached, nil
	}

	data, fetchErr := fetchRegistryIndex(opts, source)
	if fetchErr != nil {
		if cached != nil {
			fmt.Fprintf(opts.stdout(),
				"Note: I could not reach the registry (%v), so I am using the cached index from %s.\n",
				fetchErr, cachedAt.Format("2006-01-02 15:04"))
			return cached, nil
		}
		return nil, fmt.Errorf("Oops — I could not reach the Tiki registry (%v), and there is no cached index yet.\nFix: check your internet connection, then try again. You can also install directly, like: tricks tiki install owner/repo", fetchErr)
	}
	index, err := ParseRegistryIndex(data)
	if err != nil {
		if cached != nil {
			fmt.Fprintf(opts.stdout(),
				"Note: the registry index I fetched was not usable, so I am using the cached index from %s.\n",
				cachedAt.Format("2006-01-02 15:04"))
			return cached, nil
		}
		return nil, err
	}
	if cacheErr == nil {
		// Best effort: a cache write failure never fails a command.
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err == nil {
			temp := cachePath + ".tmp"
			if err := os.WriteFile(temp, data, 0o644); err == nil {
				os.Rename(temp, cachePath)
			}
		}
	}
	return index, nil
}

// checkRegistryURL enforces https for the index, except a
// loopback http address (local test servers).
func checkRegistryURL(source string) error {
	parsed, err := url.Parse(source)
	if err != nil || parsed.Host == "" {
		return fmt.Errorf("Oops — %q is not a registry address I understand.\nFix: TRICKS_REGISTRY is an https URL or a local index.json path, like: %s", source, DefaultRegistryURL)
	}
	if parsed.Scheme == "https" {
		return nil
	}
	if parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname()) {
		return nil
	}
	return fmt.Errorf("Oops — the registry must be fetched over https, not %q.\nFix: set TRICKS_REGISTRY to an https URL, or unset it to use the official registry.", source)
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func fetchRegistryIndex(opts Options, source string) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := opts.httpClient().Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the registry answered %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, MaxRegistryBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxRegistryBytes {
		return nil, fmt.Errorf("the registry index is larger than %d bytes", MaxRegistryBytes)
	}
	return data, nil
}

// SearchResult is one tiki search hit.
type SearchResult struct {
	Name        string
	Version     string // latest stable, "" when only prereleases exist
	Description string
	Native      bool // Go-backed: install needs --allow-native, unless official
	Official    bool // Official Library: simple tiki install <name>
}

// Search finds registry libraries whose name, description or
// keywords contain the word (case-insensitive). An empty word
// lists everything.
func Search(opts Options, word string) ([]SearchResult, error) {
	index, err := LoadRegistry(opts)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(word))
	var results []SearchResult
	for _, lib := range index.Libraries {
		haystack := strings.ToLower(lib.Name + " " + lib.Description + " " +
			strings.Join(lib.Keywords, " "))
		if needle == "" || strings.Contains(haystack, needle) {
			results = append(results, SearchResult{
				Name: lib.Name, Version: lib.LatestStable(),
				Description: lib.Description, Native: lib.Native, Official: lib.Official,
			})
		}
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Name < results[j].Name })
	return results, nil
}
