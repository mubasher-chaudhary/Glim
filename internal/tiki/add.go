package tiki

// Copy-in components (shadcn-style): tiki add @tui/sidebar
// copies the component's Tricks source into the project's
// components/sidebar.trx. The file is the user's from then
// on: edit its prop defaults and default content, and
// use sidebar loads it. Numbered presets copy the same way:
// tiki add @tui/sidebar-01.
//
// Sources, in order: the bundled components/ folder that
// ships with Tricks (offline, no network), then the registry
// index's components section fetched online with its checksum
// verified before anything is written. An existing
// components/<name>.trx is never overwritten without --force.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// ComponentKinds are the copy-in TUI component kinds.
var ComponentKinds = []string{"sidebar", "prompt", "message", "card", "statusbar"}

// KnownComponents lists every official copy-in component and
// numbered preset, for error messages.
var KnownComponents = []string{
	"sidebar", "sidebar-01", "sidebar-02",
	"prompt", "prompt-01", "prompt-02",
	"message", "message-01",
	"card", "card-01", "card-02",
	"statusbar", "statusbar-01",
}

// ComponentDescriptions are the registry descriptions of the
// official components, printed by check-lib.
var ComponentDescriptions = map[string]string{
	"sidebar":      "Side panel with sections, items, values and status dots.",
	"sidebar-01":   "Right info panel: greeting, context and connection status.",
	"sidebar-02":   "Left navigation sidebar with menu items.",
	"prompt":       "Chat prompt with accent bar, placeholder and meta line.",
	"prompt-01":    "Chat prompt preset with model meta line.",
	"prompt-02":    "Search prompt preset with a short meta line.",
	"message":      "One chat message: variant-user accent block or variant-ai plain.",
	"message-01":   "User message preset with accent bar and padding.",
	"card":         "Titled panel with content and footer, dark/light/minimal.",
	"card-01":      "Stat card preset: label, big value, footer note.",
	"card-02":      "Info card preset with light variant.",
	"statusbar":    "Bottom bar with left and right text.",
	"statusbar-01": "Statusbar preset with path and command hints.",
}

// ComponentBase reports whether name is a copy-in component
// (sidebar) or numbered preset (sidebar-01), and returns its
// base kind.
func ComponentBase(name string) (string, bool) {
	for _, kind := range ComponentKinds {
		if name == kind {
			return kind, true
		}
		if strings.HasPrefix(name, kind+"-") {
			rest := name[len(kind)+1:]
			digits := rest != ""
			for _, r := range rest {
				if r < '0' || r > '9' {
					digits = false
				}
			}
			if digits {
				return kind, true
			}
		}
	}
	return "", false
}

// ValidComponentName reports whether name may be copied in.
func ValidComponentName(name string) bool {
	_, ok := ComponentBase(name)
	return ok
}

// ComponentChecksum is the SHA-256 of a component file's
// exact bytes, as recorded in the registry index.
func ComponentChecksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// AddComponent copies one @tui/<name> component into the
// project's components/ folder. It refuses to overwrite an
// existing file unless force is set.
func AddComponent(opts Options, spec string, force bool) error {
	name, ok := strings.CutPrefix(strings.TrimSpace(spec), "@tui/")
	if !ok || !ValidComponentName(name) {
		return fmt.Errorf("Oops — %q is not a component I can copy in.\nFix: write it like: tiki add @tui/sidebar — the components are: %s (numbered presets like @tui/sidebar-01 too).",
			spec, strings.Join(ComponentKinds, ", "))
	}
	dir := opts.projectDir()
	dest := filepath.Join(dir, "components", name+".trx")
	if _, err := os.Stat(dest); err == nil && !force {
		return fmt.Errorf("Oops — components/%s.trx already exists, so I did not touch it. It is your copy; your edits are safe.\nFix: to replace it with the official source again, write: tiki add @tui/%s --force", name, name)
	}
	data, source, err := opts.fetchComponent(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("Oops — I could not create the components folder: %w", err)
	}
	temp := dest + ".tmp"
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		return fmt.Errorf("Oops — I could not write components/%s.trx: %w", name, err)
	}
	if err := os.Rename(temp, dest); err != nil {
		os.Remove(temp)
		return fmt.Errorf("Oops — I could not write components/%s.trx: %w", name, err)
	}
	fmt.Fprintf(opts.stdout(), "Added components/%s.trx (%s). It is yours now: edit its prop defaults and content, then load it with: use %s\n", name, source, name)
	return nil
}

// fetchComponent finds the component source: bundled offline
// first, then the registry online with checksum verification.
func (o *Options) fetchComponent(name string) (data []byte, source string, err error) {
	if bundled := o.bundledComponent(name); bundled != "" {
		data, err := os.ReadFile(bundled)
		if err != nil {
			return nil, "", fmt.Errorf("Oops — I found the bundled component at %q but could not read it: %w", bundled, err)
		}
		return data, "bundled with Tricks", nil
	}
	index, err := LoadRegistry(*o)
	if err != nil {
		return nil, "", err
	}
	entry, found := index.FindComponent(name)
	if !found {
		available := make([]string, 0, len(index.Components))
		for _, component := range index.Components {
			available = append(available, component.Name)
		}
		sort.Strings(available)
		if len(available) == 0 {
			available = KnownComponents
		}
		return nil, "", fmt.Errorf("Oops — the registry has no @tui/%s component.\nFix: the components are: %s. Write it like: tiki add @tui/sidebar", name, strings.Join(available, ", "))
	}
	data, err = o.fetchComponentFile(entry)
	if err != nil {
		return nil, "", err
	}
	if got := ComponentChecksum(data); got != entry.Checksum {
		return nil, "", fmt.Errorf("Oops — the downloaded @tui/%s does not match the checksum in the registry, so I did not write it.\nFix: try again with --refresh; if it keeps happening, the registry entry is wrong and worth reporting.", name)
	}
	return data, "from the registry, checksum verified", nil
}

// bundledComponent finds a bundled component file: the
// explicit ComponentsDir, TRICKS_COMPONENTS, a components
// folder beside the tricks program or one level up, beside
// the bundled libs folder, then near the project (../ and
// ../../, never the project's own components/ — that is the
// destination).
func (o *Options) bundledComponent(name string) string {
	var roots []string
	if o.ComponentsDir != "" {
		roots = append(roots, o.ComponentsDir)
	}
	if env := os.Getenv("TRICKS_COMPONENTS"); env != "" {
		roots = append(roots, env)
	}
	if o.BundledDir != "" {
		roots = append(roots, filepath.Join(o.BundledDir, "..", "components"))
	}
	if exe, err := os.Executable(); err == nil {
		roots = append(roots,
			filepath.Join(filepath.Dir(exe), "components"),
			filepath.Join(filepath.Dir(exe), "..", "components"))
	}
	dir := o.projectDir()
	roots = append(roots,
		filepath.Join(dir, "..", "components"),
		filepath.Join(dir, "..", "..", "components"))
	for _, root := range roots {
		candidate := filepath.Join(root, name+".trx")
		if stat, err := os.Stat(candidate); err == nil && !stat.IsDir() {
			// Never copy the destination onto itself.
			dest := filepath.Join(dir, "components", name+".trx")
			if absCandidate, err1 := filepath.Abs(candidate); err1 == nil {
				if absDest, err2 := filepath.Abs(dest); err2 == nil && absCandidate == absDest {
					continue
				}
			}
			return candidate
		}
	}
	return ""
}

// fetchComponentFile downloads (or reads, for a local
// registry) one component file named by a registry entry.
// The entry path is relative to the repository root; the
// registry index lives at registry/index.json in that root.
func (o *Options) fetchComponentFile(entry RegistryComponent) ([]byte, error) {
	source := o.registrySource()
	if !strings.Contains(source, "://") {
		root := filepath.Dir(source)
		if filepath.Base(root) == "registry" {
			root = filepath.Dir(root)
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.Path)))
		if err != nil {
			return nil, fmt.Errorf("Oops — I could not read the component file for @tui/%s beside the registry index.\nFix: check TRICKS_REGISTRY, or unset it to use the official registry.", entry.Name)
		}
		return data, nil
	}
	base := source
	if strings.HasSuffix(base, "/registry/index.json") {
		base = strings.TrimSuffix(base, "/registry/index.json")
	} else {
		base = path.Dir(base)
	}
	fileURL := base + "/" + entry.Path
	parsed, err := url.Parse(fileURL)
	if err != nil || (parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname()))) {
		return nil, fmt.Errorf("Oops — the component address %q is not one I will fetch.\nFix: check TRICKS_REGISTRY, or unset it to use the official registry.", fileURL)
	}
	request, err := http.NewRequest(http.MethodGet, fileURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := o.httpClient().Do(request)
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not download @tui/%s (%v).\nFix: check your internet connection, then try again. Bundled components work offline.", entry.Name, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Oops — downloading @tui/%s answered %s.\nFix: try again with --refresh.", entry.Name, response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// ComponentRegistryEntries builds the registry components
// section for every .trx file in a components folder, at the
// given version, with checksums of the exact file bytes.
// check-lib prints these for the official components so the
// index never carries a hand-invented checksum.
func ComponentRegistryEntries(dir, version string, descriptions map[string]string) ([]RegistryComponent, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var components []RegistryComponent
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".trx") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".trx")
		if !ValidComponentName(name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		components = append(components, RegistryComponent{
			Name:        name,
			Description: descriptions[name],
			Version:     version,
			Checksum:    ComponentChecksum(data),
			Path:        "components/" + entry.Name(),
		})
	}
	sort.Slice(components, func(i, j int) bool {
		return componentOrder(components[i].Name) < componentOrder(components[j].Name)
	})
	return components, nil
}

func componentOrder(name string) int {
	for i, known := range KnownComponents {
		if known == name {
			return i
		}
	}
	return len(KnownComponents)
}
