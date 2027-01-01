package tiki

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// registryServer serves an index plus GitHub-style repo zips
// for the libraries in it, so resolution tests run offline.
// libs maps "owner/repo" to version -> lib folder on disk; the
// zip for ref v<version> (or the entry ref) wraps the lib in
// repo-<ref>/ plus the entry path, like codeload does.
type registryFixture struct {
	index   RegistryIndex
	zips    map[string][]byte // "/owner/repo/zip/<ref>" -> zip bytes
	hits    int
	indexUp bool
}

func zipLib(t *testing.T, libDir, top, sub string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files, err := libFiles(libDir)
	if err != nil {
		t.Fatal(err)
	}
	// Noise outside the library subfolder: must be ignored,
	// even an executable elsewhere in the repo.
	if sub != "" {
		w, _ := zw.Create(top + "/tools/run.exe")
		w.Write([]byte("MZ"))
		w, _ = zw.Create(top + "/README.md")
		w.Write([]byte("# repo\n"))
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(libDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		name := top + "/" + rel
		if sub != "" {
			name = top + "/" + sub + "/" + rel
		}
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (f *registryFixture) server(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			f.hits++
			if !f.indexUp {
				http.Error(w, "down", http.StatusServiceUnavailable)
				return
			}
			data, err := json.Marshal(f.index)
			if err != nil {
				t.Fatal(err)
			}
			w.Write(data)
			return
		}
		if data, ok := f.zips[r.URL.Path]; ok {
			w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
}

// greetFixture builds a registry with greet 1.0.0 and 1.1.0 in
// a subfolder of owner/Tricks, like the real index.
func greetFixture(t *testing.T, root string) (*registryFixture, map[string]string) {
	t.Helper()
	checksums := map[string]string{}
	fixture := &registryFixture{zips: map[string][]byte{}, indexUp: true}
	lib := RegistryLib{
		Name: "greet", Description: "Friendly greetings for CLI apps.",
		Repo: "owner/Tricks", Path: "libs/greet",
		Docs:     "https://example.com/greet/docs",
		Keywords: []string{"greeting", "cli"},
	}
	for _, version := range []string{"1.0.0", "1.1.0"} {
		dir := writeLib(t, filepath.Join(root, "greet-"+version), "greet", version,
			"to greet name\n    give \"Hello "+version+", [name]!\"\n")
		checksum, err := ChecksumDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		checksums[version] = checksum
		ref := "v" + version
		fixture.zips["/owner/Tricks/zip/"+ref] = zipLib(t, dir, "Tricks-"+ref, "libs/greet")
		lib.Versions = append(lib.Versions, RegistryVersion{
			Version: version, Ref: ref, Checksum: checksum,
		})
	}
	fixture.index = RegistryIndex{Version: 1, Libraries: []RegistryLib{lib}}
	return fixture, checksums
}

func TestRegistryIndexValidation(t *testing.T) {
	good := `{"version":1,"libraries":[{"name":"greet","description":"Hi.","repo":"owner/Tricks","path":"libs/greet","docs":"https://example.com","keywords":["cli"],"versions":["1.0.0",{"version":"1.1.0-beta.1","ref":"main","checksum":"` +
		strings.Repeat("a", 64) + `"}]}]}`
	index, err := ParseRegistryIndex([]byte(good))
	if err != nil {
		t.Fatalf("ParseRegistryIndex good: %v", err)
	}
	if index.Libraries[0].Versions[0].Version != "1.0.0" ||
		index.Libraries[0].Source() != "owner/Tricks/libs/greet" {
		t.Errorf("index = %+v", index.Libraries[0])
	}
	for name, bad := range map[string]string{
		"not json":                   `{`,
		"wrong version":              `{"version":2,"libraries":[]}`,
		"reserved name":              `{"version":1,"libraries":[{"name":"json","description":"x","repo":"o/r","versions":["1.0.0"]}]}`,
		"official name not official": `{"version":1,"libraries":[{"name":"web","description":"x","repo":"o/r","versions":["1.0.0"]}]}`,
		"official wrong repo":        `{"version":1,"libraries":[{"name":"web","description":"x","repo":"evil/web","official":true,"versions":[{"version":"1.0.0","checksum":"` + strings.Repeat("a", 64) + `"}]}]}`,
		"official no checksum":       `{"version":1,"libraries":[{"name":"web","description":"x","repo":"mubasher-chaudhary/Tricks","path":"libs/web","official":true,"versions":["1.0.0"]}]}`,
		"duplicate name":             `{"version":1,"libraries":[{"name":"greet","description":"x","repo":"o/r","versions":["1.0.0"]},{"name":"greet","description":"y","repo":"o/r","versions":["1.0.0"]}]}`,
		"bad repo":                   `{"version":1,"libraries":[{"name":"greet","description":"x","repo":"justname","versions":["1.0.0"]}]}`,
		"escaping path":              `{"version":1,"libraries":[{"name":"greet","description":"x","repo":"o/r","path":"../evil","versions":["1.0.0"]}]}`,
		"bad version":                `{"version":1,"libraries":[{"name":"greet","description":"x","repo":"o/r","versions":["1.0"]}]}`,
		"bad checksum":               `{"version":1,"libraries":[{"name":"greet","description":"x","repo":"o/r","versions":[{"version":"1.0.0","checksum":"short"}]}]}`,
		"no versions":                `{"version":1,"libraries":[{"name":"greet","description":"x","repo":"o/r","versions":[]}]}`,
		"unknown field":              `{"version":1,"libraries":[],"surprise":true}`,
	} {
		if _, err := ParseRegistryIndex([]byte(bad)); err == nil {
			t.Errorf("%s: ParseRegistryIndex succeeded, want error", name)
		}
	}
	// The shipped index must always validate, and its official
	// library checksums must match libs/ byte for byte.
	data, err := os.ReadFile(filepath.Join("..", "..", "registry", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	shipped, err := ParseRegistryIndex(data)
	if err != nil {
		t.Fatalf("shipped registry/index.json: %v", err)
	}
	for _, name := range []string{"greet", "web"} {
		lib, ok := shipped.Find(name)
		if !ok || len(lib.Versions) == 0 {
			t.Fatalf("shipped index %s = %+v", name, lib)
		}
		actual, err := ChecksumDir(filepath.Join("..", "..", "libs", name))
		if err != nil {
			t.Fatal(err)
		}
		latest := lib.Versions[len(lib.Versions)-1]
		if latest.Checksum != actual {
			t.Errorf("registry %s latest checksum %s != libs/%s checksum %s; update registry/index.json",
				name, latest.Checksum, name, actual)
		}
	}
	// web is the official framework: native, official, and
	// installable with a simple tiki install web.
	if web, ok := shipped.Find("web"); !ok || !web.Native || !web.Official {
		t.Errorf("shipped index web = %+v, want native official entry", web)
	}
	// uuid is standard library now: it must not be in the
	// registry, or tiki install uuid would find it there.
	if _, ok := shipped.Find("uuid"); ok {
		t.Errorf("shipped index must not list uuid; it is standard library")
	}
}

func TestSelectVersionCaretAndPrerelease(t *testing.T) {
	lib := RegistryLib{Name: "greet", Versions: []RegistryVersion{
		{Version: "1.0.0"}, {Version: "1.2.0"}, {Version: "1.3.0-beta.1"},
		{Version: "2.0.0"}, {Version: "2.1.0-beta"},
	}}
	for constraint, want := range map[string]string{
		"":             "2.0.0", // latest stable, prerelease skipped
		"^1.0":         "1.2.0",
		"1.0.0":        "1.0.0",
		"1.3.0-beta.1": "1.3.0-beta.1", // explicit prerelease
	} {
		selected, err := SelectVersion(lib, constraint)
		if err != nil || selected.Version != want {
			t.Errorf("SelectVersion(%q) = %q, %v; want %q", constraint, selected.Version, err, want)
		}
	}
	if _, err := SelectVersion(lib, "^3.0"); err == nil {
		t.Errorf("SelectVersion(^3.0) succeeded, want error")
	}
	if lib.LatestStable() != "2.0.0" {
		t.Errorf("LatestStable = %q", lib.LatestStable())
	}
}

func TestPrereleaseVersionOrdering(t *testing.T) {
	ordered := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta",
		"1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0"}
	for i := 0; i+1 < len(ordered); i++ {
		a, errA := ParseVersion(ordered[i])
		b, errB := ParseVersion(ordered[i+1])
		if errA != nil || errB != nil {
			t.Fatalf("parse: %v %v", errA, errB)
		}
		if a.Compare(b) >= 0 || a.String() != ordered[i] {
			t.Errorf("%s !< %s", ordered[i], ordered[i+1])
		}
	}
	if AllowsText("^1.0", "1.5.0-beta") {
		t.Errorf("caret range allowed a prerelease")
	}
	if !AllowsText("1.5.0-beta", "1.5.0-beta") {
		t.Errorf("exact prerelease not allowed")
	}
}

func TestSearchAndInfoFromRegistry(t *testing.T) {
	root := t.TempDir()
	fixture, _ := greetFixture(t, root)
	server := fixture.server(t)
	defer server.Close()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		RegistryURL: server.URL + "/index.json", Stdout: &bytes.Buffer{}}

	results, err := Search(opts, "GREET")
	if err != nil || len(results) != 1 || results[0].Name != "greet" || results[0].Version != "1.1.0" {
		t.Errorf("Search(greet) = %+v, %v", results, err)
	}
	results, err = Search(opts, "cli") // keyword match
	if err != nil || len(results) != 1 {
		t.Errorf("Search(cli) = %+v, %v", results, err)
	}
	results, err = Search(opts, "banana")
	if err != nil || len(results) != 0 {
		t.Errorf("Search(banana) = %+v, %v", results, err)
	}
	text, err := Describe(opts, "greet")
	if err != nil || !strings.Contains(text, "in the registry") ||
		!strings.Contains(text, "1.1.0, 1.0.0") ||
		!strings.Contains(text, "owner/Tricks/libs/greet") {
		t.Errorf("Describe = %q, %v", text, err)
	}
	if _, err := Describe(opts, "banana"); err == nil ||
		!strings.Contains(err.Error(), "search") {
		t.Errorf("Describe(banana) err = %v", err)
	}
}

func TestInstallByNameThroughRegistry(t *testing.T) {
	root := t.TempDir()
	fixture, checksums := greetFixture(t, root)
	server := fixture.server(t)
	defer server.Close()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	var out bytes.Buffer
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), GitHubBaseURL: server.URL,
		RegistryURL: server.URL + "/index.json", Stdout: &out}

	// Bare name, no cache, no bundled: registry, latest stable,
	// subfolder extraction, checksum verified.
	lock, err := Install(opts, []string{"greet"})
	if err != nil {
		t.Fatalf("Install greet: %v", err)
	}
	if len(lock) != 1 || lock[0].Version != "1.1.0" ||
		lock[0].Source != "owner/Tricks/libs/greet" ||
		lock[0].Checksum != checksums["1.1.0"] {
		t.Fatalf("lock = %+v", lock)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet", "greet.trx")); err != nil {
		t.Errorf("lib not installed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet", "tools")); !os.IsNotExist(err) {
		t.Errorf("repo noise outside the subfolder was installed")
	}

	// Exact older version through the registry.
	if _, err := Install(opts, []string{"greet@1.0.0"}); err != nil {
		t.Fatalf("Install greet@1.0.0: %v", err)
	}
	// Caret picks the highest satisfying.
	lock, err = Install(opts, []string{"greet@^1.0"})
	if err != nil || lock[0].Version != "1.1.0" {
		t.Fatalf("Install greet@^1.0 = %+v, %v", lock, err)
	}

	// Reproducible install must not consult the registry when
	// the lock and installed copy suffice: take the index down
	// and remove the cache, install with no args still works.
	fixture.indexUp = false
	os.RemoveAll(filepath.Join(root, "cache"))
	out.Reset()
	if _, err := Install(opts, nil); err != nil {
		t.Fatalf("reproduce from lock offline: %v", err)
	}
	if !strings.Contains(out.String(), "already installed") {
		t.Errorf("reproduce output = %q", out.String())
	}
}

func TestRegistryChecksumMismatchIsHardError(t *testing.T) {
	root := t.TempDir()
	fixture, _ := greetFixture(t, root)
	fixture.index.Libraries[0].Versions[1].Checksum = strings.Repeat("b", 64)
	server := fixture.server(t)
	defer server.Close()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), GitHubBaseURL: server.URL,
		RegistryURL: server.URL + "/index.json", Stdout: &bytes.Buffer{}}
	if _, err := Install(opts, []string{"greet"}); err == nil ||
		!strings.Contains(err.Error(), "does not match the checksum in the registry") {
		t.Errorf("checksum mismatch err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet")); !os.IsNotExist(err) {
		t.Errorf("mismatched library was installed")
	}
}

func TestRegistryCacheTTLAndOfflineStale(t *testing.T) {
	root := t.TempDir()
	fixture, _ := greetFixture(t, root)
	server := fixture.server(t)
	defer server.Close()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	opts := Options{ProjectDir: root, CacheDir: filepath.Join(root, "cache"),
		RegistryURL: server.URL + "/index.json", Stdout: &out,
		nowFunc: func() time.Time { return now }}

	if _, err := Search(opts, "greet"); err != nil {
		t.Fatal(err)
	}
	if fixture.hits != 1 {
		t.Fatalf("index hits = %d, want 1", fixture.hits)
	}
	// Fresh cache: no second fetch.
	if _, err := Search(opts, "greet"); err != nil {
		t.Fatal(err)
	}
	if fixture.hits != 1 {
		t.Errorf("fresh cache refetched: hits = %d", fixture.hits)
	}
	// --refresh forces a fetch.
	refresh := opts
	refresh.RegistryRefresh = true
	if _, err := Search(refresh, "greet"); err != nil {
		t.Fatal(err)
	}
	if fixture.hits != 2 {
		t.Errorf("refresh did not fetch: hits = %d", fixture.hits)
	}
	// Stale cache + network down: works, with a note. The cache
	// file mtime is real time, so move the clock past the TTL
	// relative to it.
	stat, err := os.Stat(filepath.Join(root, "cache", "registry", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	now = stat.ModTime().Add(2 * RegistryCacheTTL)
	fixture.indexUp = false
	out.Reset()
	results, err := Search(opts, "greet")
	if err != nil || len(results) != 1 {
		t.Errorf("offline stale Search = %+v, %v", results, err)
	}
	if !strings.Contains(out.String(), "cached index") {
		t.Errorf("offline note missing: %q", out.String())
	}
	// No cache + no network: friendly error.
	opts.CacheDir = filepath.Join(root, "empty-cache")
	if _, err := Search(opts, "greet"); err == nil ||
		!strings.Contains(err.Error(), "could not reach the Tiki registry") {
		t.Errorf("offline no-cache err = %v", err)
	}
	// Plain http to a non-loopback host is refused.
	opts.RegistryURL = "http://example.com/index.json"
	if _, err := Search(opts, "greet"); err == nil ||
		!strings.Contains(err.Error(), "https") {
		t.Errorf("http registry err = %v", err)
	}
}

func TestUpdateFlow(t *testing.T) {
	root := t.TempDir()
	fixture, _ := greetFixture(t, root)
	server := fixture.server(t)
	defer server.Close()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	var out bytes.Buffer
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), GitHubBaseURL: server.URL,
		RegistryURL: server.URL + "/index.json", Stdout: &out}

	if _, err := Install(opts, []string{"greet@1.0.0"}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Update(opts, "greet"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !strings.Contains(out.String(), "Updated greet 1.0.0 -> 1.1.0") {
		t.Errorf("update output = %q", out.String())
	}
	lock, err := ReadLock(project)
	if err != nil || len(lock) != 1 || lock[0].Version != "1.1.0" {
		t.Errorf("lock after update = %+v, %v", lock, err)
	}
	infoText, _ := os.ReadFile(filepath.Join(project, "tricks.info"))
	if !strings.Contains(string(infoText), `needs greet "1.1.0"`) {
		t.Errorf("needs line not updated:\n%s", infoText)
	}
	// Again: already latest, no writes claimed.
	out.Reset()
	if err := Update(opts, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "greet 1.1.0 is already the latest.") {
		t.Errorf("second update output = %q", out.String())
	}
	if err := Update(opts, "banana"); err == nil ||
		!strings.Contains(err.Error(), "not installed") {
		t.Errorf("Update(banana) err = %v", err)
	}
}

func TestUpdateRespectsCaretNeeds(t *testing.T) {
	root := t.TempDir()
	fixture, _ := greetFixture(t, root)
	// Add a 2.0.0 the caret range must not cross.
	dir := writeLib(t, filepath.Join(root, "greet-2.0.0"), "greet", "2.0.0",
		"to greet name\n    give \"Hello 2, [name]!\"\n")
	checksum, _ := ChecksumDir(dir)
	fixture.zips["/owner/Tricks/zip/v2.0.0"] = zipLib(t, dir, "Tricks-v2.0.0", "libs/greet")
	fixture.index.Libraries[0].Versions = append(fixture.index.Libraries[0].Versions,
		RegistryVersion{Version: "2.0.0", Ref: "v2.0.0", Checksum: checksum})
	server := fixture.server(t)
	defer server.Close()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	// Pin the caret range by hand, as a user would.
	infoPath := filepath.Join(project, "tricks.info")
	data, _ := os.ReadFile(infoPath)
	os.WriteFile(infoPath, append(data, []byte("needs greet \"^1.0\"\n")...), 0o644)
	var out bytes.Buffer
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), GitHubBaseURL: server.URL,
		RegistryURL: server.URL + "/index.json", Stdout: &out}
	if _, err := Install(opts, []string{"greet@1.0.0"}); err != nil {
		t.Fatal(err)
	}
	// Install rewrote the needs line to the exact version; put
	// the caret back, then update must stop at 1.1.0.
	data, _ = os.ReadFile(infoPath)
	os.WriteFile(infoPath, []byte(strings.Replace(string(data),
		`needs greet "1.0.0" from "owner/Tricks/libs/greet"`,
		`needs greet "^1.0"`, 1)), 0o644)
	out.Reset()
	if err := Update(opts, "greet"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Updated greet 1.0.0 -> 1.1.0") {
		t.Errorf("caret update output = %q", out.String())
	}
}

func TestCheckLib(t *testing.T) {
	root := t.TempDir()
	good := writeLib(t, filepath.Join(root, "greet"), "greet", "1.0.0",
		"to greet name\n    give \"Hello, [name]!\"\n")
	text, err := CheckLib(Options{}, good, "owner/greet", "")
	if err != nil {
		t.Fatalf("CheckLib good: %v", err)
	}
	for _, want := range []string{"ready for the registry", `"name": "greet"`,
		`"repo": "owner/greet"`, `"ref": "v1.0.0"`, `"checksum": "`} {
		if !strings.Contains(text, want) {
			t.Errorf("CheckLib output missing %q:\n%s", want, text)
		}
	}
	// The printed entry must itself be a valid registry entry.
	start := strings.Index(text, "{")
	var entry RegistryLib
	if err := json.Unmarshal([]byte(text[start:strings.LastIndex(text, "}")+1]), &entry); err != nil {
		t.Errorf("printed entry is not JSON: %v", err)
	}
	// The shipped official library passes its own gate.
	if _, err := CheckLib(Options{}, filepath.Join("..", "..", "libs", "greet"),
		"mubasher-chaudhary/Tricks", "libs/greet"); err != nil {
		t.Errorf("CheckLib libs/greet: %v", err)
	}

	cases := map[string]func(dir string){
		"no description": func(dir string) {
			os.WriteFile(filepath.Join(dir, "tricks.info"),
				[]byte("name \"greet\"\nversion \"1.0.0\"\nentry \"greet.trx\"\n"), 0o644)
		},
		"no readme": func(dir string) { os.Remove(filepath.Join(dir, "README.md")) },
		"no docs":   func(dir string) { os.RemoveAll(filepath.Join(dir, "docs")) },
		"top-level statement": func(dir string) {
			os.WriteFile(filepath.Join(dir, "greet.trx"),
				[]byte("say \"hi\"\n"), 0o644)
		},
		"type error": func(dir string) {
			os.WriteFile(filepath.Join(dir, "greet.trx"),
				[]byte("to greet name\n    give nosuchthing\n"), 0o644)
		},
		"reserved name": func(dir string) {
			os.WriteFile(filepath.Join(dir, "tricks.info"),
				[]byte("name \"json\"\nversion \"1.0.0\"\nentry \"greet.trx\"\ndescription \"x\"\n"), 0o644)
		},
	}
	for name, spoil := range cases {
		dir := writeLib(t, filepath.Join(root, "case-"+strings.ReplaceAll(name, " ", "-")),
			"greet", "1.0.0", "to greet name\n    give \"Hello, [name]!\"\n")
		spoil(dir)
		if _, err := CheckLib(Options{}, dir, "", ""); err == nil {
			t.Errorf("CheckLib %s: succeeded, want error", name)
		}
	}
}
