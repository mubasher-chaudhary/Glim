package tiki

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Options controls Tiki commands.
type Options struct {
	ProjectDir string // project folder; defaults to "."
	CacheDir   string // defaults to <user cache>/Tricks/tiki
	BundledDir string // folder of bundled official libs; "" = search
	// ComponentsDir is the folder of bundled copy-in
	// components for tiki add; "" = search (TRICKS_COMPONENTS,
	// beside the program, near the project).
	ComponentsDir string
	Stdout        io.Writer    // defaults to os.Stdout
	HTTPClient    *http.Client // defaults to a 60s-timeout client
	// GitHubBaseURL is where repo zips are fetched from:
	// <base>/<owner>/<repo>/zip/<ref>. Tests point it at a local
	// server; the default is https://codeload.github.com.
	GitHubBaseURL string
	// RegistryURL overrides the registry index location: an
	// https URL or a local index.json path. Empty means
	// TRICKS_REGISTRY, else the official registry.
	RegistryURL string
	// RegistryRefresh forces a fresh registry fetch instead of
	// reusing the cached index (the --refresh flag).
	RegistryRefresh bool
	// AllowNative is the explicit --allow-native consent: a
	// native library is Go code that will run with the program,
	// so installing or updating one refuses without it. (A
	// no-args reproduce from tricks.lock needs no flag: the lock
	// already records the consent.)
	AllowNative bool
	nowFunc     func() time.Time // tests override the clock
}

func (o *Options) projectDir() string {
	if o.ProjectDir == "" {
		return "."
	}
	return o.ProjectDir
}

func (o *Options) stdout() io.Writer {
	if o.Stdout == nil {
		return os.Stdout
	}
	return o.Stdout
}

func (o *Options) cacheDir() (string, error) {
	if o.CacheDir != "" {
		return o.CacheDir, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("Oops — I could not find your user cache folder: %w", err)
	}
	return filepath.Join(cache, "Tricks", "tiki"), nil
}

func (o *Options) httpClient() *http.Client {
	if o.HTTPClient != nil {
		return o.HTTPClient
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (o *Options) githubBase() string {
	if o.GitHubBaseURL != "" {
		return strings.TrimRight(o.GitHubBaseURL, "/")
	}
	return "https://codeload.github.com"
}

// spec is one parsed install request.
type spec struct {
	raw        string
	name       string // library name, when known before fetching
	constraint string // version constraint, may be ""
	source     string // local path, owner/repo[/path][#ref], or URL; "" = resolve by name
	explicit   bool   // the user typed a version: changing the lock is allowed
	ref        string // exact git ref to fetch (registry entries)
	// expectedChecksum is the registry checksum the download
	// must match; "" = no registry checksum to check.
	expectedChecksum string
	fromNeeds        bool // source came from a needs line, not the user
	reproduce        bool // reproducing tricks.lock: consent already recorded
	// official is set when the library resolved as an Official
	// Library (bundled with Tricks, an official registry entry,
	// or recorded official in tricks.lock): it installs with a
	// simple tiki install <name>, no --allow-native flag.
	official bool
}

// parseSpec parses an install argument:
//
//	greet                    needs source / lock / cache / bundled / registry
//	greet@1.2.0  greet@^1.2  with a version constraint
//	owner/greet[@1.2.0]      GitHub repository
//	owner/repo/libs/greet    library in a subfolder of a repository
//	https://github.com/owner/greet[@1.2.0]
//	../libs/greet            local folder (any path that exists,
//	                         or starts with . or a path separator)
func parseSpec(raw string) spec {
	text := strings.TrimSpace(raw)
	result := spec{raw: raw}
	body := text
	if at := strings.LastIndex(text, "@"); at > 0 {
		candidate := text[at+1:]
		if _, err := ParseConstraint(candidate); err == nil {
			result.constraint = candidate
			result.explicit = true
			body = text[:at]
		}
	}
	switch {
	case strings.HasPrefix(body, "https://github.com/") || strings.HasPrefix(body, "http://github.com/"):
		result.source = body
	case isLocalPath(body):
		result.source = body
	case strings.Count(body, "/") >= 1 && !strings.Contains(body, " "):
		result.source = body // owner/repo or owner/repo/path
	default:
		result.name = body
	}
	return result
}

func isLocalPath(text string) bool {
	if strings.HasPrefix(text, ".") || filepath.IsAbs(text) ||
		strings.Contains(text, string(filepath.Separator)) && strings.Count(text, "/") != 1 {
		return true
	}
	if stat, err := os.Stat(text); err == nil && stat.IsDir() {
		return true
	}
	return false
}

// Install installs libraries into the project. With no specs it
// reproduces the project: everything in tricks.lock (verified by
// checksum), or the needs lines in tricks.info when there is no
// lock yet. It returns the lock entries after installing.
func Install(opts Options, specs []string) ([]LockEntry, error) {
	dir := opts.projectDir()
	if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
		return nil, fmt.Errorf("Oops — %q is not a project folder.\nFix: run tricks tiki install inside your project folder, where tricks.info is.", dir)
	}
	lock, err := ReadLock(dir)
	if err != nil {
		return nil, err
	}
	info, err := ReadInfo(dir)
	if err != nil {
		return nil, err
	}

	// Migration: a library that became standard library (uuid
	// in Phase A) may still sit in an old lock/needs. It needs
	// no install any more, so drop it from both and say so
	// instead of trying to fetch a library that no longer
	// exists. The program itself already works: use uuid is
	// built in.
	droppedStdlib := false
	keptLock := lock[:0]
	for _, entry := range lock {
		if IsStdlib(entry.Name) {
			fmt.Fprintf(opts.stdout(), "%s is part of the standard library now; removing it from tricks.lock and tricks.info. Just write use %s.\n", entry.Name, entry.Name)
			droppedStdlib = true
			continue
		}
		keptLock = append(keptLock, entry)
	}
	lock = keptLock
	if info != nil {
		keptDeps := info.Dependencies[:0]
		for _, dep := range info.Dependencies {
			if IsStdlib(dep.Name) {
				droppedStdlib = true
				continue
			}
			keptDeps = append(keptDeps, dep)
		}
		info.Dependencies = keptDeps
	}

	var requests []spec
	if len(specs) == 0 {
		if len(lock) > 0 {
			for _, entry := range lock {
				requests = append(requests, spec{
					raw: entry.Name, name: entry.Name,
					constraint: entry.Version, source: entry.Source,
					reproduce: true, official: entry.Official,
				})
			}
		} else if info != nil {
			for _, dep := range info.Dependencies {
				requests = append(requests, spec{
					raw: dep.Name, name: dep.Name,
					constraint: dep.Constraint, source: dep.Source,
					fromNeeds: true,
				})
			}
		}
		if len(requests) == 0 && droppedStdlib {
			if err := WriteLock(dir, lock); err != nil {
				return nil, err
			}
			cleanup := &installer{opts: opts, dir: dir, lock: lock, info: info}
			if err := cleanup.writeNeeds(); err != nil {
				return nil, err
			}
			return lock, nil
		}
		if len(requests) == 0 {
			fmt.Fprintln(opts.stdout(), "Nothing to install — this project needs no libraries yet.")
			fmt.Fprintln(opts.stdout(), "Fix: add one with tricks tiki install <name>, like: tricks tiki install greet")
			return lock, nil
		}
	} else {
		for _, raw := range specs {
			requests = append(requests, parseSpec(raw))
		}
	}

	installer := &installer{opts: opts, dir: dir, lock: lock, info: info, visiting: map[string]bool{}, changed: droppedStdlib}
	for _, request := range requests {
		if err := installer.installOne(request); err != nil {
			return nil, err
		}
	}
	if installer.changed {
		if err := WriteLock(dir, installer.lock); err != nil {
			return nil, err
		}
		if err := installer.writeNeeds(); err != nil {
			return nil, err
		}
	}
	return installer.lock, nil
}

type installer struct {
	opts     Options
	dir      string
	lock     []LockEntry
	info     *Info
	visiting map[string]bool // cycle detection across dependencies
	changed  bool
	// preserveNeeds names libraries whose existing needs line
	// must be kept exactly as written: a bare install honouring
	// a needs constraint (exact or caret) never rewrites it.
	// Only an explicit version (tiki install web@1.2.0) or
	// tiki update may change a needs line.
	preserveNeeds map[string]bool
}

// installOne resolves, fetches, verifies and installs one
// library plus its own dependencies.
func (in *installer) installOne(request spec) error {
	// A bare name takes its constraint (and source, when the
	// needs line carries one) from the needs line, whether or
	// not the line has a source: an official library's needs
	// line is source-less (needs web "1.1.0"), and ignoring its
	// constraint let a stale cached version win and then
	// rewrote the line down to that version. This must happen
	// before the lock shortcut, so a stale lock cannot shadow
	// the needs line either. Explicit versions and lock
	// reproduction keep their own constraint.
	if request.name != "" && !request.explicit && !request.reproduce &&
		request.source == "" && in.info != nil {
		for _, dep := range in.info.Dependencies {
			if dep.Name == request.name {
				if request.constraint == "" {
					request.constraint = dep.Constraint
				}
				if dep.Source != "" {
					request.source = dep.Source
					request.fromNeeds = true
				}
				if in.preserveNeeds == nil {
					in.preserveNeeds = map[string]bool{}
				}
				in.preserveNeeds[request.name] = true
			}
		}
	}
	if (request.fromNeeds || request.reproduce) && request.name != "" && in.info != nil {
		for _, dep := range in.info.Dependencies {
			if dep.Name == request.name {
				if in.preserveNeeds == nil {
					in.preserveNeeds = map[string]bool{}
				}
				in.preserveNeeds[request.name] = true
			}
		}
	}
	// A locked library with no explicit new version stays exactly
	// as locked, provided the locked version satisfies the
	// constraint in force (the needs line, above): reinstalling
	// is a cache hit, never an upgrade or a downgrade.
	if request.name != "" && !request.explicit {
		if entry, ok := FindLock(in.lock, request.name); ok {
			if request.constraint == "" || AllowsText(request.constraint, entry.Version) {
				return in.ensureInstalled(entry)
			}
		}
	}

	if IsOfficialName(request.name) && (request.source == OfficialRepo+"/libs/"+request.name ||
		strings.HasPrefix(request.source, OfficialRepo+"/libs/"+request.name+"#")) {
		// A needs line naming the official library's real home
		// in the Tricks repository is the official library.
		request.official = true
	}
	staged, source, expectedChecksum, official, err := in.fetch(request)
	if official {
		request.official = true
	}
	if expectedChecksum != "" {
		request.expectedChecksum = expectedChecksum
	}
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)

	libInfo, err := ValidateLib(staged)
	if err != nil {
		return err
	}
	if request.name != "" && libInfo.Name != request.name {
		return fmt.Errorf("Oops — you asked for %s, but that source is the library %s.\nFix: check the name and source, then try again.", request.name, libInfo.Name)
	}
	if request.constraint != "" && !AllowsText(request.constraint, libInfo.Version) {
		return fmt.Errorf("Oops — %s is version %s, which does not match %s.\nFix: ask for a version that exists, like: tricks tiki install %s@%s", libInfo.Name, libInfo.Version, request.constraint, libInfo.Name, libInfo.Version)
	}
	// An existing needs line governs every non-explicit install,
	// including a folder/repository source whose library name is
	// only known after fetching: a version outside the needs
	// constraint is refused, never installed with the needs
	// line quietly rewritten to match. Only an explicit version
	// (tiki install web@1.2.0) or tiki update may move it.
	if !request.explicit && !request.reproduce && in.info != nil {
		for _, dep := range in.info.Dependencies {
			if dep.Name == libInfo.Name {
				if !AllowsText(dep.Constraint, libInfo.Version) {
					return fmt.Errorf("Oops — this project needs %s %s, but that source is %s %s. Nothing was installed.\nFix: install a version matching the needs line, change the needs line in tricks.info, or ask explicitly: tricks tiki install %s@%s", dep.Name, dep.Constraint, libInfo.Name, libInfo.Version, libInfo.Name, libInfo.Version)
				}
				if in.preserveNeeds == nil {
					in.preserveNeeds = map[string]bool{}
				}
				in.preserveNeeds[libInfo.Name] = true
			}
		}
	}
	if in.visiting[libInfo.Name] {
		return fmt.Errorf("Oops — the library %s depends on itself through other libraries.\nFix: remove the circle from the needs lines.", libInfo.Name)
	}
	checksum, err := ChecksumDir(staged)
	if err != nil {
		return err
	}
	if request.expectedChecksum != "" && request.expectedChecksum != checksum {
		return fmt.Errorf("Oops — %s %s does not match the checksum in the registry index, so what was downloaded is not what the registry published. Nothing was installed.\nFix: try again later; if it keeps happening, do not install this library and tell the registry maintainers.", libInfo.Name, libInfo.Version)
	}
	// A locked checksum is law: same name and version with
	// different contents is a hard error, never a silent update.
	if entry, ok := FindLock(in.lock, libInfo.Name); ok &&
		entry.Version == libInfo.Version && entry.Checksum != checksum {
		return fmt.Errorf("Oops — %s %s does not match the checksum in tricks.lock, so its contents changed since it was locked.\nFix: if you trust the new contents, remove it first (tricks tiki remove %s), then install again.", libInfo.Name, libInfo.Version, libInfo.Name)
	}

	if IsOfficialName(libInfo.Name) && !request.official {
		// The name belongs to the Official Library. A folder or
		// repository that merely calls itself web is not it, and
		// letting it install would let use web mean a stranger's
		// code. The official one is one simple command away.
		return fmt.Errorf("Oops — %s is the name of an Official Tricks library, so only the official %s may install under that name. Nothing was installed.\nFix: install the official library with: tricks tiki install %s", libInfo.Name, libInfo.Name, libInfo.Name)
	}
	if libInfo.Native && !in.opts.AllowNative && !request.reproduce && !request.official {
		// Already locked at this exact version and checksum with
		// consent recorded: reinstalling is not a new decision.
		alreadyConsented := false
		if entry, ok := FindLock(in.lock, libInfo.Name); ok &&
			entry.Native && entry.Version == libInfo.Version && entry.Checksum == checksum {
			alreadyConsented = true
		}
		if !alreadyConsented {
			raw := request.raw
			if raw == "" {
				raw = libInfo.Name
			}
			return fmt.Errorf("Oops — %s %s is a native library: its api.trx declarations are implemented by Go code in its go folder, and that code will run with your program, with your files and network. Nothing was installed.\nFix: only install native libraries from sources you trust. If you trust %s, say so explicitly: tricks tiki install %s --allow-native", libInfo.Name, libInfo.Version, libInfo.Name, raw)
		}
	}

	in.visiting[libInfo.Name] = true
	for _, dep := range libInfo.Dependencies {
		err := in.installOne(spec{
			raw: dep.Name, name: dep.Name,
			constraint: dep.Constraint, source: dep.Source,
		})
		if err != nil {
			delete(in.visiting, libInfo.Name)
			return err
		}
	}
	delete(in.visiting, libInfo.Name)

	if err := in.placeInCache(libInfo, checksum, staged); err != nil {
		return err
	}
	dest := filepath.Join(in.dir, LibsDirName, libInfo.Name)
	if existing, err := ChecksumDir(dest); err == nil && existing == checksum {
		fmt.Fprintf(in.opts.stdout(), "%s %s is already installed.\n", libInfo.Name, libInfo.Version)
	} else {
		if err := replaceDir(staged, dest); err != nil {
			return err
		}
		fmt.Fprintf(in.opts.stdout(), "Installed %s %s into %s\n", libInfo.Name, libInfo.Version,
			filepath.Join(LibsDirName, libInfo.Name))
	}
	entry := LockEntry{Name: libInfo.Name, Version: libInfo.Version, Source: source, Checksum: checksum, Native: libInfo.Native, Official: request.official}
	if old, ok := FindLock(in.lock, libInfo.Name); !ok || old != entry {
		in.lock = upsertLock(in.lock, entry)
		in.changed = true
	}
	return nil
}

// ensureInstalled makes a locked library present and verified,
// fetching it again only when it is missing or damaged.
func (in *installer) ensureInstalled(entry LockEntry) error {
	dest := filepath.Join(in.dir, LibsDirName, entry.Name)
	if checksum, err := ChecksumDir(dest); err == nil && checksum == entry.Checksum {
		fmt.Fprintf(in.opts.stdout(), "%s %s is already installed.\n", entry.Name, entry.Version)
		return nil
	}
	// Try the cache before any network or source fetch.
	if cached, ok := in.cachePath(entry); ok {
		if checksum, err := ChecksumDir(cached); err == nil && checksum == entry.Checksum {
			if err := replaceDir(cached, dest); err != nil {
				return err
			}
			fmt.Fprintf(in.opts.stdout(), "Installed %s %s from cache.\n", entry.Name, entry.Version)
			return nil
		}
	}
	return in.installOne(spec{
		raw: entry.Name, name: entry.Name,
		constraint: entry.Version, source: entry.Source, explicit: true,
		reproduce: true, official: entry.Official,
	})
}

func upsertLock(lock []LockEntry, entry LockEntry) []LockEntry {
	for i, existing := range lock {
		if existing.Name == entry.Name {
			lock[i] = entry
			return lock
		}
	}
	lock = append(lock, entry)
	sort.Slice(lock, func(i, j int) bool { return lock[i].Name < lock[j].Name })
	return lock
}

// fetch stages a library into a fresh temp folder and returns it
// with the source string to record in the lock and, for
// registry installs, the checksum the download must match.
func (in *installer) fetch(request spec) (staged, source, expectedChecksum string, official bool, err error) {
	// A lock may record cache:<name>@<version> or bundled:<name>
	// as its source. Those are not folders or repositories:
	// resolve by name under the exact locked constraint.
	if strings.HasPrefix(request.source, "cache:") ||
		strings.HasPrefix(request.source, "bundled:") {
		request.source = ""
	}
	if request.source != "" {
		// A caret range with only a needs-line source cannot be
		// resolved by fetching one ref: the registry knows the
		// versions. Fall back to the source when the registry
		// does not list the library (a private repo, say).
		if request.fromNeeds && strings.HasPrefix(request.constraint, "^") &&
			request.name != "" && isGitHubSource(request.source) {
			staged, source, expected, official, err := in.fetchRegistry(request)
			if err == nil {
				return staged, source, expected, official, nil
			}
			if !isNotInRegistry(err) {
				return "", "", "", false, err
			}
		}
		if isGitHubSource(request.source) {
			staged, source, err := in.fetchGitHub(request)
			return staged, source, request.expectedChecksum, request.official, err
		}
		staged, source, err := in.fetchLocal(request)
		return staged, source, request.expectedChecksum, request.official, err
	}
	// Bare name: user cache first, then bundled official libs.
	if request.name == "" || !ValidLibName(request.name) {
		return "", "", "", false, fmt.Errorf("Oops — %q is not a library name, a folder, or owner/repo.\nFix: write it like: tricks tiki install greet, tricks tiki install owner/greet, or tricks tiki install ../libs/greet", request.raw)
	}
	if IsStdlib(request.name) {
		return "", "", "", false, fmt.Errorf("Oops — %s is part of the Tricks standard library, so there is nothing to install.\nFix: just write use %s at the top of your file.", request.name, request.name)
	}
	if IsReserved(request.name) {
		return "", "", "", false, fmt.Errorf("Oops — %s is a built-in Tricks module, so there is nothing to install.\nFix: write use %s at the top of your file.", request.name, request.name)
	}
	if cached, version, ok := in.findInCache(request.name, request.constraint); ok {
		staged, err := stageCopy(cached)
		// Only the official library can be cached under an
		// official name (direct installs of that name refuse),
		// so a cached web is the official web.
		return staged, "cache:" + request.name + "@" + version, "", IsOfficialName(request.name), err
	}
	// Remember what was available but did not satisfy the
	// constraint, so a registry failure can name needed vs
	// available instead of silently installing the wrong
	// version (or a bare network error).
	var available []string
	available = append(available, in.cachedVersions(request.name)...)
	if bundled := in.bundledLib(request.name); bundled != "" {
		if info, err := ValidateLib(bundled); err == nil {
			if request.constraint == "" || AllowsText(request.constraint, info.Version) {
				staged, err := stageCopy(bundled)
				return staged, "bundled:" + request.name, "", IsOfficialName(request.name), err
			}
			available = append(available, info.Version+" (bundled)")
		}
	}
	staged, source, expected, official, err := in.fetchRegistry(request)
	if err != nil && request.constraint != "" && len(available) > 0 {
		return "", "", "", false, fmt.Errorf("Oops — this project needs %s %s, but only %s is available here, and the registry could not provide a matching version (%v). Nothing was installed.\nFix: check your internet connection and try again, or change the needs line in tricks.info to a version that is available.", request.name, request.constraint, strings.Join(available, ", "), err)
	}
	return staged, source, expected, official, err
}

// cachedVersions lists every version of a library in the user
// cache, newest first, satisfying or not.
func (in *installer) cachedVersions(name string) []string {
	cache, err := in.opts.cacheDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(cache, name))
	if err != nil {
		return nil
	}
	var versions []Version
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if parsed, err := ParseVersion(cacheVersionOf(entry.Name())); err == nil {
			versions = append(versions, parsed)
		}
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].Compare(versions[j]) > 0 })
	texts := make([]string, len(versions))
	for i, version := range versions {
		texts[i] = version.String() + " (cache)"
	}
	return texts
}

func stageCopy(src string) (string, error) {
	staged, err := os.MkdirTemp("", "tiki-lib-*")
	if err != nil {
		return "", fmt.Errorf("Oops — I could not create a staging folder: %w", err)
	}
	if err := copyDir(src, staged); err != nil {
		os.RemoveAll(staged)
		return "", err
	}
	return staged, nil
}

func (in *installer) fetchLocal(request spec) (string, string, error) {
	src := request.source
	if !filepath.IsAbs(src) {
		src = filepath.Join(in.dir, src)
	}
	stat, err := os.Stat(src)
	if err != nil || !stat.IsDir() {
		return "", "", fmt.Errorf("Oops — I can't find the library folder %q.\nFix: check the path, then try again. A library folder holds tricks.info and its entry .trx file.", request.source)
	}
	staged, err := stageCopy(src)
	if err != nil {
		return "", "", err
	}
	return staged, request.source, nil
}

// fetchRegistry resolves a bare name through the registry
// index: pick the version, then fetch its repository (or the
// subfolder inside it) at the entry's ref. The lock records
// that repository source, so reproducing a locked project does
// not need the registry.
func (in *installer) fetchRegistry(request spec) (string, string, string, bool, error) {
	index, err := LoadRegistry(in.opts)
	if err != nil {
		return "", "", "", false, err
	}
	lib, ok := index.Find(request.name)
	if !ok {
		return "", "", "", false, &notInRegistryError{name: request.name}
	}
	selected, err := SelectVersion(lib, request.constraint)
	if err != nil {
		return "", "", "", false, err
	}
	staged, source, err := in.fetchGitHub(spec{
		raw: request.raw, name: request.name,
		constraint: selected.Version, source: lib.Source(),
		explicit: request.explicit, ref: selected.Ref,
		expectedChecksum: selected.Checksum, official: lib.Official,
	})
	return staged, source, selected.Checksum, lib.Official, err
}

// notInRegistryError is the registry-has-no-such-library error,
// typed so a needs-line source can fall back to direct fetch.
type notInRegistryError struct{ name string }

func (e *notInRegistryError) Error() string {
	return fmt.Sprintf("Oops — the registry has no library called %q.\nFix: tricks tiki search %s looks for similar libraries; or install directly, like: tricks tiki install owner/%s", e.name, e.name, e.name)
}

func isNotInRegistry(err error) bool {
	_, ok := err.(*notInRegistryError)
	return ok
}

func isGitHubSource(source string) bool {
	if strings.HasPrefix(source, "https://github.com/") ||
		strings.HasPrefix(source, "http://github.com/") {
		return true
	}
	// owner/repo[/path][#ref], where owner is not a path piece
	// like "." or "..".
	parts := strings.Split(source, "/")
	return len(parts) >= 2 && parts[0] != "." && parts[0] != ".." &&
		!strings.Contains(source, "\\") && !filepath.IsAbs(source)
}

// githubParts splits a source into owner, repo and the library
// subfolder inside the repo ("" for the repo root). A "#ref"
// suffix is stripped here; fetchGitHub reads it separately.
func githubParts(source string) (owner, repo, sub string, ok bool) {
	text := source
	if hash := strings.Index(text, "#"); hash >= 0 {
		text = text[:hash]
	}
	text = strings.TrimPrefix(text, "https://github.com/")
	text = strings.TrimPrefix(text, "http://github.com/")
	text = strings.Trim(text, "/")
	parts := strings.Split(text, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	owner = parts[0]
	repo = strings.TrimSuffix(parts[1], ".git")
	if repo == "" {
		return "", "", "", false
	}
	if len(parts) > 2 {
		sub = strings.Join(parts[2:], "/")
		if !validRegistryPath(sub) {
			return "", "", "", false
		}
	}
	return owner, repo, sub, true
}

func (in *installer) fetchGitHub(request spec) (string, string, error) {
	owner, repo, sub, ok := githubParts(request.source)
	if !ok {
		return "", "", fmt.Errorf("Oops — %q is not a GitHub repository I understand.\nFix: write it like: tricks tiki install owner/repo, tricks tiki install owner/repo/path, or tricks tiki install https://github.com/owner/repo", request.source)
	}
	ref := request.ref
	if ref == "" {
		if hash := strings.Index(request.source, "#"); hash >= 0 {
			ref = request.source[hash+1:]
		}
	}
	refs := []string{"main"}
	if ref != "" {
		refs = []string{ref}
	} else if request.constraint != "" {
		if constraint, err := ParseConstraint(request.constraint); err == nil && constraint.Exact != nil {
			refs = []string{"v" + constraint.Exact.String(), constraint.Exact.String()}
		}
	}
	var lastErr error
	for _, candidate := range refs {
		url := fmt.Sprintf("%s/%s/%s/zip/%s", in.opts.githubBase(), owner, repo, candidate)
		staged, err := in.downloadZipSub(url, sub)
		if err == nil {
			source := owner + "/" + repo
			if sub != "" {
				source += "/" + sub
			}
			// Record a non-tag ref in the source so a locked
			// project can reproduce without the registry.
			if ref != "" && request.constraint != "" &&
				ref != "v"+request.constraint && ref != request.constraint {
				source += "#" + ref
			}
			return staged, source, nil
		}
		lastErr = err
	}
	return "", "", fmt.Errorf("Oops — I could not download %s/%s from GitHub (%v).\nFix: check the repository name, the version, and your internet connection, then try again.", owner, repo, lastErr)
}

// MaxDownloadBytes caps a repository zip download. The
// extracted library itself is capped much smaller
// (MaxLibBytes); a subfolder library may live in a bigger repo.
// 64 MiB: an official library with vendored dependencies
// (tui) lives in the Tricks repository itself, so the repo
// zip carries the whole vendor tree compressed.
const MaxDownloadBytes = 64 << 20 // 64 MiB

// downloadZip fetches a GitHub repo zip and extracts it safely:
// one top folder is stripped, paths may not escape the staging
// folder, links and executables are rejected, sizes are capped.
func (in *installer) downloadZip(url string) (string, error) {
	return in.downloadZipSub(url, "")
}

// downloadZipSub is downloadZip for a library living in a
// subfolder of the repository: only files under sub are
// extracted (and capped and checked); the rest of the repo is
// ignored, so official libraries can live in the Tricks repo
// itself, like libs/greet.
func (in *installer) downloadZipSub(url, sub string) (string, error) {
	response, err := in.opts.httpClient().Get(url)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, MaxDownloadBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxDownloadBytes {
		return "", fmt.Errorf("the download is larger than %d bytes", MaxDownloadBytes)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("the download is not a zip file: %w", err)
	}
	staged, err := os.MkdirTemp("", "tiki-lib-*")
	if err != nil {
		return "", err
	}
	fail := func(err error) (string, error) {
		os.RemoveAll(staged)
		return "", err
	}
	var total int64
	count := 0
	for _, file := range reader.File {
		if strings.Contains(file.Name, "..") || strings.Contains(file.Name, "\\") {
			return fail(fmt.Errorf("the zip contains a path outside the library: %s", file.Name))
		}
		name := path.Clean(file.Name)
		// GitHub zips wrap everything in one top folder.
		if slash := strings.Index(name, "/"); slash >= 0 {
			name = name[slash+1:]
		} else {
			continue
		}
		if name == "" || name == "." {
			continue
		}
		if sub != "" {
			if name == sub {
				continue
			}
			if !strings.HasPrefix(name, sub+"/") {
				continue // outside the library subfolder: not ours
			}
			name = strings.TrimPrefix(name, sub+"/")
			if name == "" {
				continue
			}
		}
		if strings.HasPrefix(name, "../") || name == ".." || path.IsAbs(name) {
			return fail(fmt.Errorf("the zip contains a path outside the library: %s", file.Name))
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fail(fmt.Errorf("the zip contains a link (%s), which Tiki does not install", name))
		}
		if strings.HasPrefix(name, ".git/") {
			continue
		}
		dest := filepath.Join(staged, filepath.FromSlash(name))
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return fail(err)
			}
			continue
		}
		if bannedLibFile(name) {
			return fail(fmt.Errorf("the library contains %s, which looks executable; Tiki never installs executable files (a native library ships Go source, never a binary)", name))
		}
		if file.UncompressedSize64 > MaxLibFileBytes {
			return fail(fmt.Errorf("%s in the library is larger than %d bytes", name, MaxLibFileBytes))
		}
		total += int64(file.UncompressedSize64)
		count++
		if total > MaxLibBytes || count > MaxLibFiles {
			return fail(fmt.Errorf("the library is too large to install"))
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fail(err)
		}
		rc, err := file.Open()
		if err != nil {
			return fail(err)
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return fail(err)
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, MaxLibFileBytes+1))
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return fail(copyErr)
		}
		if closeErr != nil {
			return fail(closeErr)
		}
	}
	return staged, nil
}

// cachePath is where one exact library version lives in the
// user cache.
func (in *installer) cachePath(entry LockEntry) (string, bool) {
	cache, err := in.opts.cacheDir()
	if err != nil {
		return "", false
	}
	dir := filepath.Join(cache, entry.Name, entry.Version+"-"+entry.Checksum[:12])
	if stat, err := os.Stat(dir); err == nil && stat.IsDir() {
		return dir, true
	}
	return "", false
}

// findInCache finds the newest cached version matching a
// constraint. Prereleases are only found when asked for
// exactly, matching registry selection.
func (in *installer) findInCache(name, constraint string) (dir, version string, ok bool) {
	cache, err := in.opts.cacheDir()
	if err != nil {
		return "", "", false
	}
	entries, err := os.ReadDir(filepath.Join(cache, name))
	if err != nil {
		return "", "", false
	}
	var best Version
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		versionText := cacheVersionOf(entry.Name())
		parsed, err := ParseVersion(versionText)
		if err != nil || !AllowsText(constraint, versionText) {
			continue
		}
		if parsed.IsPrerelease() && constraint != versionText {
			continue
		}
		if !ok || parsed.Compare(best) > 0 {
			best = parsed
			version = versionText
			dir = filepath.Join(cache, name, entry.Name())
			ok = true
		}
	}
	return dir, version, ok
}

// cacheVersionOf extracts the version from a cache folder name
// "<version>-<checksum12>", prerelease dashes included.
func cacheVersionOf(folder string) string {
	if dash := strings.LastIndex(folder, "-"); dash > 0 && len(folder)-dash-1 == 12 {
		return folder[:dash]
	}
	return folder
}

func (in *installer) placeInCache(info *Info, checksum, staged string) error {
	cache, err := in.opts.cacheDir()
	if err != nil {
		return err
	}
	dest := filepath.Join(cache, info.Name, info.Version+"-"+checksum[:12])
	if existing, err := ChecksumDir(dest); err == nil && existing == checksum {
		return nil
	}
	return replaceDir(staged, dest)
}

// bundledLib finds a bundled official library by name: the
// explicit BundledDir, TRICKS_LIBS, a libs folder beside the
// tricks program or one level up, then libs/ near the project.
func (in *installer) bundledLib(name string) string {
	var roots []string
	if in.opts.BundledDir != "" {
		roots = append(roots, in.opts.BundledDir)
	}
	if env := os.Getenv("TRICKS_LIBS"); env != "" {
		roots = append(roots, env)
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots,
			filepath.Join(filepath.Dir(exe), "libs"),
			filepath.Join(filepath.Dir(exe), "..", "libs"))
	}
	roots = append(roots,
		filepath.Join(in.dir, "libs"),
		filepath.Join(in.dir, "..", "libs"),
		filepath.Join(in.dir, "..", "..", "libs"))
	for _, root := range roots {
		candidate := filepath.Join(root, name)
		if stat, err := os.Stat(filepath.Join(candidate, "tricks.info")); err == nil && !stat.IsDir() {
			return candidate
		}
	}
	return ""
}

// replaceDir puts src's contents at dest, replacing what was
// there. It stages beside dest and renames, so a failure does
// not leave a half-written library.
func replaceDir(src, dest string) error {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("Oops — I could not create the folder %q: %w", parent, err)
	}
	staged, err := os.MkdirTemp(parent, ".tiki-stage-*")
	if err != nil {
		return fmt.Errorf("Oops — I could not create a staging folder in %q: %w", parent, err)
	}
	defer os.RemoveAll(staged)
	if err := copyDir(src, staged); err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return fmt.Errorf("Oops — I could not replace %q: %w", dest, err)
	}
	if err := os.Rename(staged, dest); err != nil {
		return fmt.Errorf("Oops — I could not move the library into %q: %w", dest, err)
	}
	return nil
}

// writeNeeds records the lock as needs lines in tricks.info,
// preserving every other line exactly.
func (in *installer) writeNeeds() error {
	path := filepath.Join(in.dir, "tricks.info")
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		content = []byte("name " + strconv.Quote(filepath.Base(filepath.Clean(in.dir))) + "\nversion \"0.1.0\"\nentry \"main.trx\"\n")
	} else if err != nil {
		return fmt.Errorf("Oops — I could not read %q: %w", path, err)
	}
	locked := map[string]LockEntry{}
	for _, entry := range in.lock {
		locked[entry.Name] = entry
	}
	var lines []string
	written := map[string]bool{}
	for _, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if strings.HasPrefix(line, "needs ") {
			fields, err := splitQuoted(strings.TrimSpace(strings.TrimPrefix(line, "needs ")))
			if err == nil && len(fields) >= 1 {
				if entry, ok := locked[fields[0]]; ok {
					if in.preserveNeeds[entry.Name] {
						// The install honoured this line as
						// written; keep it byte for byte.
						lines = append(lines, strings.TrimRight(raw, "\r"))
					} else {
						lines = append(lines, needsLine(entry))
					}
					written[entry.Name] = true
					continue
				}
				continue // a needs line for a removed library goes away
			}
		}
		lines = append(lines, strings.TrimRight(raw, "\r"))
	}
	// Drop trailing blank lines, then append new needs lines.
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	for _, entry := range in.lock {
		if !written[entry.Name] {
			lines = append(lines, needsLine(entry))
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func needsLine(entry LockEntry) string {
	line := fmt.Sprintf("needs %s %s", entry.Name, strconv.Quote(entry.Version))
	// An official library resolves by name (bundled, then the
	// registry), so its needs line carries no source: a source
	// would make it look like a direct third-party install.
	if entry.Source != "" && !entry.Official && !strings.HasPrefix(entry.Source, "cache:") &&
		!strings.HasPrefix(entry.Source, "bundled:") {
		line += " from " + strconv.Quote(entry.Source)
	}
	return line
}

// List returns the project's installed libraries, from the lock
// when there is one, else by scanning tiki_libs.
func List(opts Options) ([]LockEntry, error) {
	dir := opts.projectDir()
	lock, err := ReadLock(dir)
	if err != nil {
		return nil, err
	}
	if len(lock) > 0 {
		return lock, nil
	}
	entries, err := os.ReadDir(filepath.Join(dir, LibsDirName))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not list %q: %w", filepath.Join(dir, LibsDirName), err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, err := ValidateLib(filepath.Join(dir, LibsDirName, entry.Name()))
		if err != nil {
			continue
		}
		checksum, _ := ChecksumDir(filepath.Join(dir, LibsDirName, entry.Name()))
		lock = append(lock, LockEntry{Name: info.Name, Version: info.Version, Checksum: checksum, Native: info.Native})
	}
	sort.Slice(lock, func(i, j int) bool { return lock[i].Name < lock[j].Name })
	return lock, nil
}

// Remove uninstalls one library: its tiki_libs folder, its lock
// entry and its needs line.
func Remove(opts Options, name string) error {
	dir := opts.projectDir()
	if !ValidLibName(name) {
		return fmt.Errorf("Oops — %q is not a library name.\nFix: write it like: tricks tiki remove greet", name)
	}
	lock, err := ReadLock(dir)
	if err != nil {
		return err
	}
	_, locked := FindLock(lock, name)
	libDir := filepath.Join(dir, LibsDirName, name)
	_, statErr := os.Stat(libDir)
	if !locked && statErr != nil {
		return fmt.Errorf("Oops — %s is not installed in this project.\nFix: tricks tiki list shows what is installed.", name)
	}
	if err := os.RemoveAll(libDir); err != nil {
		return fmt.Errorf("Oops — I could not remove %q: %w", libDir, err)
	}
	// Drop the folder entirely when it becomes empty.
	os.Remove(filepath.Join(dir, LibsDirName))
	var kept []LockEntry
	for _, entry := range lock {
		if entry.Name != name {
			kept = append(kept, entry)
		}
	}
	if err := WriteLock(dir, kept); err != nil {
		return err
	}
	installer := &installer{opts: opts, dir: dir, lock: kept}
	if err := installer.writeNeeds(); err != nil {
		return err
	}
	fmt.Fprintf(opts.stdout(), "Removed %s.\n", name)
	return nil
}

// Describe returns display lines for tricks tiki info: the
// installed library if present, else a cached or bundled one.
func Describe(opts Options, name string) (string, error) {
	dir := opts.projectDir()
	if !ValidLibName(name) {
		return "", fmt.Errorf("Oops — %q is not a library name.\nFix: write it like: tricks tiki info greet", name)
	}
	if IsStdlib(name) {
		return fmt.Sprintf("%s is part of the Tricks standard library. Just write use %s at the top of a file; nothing to install.\n", name, name), nil
	}
	if IsReserved(name) {
		return fmt.Sprintf("%s is a built-in Tricks module. Write use %s at the top of a file; nothing to install.\n", name, name), nil
	}
	installer := &installer{opts: opts, dir: dir}
	candidates := []struct {
		where string
		dir   string
	}{
		{"installed in " + filepath.Join(LibsDirName, name), filepath.Join(dir, LibsDirName, name)},
	}
	if cached, _, ok := installer.findInCache(name, ""); ok {
		candidates = append(candidates, struct {
			where string
			dir   string
		}{"in the user cache (not installed in this project)", cached})
	}
	if bundled := installer.bundledLib(name); bundled != "" {
		candidates = append(candidates, struct {
			where string
			dir   string
		}{"bundled with Tricks (not installed in this project)", bundled})
	}
	for _, candidate := range candidates {
		info, err := ValidateLib(candidate.dir)
		if err != nil {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s %s — %s\n", info.Name, info.Version, candidate.where)
		if info.Description != "" {
			fmt.Fprintf(&b, "%s\n", info.Description)
		}
		fmt.Fprintf(&b, "Entry: %s\n", info.Entry)
		if IsOfficialName(info.Name) {
			b.WriteString("Official Library: reviewed and shipped with Tricks. Install it with a simple: tricks tiki install " + info.Name + "\n")
		} else if info.Native {
			b.WriteString("Native: yes — Go code in its go folder runs with your program. Installing it needs --allow-native.\n")
		}
		if lock, err := ReadLock(dir); err == nil {
			if entry, ok := FindLock(lock, name); ok {
				fmt.Fprintf(&b, "Locked: %s from %s\nChecksum: %s\n", entry.Version, entry.Source, entry.Checksum)
			}
		}
		if len(info.Dependencies) > 0 {
			b.WriteString("Needs:")
			for _, dep := range info.Dependencies {
				fmt.Fprintf(&b, " %s %s;", dep.Name, dep.Constraint)
			}
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "Use it with: use %s\n", info.Name)
		return b.String(), nil
	}
	return describeRegistry(opts, name)
}

// describeRegistry shows what the registry knows about a
// library that is not installed, cached or bundled here.
func describeRegistry(opts Options, name string) (string, error) {
	index, err := LoadRegistry(opts)
	if err != nil {
		return "", err
	}
	lib, ok := index.Find(name)
	if !ok {
		return "", fmt.Errorf("Oops — the registry has no library called %q.\nFix: tricks tiki search %s looks for similar libraries.", name, name)
	}
	var b strings.Builder
	latest := lib.LatestStable()
	if latest != "" {
		fmt.Fprintf(&b, "%s %s — in the registry (not installed in this project)\n", lib.Name, latest)
	} else {
		fmt.Fprintf(&b, "%s — in the registry, prereleases only (not installed in this project)\n", lib.Name)
	}
	fmt.Fprintf(&b, "%s\n", lib.Description)
	fmt.Fprintf(&b, "Versions: %s\n", strings.Join(lib.SortedVersions(), ", "))
	fmt.Fprintf(&b, "Source: %s\n", lib.Source())
	if lib.Docs != "" {
		fmt.Fprintf(&b, "Docs: %s\n", lib.Docs)
	}
	if lib.Official {
		b.WriteString("Official Library: reviewed and shipped with Tricks.\n")
	} else if lib.Native {
		b.WriteString("Native: yes — Go code that runs with your program. Installing it needs --allow-native.\n")
	}
	if len(lib.Keywords) > 0 {
		fmt.Fprintf(&b, "Keywords: %s\n", strings.Join(lib.Keywords, ", "))
	}
	if lib.Native && !lib.Official {
		fmt.Fprintf(&b, "Install it with: tricks tiki install %s --allow-native\n", lib.Name)
	} else {
		fmt.Fprintf(&b, "Install it with: tricks tiki install %s\n", lib.Name)
	}
	fmt.Fprintf(&b, "Use it with: use %s\n", lib.Name)
	return b.String(), nil
}

// InstalledLib resolves use <name> in a project: the library
// folder, its info, and its .trx declaration files (entry first,
// then siblings in name order, test files excluded).
func InstalledLib(projectDir, name string) (libDir string, info *Info, files []string, err error) {
	libDir = filepath.Join(projectDir, LibsDirName, name)
	if stat, statErr := os.Stat(libDir); statErr != nil || !stat.IsDir() {
		return "", nil, nil, fmt.Errorf("missing")
	}
	info, err = ValidateLib(libDir)
	if err != nil {
		return "", nil, nil, err
	}
	if info.Name != name {
		return "", nil, nil, fmt.Errorf("Oops — %s holds the library %s, not %s.\nFix: remove that folder and run tricks tiki install %s.", libDir, info.Name, name, name)
	}
	entry := filepath.Join(libDir, filepath.FromSlash(info.Entry))
	files = append(files, entry)
	entries, err := os.ReadDir(libDir)
	if err != nil {
		return "", nil, nil, err
	}
	var siblings []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".trx") ||
			strings.HasSuffix(e.Name(), "_test.trx") {
			continue
		}
		path := filepath.Join(libDir, e.Name())
		if filepath.Clean(path) != filepath.Clean(entry) {
			siblings = append(siblings, path)
		}
	}
	sort.Strings(siblings)
	files = append(files, siblings...)
	return libDir, info, files, nil
}
