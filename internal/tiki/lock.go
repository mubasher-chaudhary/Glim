package tiki

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/diag"
)

// LockEntry is one pinned library in tricks.lock: the exact
// version that was installed, where it came from, and the
// SHA-256 checksum of its contents.
type LockEntry struct {
	Name     string
	Version  string
	Source   string
	Checksum string
	// Native records that this library is native Go code and
	// that installing it was explicitly allowed (--allow-native),
	// or that it is an official native library.
	Native bool
	// Official records an Official Library: reviewed, shipped
	// with Tricks, installed with a simple tiki install <name>.
	Official bool
}

// LockFileName is the lock file in a project folder.
const LockFileName = "tricks.lock"

// LibsDirName is the folder installed libraries live in, inside
// the project, so a project is self-contained.
const LibsDirName = "tiki_libs"

// ParseLock parses tricks.lock content:
//
//	-- tricks.lock — exact library versions. Do not edit by hand.
//	lib greet "1.0.0" from "mubashir/greet" checksum "abc123..."
func ParseLock(path string, content []byte) ([]LockEntry, error) {
	var entries []LockEntry
	seen := map[string]bool{}
	for index, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		fields, err := splitQuoted(line)
		// Trailing flags: "native yes" and/or "official yes",
		// in that order.
		flags := fields
		native, official := false, false
		if len(flags) >= 9 && flags[len(flags)-2] == "official" && flags[len(flags)-1] == "yes" {
			official = true
			flags = flags[:len(flags)-2]
		}
		if len(flags) >= 9 && flags[len(flags)-2] == "native" && flags[len(flags)-1] == "yes" {
			native = true
			flags = flags[:len(flags)-2]
		}
		if err != nil || len(flags) != 7 || fields[0] != "lib" ||
			fields[3] != "from" || fields[5] != "checksum" {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("This tricks.lock line is not one Tiki wrote: %s", line),
				"Do not edit tricks.lock by hand. Delete it and run tricks tiki install to rebuild it.")
		}
		entry := LockEntry{Name: fields[1], Version: fields[2], Source: fields[4], Checksum: fields[6], Native: native, Official: official}
		if !ValidLibName(entry.Name) {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("%q is not a library name Tiki can use.", entry.Name),
				"Do not edit tricks.lock by hand. Delete it and run tricks tiki install to rebuild it.")
		}
		if _, err := ParseVersion(entry.Version); err != nil {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("The locked version of %s is not a version like 1.2.0.", entry.Name),
				"Do not edit tricks.lock by hand. Delete it and run tricks tiki install to rebuild it.")
		}
		if len(entry.Checksum) != 64 {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("The locked checksum of %s is not a SHA-256 checksum.", entry.Name),
				"Do not edit tricks.lock by hand. Delete it and run tricks tiki install to rebuild it.")
		}
		if _, err := hex.DecodeString(entry.Checksum); err != nil {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("The locked checksum of %s is not a SHA-256 checksum.", entry.Name),
				"Do not edit tricks.lock by hand. Delete it and run tricks tiki install to rebuild it.")
		}
		if seen[entry.Name] {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("tricks.lock lists %s twice.", entry.Name),
				"Do not edit tricks.lock by hand. Delete it and run tricks tiki install to rebuild it.")
		}
		seen[entry.Name] = true
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, nil
}

// FormatLock renders lock entries, sorted by name.
func FormatLock(entries []LockEntry) string {
	sorted := append([]LockEntry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	var b strings.Builder
	b.WriteString("-- tricks.lock — exact library versions and checksums.\n")
	b.WriteString("-- Written by Tiki. Do not edit by hand; run tricks tiki install.\n")
	for _, entry := range sorted {
		fmt.Fprintf(&b, "lib %s %s from %s checksum %s",
			entry.Name, strconv.Quote(entry.Version),
			strconv.Quote(entry.Source), strconv.Quote(entry.Checksum))
		if entry.Native {
			b.WriteString(" native yes")
		}
		if entry.Official {
			b.WriteString(" official yes")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ReadLock reads dir/tricks.lock. A missing file is (nil, nil).
func ReadLock(dir string) ([]LockEntry, error) {
	path := filepath.Join(dir, LockFileName)
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not read %q: %w", path, err)
	}
	return ParseLock(path, content)
}

// WriteLock writes dir/tricks.lock, or removes it when empty.
func WriteLock(dir string, entries []LockEntry) error {
	path := filepath.Join(dir, LockFileName)
	if len(entries) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("Oops — I could not remove %q: %w", path, err)
		}
		return nil
	}
	if err := os.WriteFile(path, []byte(FormatLock(entries)), 0o644); err != nil {
		return fmt.Errorf("Oops — I could not write %q: %w", path, err)
	}
	return nil
}

// FindLock returns the lock entry for name, if any.
func FindLock(entries []LockEntry, name string) (LockEntry, bool) {
	for _, entry := range entries {
		if entry.Name == name {
			return entry, true
		}
	}
	return LockEntry{}, false
}

// Size limits for a library: generous for pure .trx code and
// docs, small enough that a mistake cannot fill a disk.
//
// The file-count and total caps are sized for vendored native
// dependencies: the official tui library vendors Bubble Tea and
// Lip Gloss, whose tree (with golang.org/x/sys and friends) is
// legitimately thousands of small Go files and tens of
// megabytes. The caps are a disk-fill guard, not a trust
// boundary: native code already needs explicit consent (or
// official status) to install, and tricks.lock pins the exact
// checksum of every file, vendored ones included. The per-file
// cap stays tight, since no Go source file needs to be huge.
const (
	MaxLibFiles     = 5000
	MaxLibFileBytes = 2 << 20  // 2 MiB per file
	MaxLibBytes     = 64 << 20 // 64 MiB total, vendored trees included
)

// bannedExtensions may never appear in a library: installing
// must not place anything executable on the machine.
var bannedExtensions = map[string]bool{
	".exe": true, ".dll": true, ".so": true, ".dylib": true,
	".bat": true, ".cmd": true, ".ps1": true, ".sh": true,
	".com": true, ".msi": true, ".scr": true,
}

// vendoredScriptExtensions are the one exception, and only
// under go/vendor/: real vendored trees carry inert generator
// scripts (golang.org/x/sys ships mkall.sh and mkerrors.sh),
// so banning them would make the official tui library
// uninstallable and break again on every go mod vendor. A
// script deep in a checksum-pinned vendor tree is never run by
// Tricks or by the Go build; built binaries (.exe, .dll, ...)
// stay banned everywhere, vendor tree included.
var vendoredScriptExtensions = map[string]bool{
	".bat": true, ".cmd": true, ".ps1": true, ".sh": true,
}

// bannedLibFile reports whether the library-relative slash
// path rel is a banned executable file.
func bannedLibFile(rel string) bool {
	ext := strings.ToLower(path.Ext(rel))
	if !bannedExtensions[ext] {
		return false
	}
	if vendoredScriptExtensions[ext] && strings.HasPrefix(rel, "go/vendor/") {
		return false
	}
	return true
}

// libFiles lists every regular file under dir, as slash-separated
// relative paths in sorted order. Symlinks, banned executables
// and oversized content are errors.
func libFiles(dir string) ([]string, error) {
	var files []string
	var total int64
	err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("Oops — this library contains a link (%s), which Tiki does not install.\nFix: libraries must be plain files. Ask the library author to remove the link.", filepath.ToSlash(rel))
		}
		if bannedLibFile(filepath.ToSlash(rel)) {
			return fmt.Errorf("Oops — this library contains %s, which looks executable. Tiki never installs executable files; a native library ships Go source in go/, never a built binary.\nFix: remove that file from the library, or do not install this library.", filepath.ToSlash(rel))
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if info.Size() > MaxLibFileBytes {
			return fmt.Errorf("Oops — %s in this library is larger than %d bytes.\nFix: libraries are code and docs; large data files do not belong in one.", filepath.ToSlash(rel), MaxLibFileBytes)
		}
		total += info.Size()
		if total > MaxLibBytes {
			return fmt.Errorf("Oops — this library is larger than %d bytes in total.\nFix: libraries are code and docs; large data files do not belong in one.", MaxLibBytes)
		}
		files = append(files, filepath.ToSlash(rel))
		if len(files) > MaxLibFiles {
			return fmt.Errorf("Oops — this library has more than %d files.\nFix: a library should be a small, focused folder of .trx files and docs.", MaxLibFiles)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// ChecksumDir is the SHA-256 of a library folder's contents:
// every file's relative path and exact bytes, in sorted order.
// Line endings are hashed as they are on disk; Tiki copies bytes
// unchanged, so an installed copy always matches its source.
func ChecksumDir(dir string) (string, error) {
	files, err := libFiles(dir)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return "", fmt.Errorf("Oops — I could not read %q: %w", rel, err)
		}
		hash.Write([]byte(rel))
		hash.Write([]byte{0})
		fmt.Fprintf(hash, "%d", len(data))
		hash.Write([]byte{0})
		hash.Write(data)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// ValidateLib checks that dir is an installable library and
// returns its tricks.info: a valid non-reserved name, a semver
// version, an entry .trx file that exists, and no banned or
// oversized files.
func ValidateLib(dir string) (*Info, error) {
	info, err := ReadInfo(dir)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, fmt.Errorf("Oops — %q has no tricks.info, so it is not a Tricks library.\nFix: a library folder holds tricks.info, its entry .trx file, README.md and docs/. See docs/tiki.md.", dir)
	}
	if !ValidLibName(info.Name) {
		return nil, fmt.Errorf("Oops — the library name %q cannot be used after use.\nFix: library names are small letters, numbers and _, starting with a letter, like: name \"greet\"", info.Name)
	}
	if IsReserved(info.Name) {
		return nil, fmt.Errorf("Oops — %q is a built-in Tricks module, so a library cannot use that name.\nFix: rename the library; use %s always means the built-in module.", info.Name, info.Name)
	}
	if _, err := ParseVersion(info.Version); err != nil {
		return nil, fmt.Errorf("Oops — the library %s has version %q, which is not a version like 1.2.0.\nFix: write a semantic version in tricks.info, like: version \"1.0.0\"", info.Name, info.Version)
	}
	if info.Entry == "" {
		return nil, fmt.Errorf("Oops — the library %s does not say its entry file.\nFix: add an entry line to its tricks.info, like: entry \"greet.trx\"", info.Name)
	}
	entryPath := filepath.Join(dir, filepath.FromSlash(info.Entry))
	if stat, err := os.Stat(entryPath); err != nil || stat.IsDir() {
		return nil, fmt.Errorf("Oops — the library %s says its entry is %q, but that file is not in the library.\nFix: create the entry file, or fix the entry line in tricks.info.", info.Name, info.Entry)
	}
	if _, err := libFiles(dir); err != nil {
		return nil, err
	}
	if err := ValidateNativeLib(dir, info); err != nil {
		return nil, err
	}
	for _, dep := range info.Dependencies {
		if IsReserved(dep.Name) {
			return nil, fmt.Errorf("Oops — the library %s needs %q, which is a built-in module, not a library.\nFix: built-in modules need no install; remove that needs line.", info.Name, dep.Name)
		}
		if dep.Name == info.Name {
			return nil, fmt.Errorf("Oops — the library %s needs itself.\nFix: remove that needs line from its tricks.info.", info.Name)
		}
	}
	return info, nil
}

// copyDir copies a validated library folder to dest, byte for
// byte, creating folders as needed. dest must not exist or be
// empty; callers stage into a fresh folder and rename.
func copyDir(src, dest string) error {
	files, err := libFiles(src)
	if err != nil {
		return err
	}
	for _, rel := range files {
		from := filepath.Join(src, filepath.FromSlash(rel))
		to := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return fmt.Errorf("Oops — I could not create the folder %q: %w", filepath.Dir(to), err)
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("Oops — I could not read %q: %w", from, err)
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("Oops — I could not write %q: %w", to, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("Oops — I could not copy %q: %w", from, err)
	}
	return out.Close()
}
