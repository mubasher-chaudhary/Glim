// Package tiki is Tiki, the Tricks package manager (Phase 1:
// pure-Tricks libraries; Phase 2: the central registry). It installs libraries into a project's
// tiki_libs folder, pins exact versions and SHA-256 checksums in
// tricks.lock, and records dependencies as needs lines in
// tricks.info. Installing never runs code: a library is data
// (.trx declarations, docs) until a program uses it.
//
// Sources: a local folder, a GitHub repository (owner/repo, an
// https://github.com/... URL, or owner/repo/path for a library
// in a subfolder, optionally @version), a library already in
// the user cache, a bundled official library shipped beside the
// tricks program, or the central registry index (registry.go),
// which is how a bare name like `tiki install greet` resolves.
// Phase 3 adds native Go-backed libraries (native.go): api.trx
// declarations plus a go/ package, installed only with explicit
// --allow-native consent. See docs/tiki.md.
package tiki

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/diag"
)

// StdlibNames are the Standard Library modules: they ship with
// the language, are versioned with it, and are always available
// with a use line — never installed through Tiki. See
// docs/stdlib.md.
var StdlibNames = []string{"files", "json", "http", "time", "math", "env", "text", "uuid"}

// IsStdlib reports whether name is a Standard Library module.
func IsStdlib(name string) bool {
	for _, module := range StdlibNames {
		if name == module {
			return true
		}
	}
	return false
}

// ReservedNames are the built-in module names. A library may not
// use one, so use uuid always means the standard library.
var ReservedNames = []string{"files", "json", "http", "time", "math", "env", "text", "uuid", "go"}

// OfficialNames are the Official Library names: reviewed
// libraries that ship with Tricks (bundled, and in the registry
// with "official": true) and install with a simple
// tiki install <name> — no --allow-native flag, even though
// they are native Go code. The name itself is reserved for the
// official library: a third-party library may not call itself
// web or tui, so use web always means the official framework
// and use tui always means the official TUI library.
var OfficialNames = []string{"web", "tui"}

// IsOfficialName reports whether name belongs to an Official
// Library.
func IsOfficialName(name string) bool {
	for _, official := range OfficialNames {
		if name == official {
			return true
		}
	}
	return false
}

// OfficialRepo is the only repository an official registry
// entry may point at.
const OfficialRepo = "mubasher-chaudhary/Tricks"

// IsReserved reports whether name is a built-in module name.
func IsReserved(name string) bool {
	for _, reserved := range ReservedNames {
		if name == reserved {
			return true
		}
	}
	return false
}

// ValidLibName reports whether name may be a library name: small
// letters, numbers and underscores, starting with a letter, so
// use <name> always parses as one word.
func ValidLibName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case i > 0 && (r >= '0' && r <= '9' || r == '_'):
		default:
			return false
		}
	}
	return true
}

// Dependency is one needs line in tricks.info:
//
//	needs greet "1.0.0"
//	needs greet "^1.0" from "mubashir/greet"
//	needs greet "1.0.0" from "../libs/greet"
type Dependency struct {
	Name       string
	Constraint string // exact "1.2.0", caret "^1.2", or "" for any
	Source     string // local path or owner/repo or URL; "" = cache/bundled
}

// Info is a parsed tricks.info file. The same file describes a
// project and a library; a library must also have a valid name,
// a semver version and an entry file.
type Info struct {
	Name        string
	Version     string
	Tricks      string
	Entry       string
	Description string
	// Native is the tricks.info line native yes: this library's
	// api.trx declarations are implemented by Go code in go/.
	Native       bool
	Dependencies []Dependency
	Path         string
}

// ParseInfo parses tricks.info content. Each line is a key and a
// quoted value, except needs lines (see Dependency). Blank lines
// and -- comments are skipped; CRLF is tolerated.
func ParseInfo(path string, content []byte) (*Info, error) {
	info := &Info{Path: path}
	seen := map[string]bool{}
	seenDep := map[string]bool{}
	for index, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		key, rest, found := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		if !found || rest == "" {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("This tricks.info line does not say a value: %s", line),
				"Write each line as a key and a quoted value, like: name \"my-app\"")
		}
		if key == "needs" {
			dep, err := parseNeeds(rest)
			if err != nil {
				return nil, diag.New(path, string(content), index+1, 1,
					err.Error(),
					"Write a dependency like: needs greet \"1.0.0\" from \"owner/greet\"")
			}
			if seenDep[dep.Name] {
				return nil, diag.New(path, string(content), index+1, 1,
					fmt.Sprintf("tricks.info needs %s twice.", dep.Name),
					"Keep one needs line for each library.")
			}
			seenDep[dep.Name] = true
			info.Dependencies = append(info.Dependencies, dep)
			continue
		}
		value := rest
		if strings.HasPrefix(rest, "\"") {
			unquoted, err := strconv.Unquote(rest)
			if err != nil {
				return nil, diag.New(path, string(content), index+1, len(key)+2,
					"This value's quotes do not close properly.",
					"Write the value in double quotes, like: name \"my-app\"")
			}
			value = unquoted
		}
		if seen[key] {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("tricks.info says %s twice.", key),
				"Keep one line for each key: name, version, tricks, entry, description, native.")
		}
		seen[key] = true
		switch key {
		case "name":
			info.Name = value
		case "version":
			info.Version = value
		case "tricks":
			info.Tricks = value
		case "entry":
			info.Entry = value
		case "description":
			info.Description = value
		case "native":
			switch value {
			case "yes":
				info.Native = true
			case "no":
				info.Native = false
			default:
				return nil, diag.New(path, string(content), index+1, len(key)+2,
					fmt.Sprintf("native says %q, but it is a yes/no line.", value),
					"Write native yes for a native library (api.trx plus a go folder), or leave the line out for a pure library.")
			}
		default:
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("I don't know the tricks.info key %q.", key),
				"The keys are name, version, tricks, entry, description, native and needs, like: entry \"main.trx\"")
		}
	}
	if info.Entry != "" {
		if filepath.IsAbs(info.Entry) || !strings.HasSuffix(info.Entry, ".trx") ||
			strings.Contains(info.Entry, "..") {
			return nil, diag.New(path, string(content), 1, 1,
				fmt.Sprintf("The entry %q is not a .trx file in this project.", info.Entry),
				"Name the entry file in this folder, like: entry \"main.trx\"")
		}
	}
	return info, nil
}

// parseNeeds parses the part after "needs": name "constraint"
// with an optional from "source".
func parseNeeds(rest string) (Dependency, error) {
	fields, err := splitQuoted(rest)
	if err != nil {
		return Dependency{}, err
	}
	if len(fields) != 2 && len(fields) != 4 {
		return Dependency{}, fmt.Errorf("This needs line is not complete: needs %s", rest)
	}
	dep := Dependency{Name: fields[0], Constraint: fields[1]}
	if !ValidLibName(dep.Name) {
		return Dependency{}, fmt.Errorf("%q is not a library name Tiki can use.", dep.Name)
	}
	if dep.Constraint != "" {
		if _, err := ParseConstraint(dep.Constraint); err != nil {
			return Dependency{}, err
		}
	}
	if len(fields) == 4 {
		if fields[2] != "from" {
			return Dependency{}, fmt.Errorf("This needs line says %q where from belongs.", fields[2])
		}
		dep.Source = fields[3]
	}
	return dep, nil
}

// splitQuoted splits a line on spaces, keeping quoted values as
// one unquoted field.
func splitQuoted(line string) ([]string, error) {
	var fields []string
	rest := strings.TrimSpace(line)
	for rest != "" {
		if rest[0] == '"' {
			end := 1
			for end < len(rest) && rest[end] != '"' {
				if rest[end] == '\\' {
					end++
				}
				end++
			}
			if end >= len(rest) {
				return nil, fmt.Errorf("This value's quotes do not close properly: %s", line)
			}
			value, err := strconv.Unquote(rest[:end+1])
			if err != nil {
				return nil, fmt.Errorf("This value's quotes do not close properly: %s", line)
			}
			fields = append(fields, value)
			rest = strings.TrimSpace(rest[end+1:])
			continue
		}
		field, tail, _ := strings.Cut(rest, " ")
		fields = append(fields, field)
		rest = strings.TrimSpace(tail)
	}
	return fields, nil
}

// ReadInfo reads dir/tricks.info. A missing file is (nil, nil).
func ReadInfo(dir string) (*Info, error) {
	path := filepath.Join(dir, "tricks.info")
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not read %q: %w", path, err)
	}
	return ParseInfo(path, content)
}

// Version is a semantic version x.y.z, optionally a prerelease
// like 1.2.0-beta.1. A prerelease sorts before its release and
// is only ever selected when asked for exactly.
type Version struct {
	Major, Minor, Patch int
	Pre                 string // prerelease part after "-", "" for a release
}

func (v Version) String() string {
	text := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.Pre != "" {
		text += "-" + v.Pre
	}
	return text
}

// IsPrerelease reports whether this is a prerelease version.
func (v Version) IsPrerelease() bool { return v.Pre != "" }

// Compare orders versions: -1, 0 or 1. 1.2.0-beta < 1.2.0.
func (v Version) Compare(other Version) int {
	if v.Major != other.Major {
		return compareInt(v.Major, other.Major)
	}
	if v.Minor != other.Minor {
		return compareInt(v.Minor, other.Minor)
	}
	if v.Patch != other.Patch {
		return compareInt(v.Patch, other.Patch)
	}
	return comparePrerelease(v.Pre, other.Pre)
}

// comparePrerelease orders prerelease parts the semver way: a
// release beats any prerelease, numeric parts compare as
// numbers and sort before text parts.
func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	aParts, bParts := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		if aParts[i] == bParts[i] {
			continue
		}
		aNum, aErr := strconv.Atoi(aParts[i])
		bNum, bErr := strconv.Atoi(bParts[i])
		switch {
		case aErr == nil && bErr == nil:
			return compareInt(aNum, bNum)
		case aErr == nil:
			return -1
		case bErr == nil:
			return 1
		default:
			return strings.Compare(aParts[i], bParts[i])
		}
	}
	return compareInt(len(aParts), len(bParts))
}

func compareInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// ParseVersion parses "1.2.3" or "1.2.3-beta.1" (a leading v is
// allowed).
func ParseVersion(text string) (Version, error) {
	body := strings.TrimPrefix(strings.TrimSpace(text), "v")
	core, pre, hasPre := strings.Cut(body, "-")
	if hasPre {
		if pre == "" {
			return Version{}, fmt.Errorf("%q is not a version like 1.2.0.", text)
		}
		for _, part := range strings.Split(pre, ".") {
			if part == "" {
				return Version{}, fmt.Errorf("%q is not a version like 1.2.0.", text)
			}
			for _, r := range part {
				if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
					r >= '0' && r <= '9' || r == '-') {
					return Version{}, fmt.Errorf("%q is not a version like 1.2.0.", text)
				}
			}
		}
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, fmt.Errorf("%q is not a version like 1.2.0.", text)
	}
	var numbers [3]int
	for i, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 || strconv.Itoa(number) != part {
			return Version{}, fmt.Errorf("%q is not a version like 1.2.0.", text)
		}
		numbers[i] = number
	}
	return Version{numbers[0], numbers[1], numbers[2], pre}, nil
}

// Constraint is an exact version or a caret range: ^1.2 means
// >=1.2.0 and <2.0.0; ^0.2 means >=0.2.0 and <0.3.0.
type Constraint struct {
	Text  string
	Exact *Version
	Low   Version // caret lower bound, inclusive
	High  Version // caret upper bound, exclusive
}

// ParseConstraint parses "1.2.0", "^1.2" or "^1.2.3".
func ParseConstraint(text string) (Constraint, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "^") {
		body := strings.TrimPrefix(text, "^")
		parts := strings.Split(body, ".")
		if len(parts) == 2 {
			body += ".0"
		}
		low, err := ParseVersion(body)
		if err != nil {
			return Constraint{}, fmt.Errorf("%q is not a version range like ^1.2.", text)
		}
		high := Version{Major: low.Major + 1}
		if low.Major == 0 {
			high = Version{Minor: low.Minor + 1}
		}
		return Constraint{Text: text, Low: low, High: high}, nil
	}
	exact, err := ParseVersion(text)
	if err != nil {
		return Constraint{}, err
	}
	return Constraint{Text: text, Exact: &exact}, nil
}

// Allows reports whether version satisfies the constraint. An
// empty constraint allows everything.
func (c Constraint) Allows(version Version) bool {
	if c.Exact != nil {
		return version.Compare(*c.Exact) == 0
	}
	if c.Text == "" {
		return true
	}
	// A caret range never picks a prerelease: prereleases are
	// only installed when asked for exactly, like greet@1.2.0-beta.
	if version.IsPrerelease() && !c.Low.IsPrerelease() {
		return false
	}
	return version.Compare(c.Low) >= 0 && version.Compare(c.High) < 0
}

// AllowsText is Allows for a version string; an unparsable
// version is never allowed.
func AllowsText(constraint, version string) bool {
	if strings.TrimSpace(constraint) == "" {
		return true
	}
	parsedConstraint, err := ParseConstraint(constraint)
	if err != nil {
		return false
	}
	parsedVersion, err := ParseVersion(version)
	if err != nil {
		return false
	}
	return parsedConstraint.Allows(parsedVersion)
}
