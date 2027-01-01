package tiki

import (
	"fmt"
	"os"
	"strings"
)

// Update moves installed libraries to the newest stable version
// the registry offers. With a name it updates that one library;
// with no name, everything in tricks.lock. Update is never
// silent: each library prints old -> new, or that it is already
// the latest. A caret needs line (needs greet "^1.0") caps the
// update inside its range; an exact needs line written by Tiki
// itself records the installed version and does not block an
// update the user asked for.
func Update(opts Options, name string) error {
	dir := opts.projectDir()
	if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
		return fmt.Errorf("Oops — %q is not a project folder.\nFix: run tricks tiki update inside your project folder, where tricks.info is.", dir)
	}
	lock, err := ReadLock(dir)
	if err != nil {
		return err
	}
	if len(lock) == 0 {
		return fmt.Errorf("Oops — this project has no libraries to update.\nFix: add one with tricks tiki install <name>, like: tricks tiki install greet")
	}
	info, err := ReadInfo(dir)
	if err != nil {
		return err
	}
	var targets []LockEntry
	if name != "" {
		if !ValidLibName(name) {
			return fmt.Errorf("Oops — %q is not a library name.\nFix: write it like: tricks tiki update greet", name)
		}
		entry, ok := FindLock(lock, name)
		if !ok {
			return fmt.Errorf("Oops — %s is not installed in this project, so there is nothing to update.\nFix: install it first: tricks tiki install %s", name, name)
		}
		targets = []LockEntry{entry}
	} else {
		targets = lock
	}

	// Updating asks "what is newest", so it always looks at a
	// fresh index when it can (a local index file is read as-is;
	// offline, the cached index is used with a note).
	refresh := opts
	refresh.RegistryRefresh = true
	index, err := LoadRegistry(refresh)
	if err != nil {
		return err
	}

	type pendingUpdate struct {
		entry    LockEntry
		lib      RegistryLib
		selected RegistryVersion
	}
	var pending []pendingUpdate
	for _, entry := range targets {
		lib, ok := index.Find(entry.Name)
		if !ok {
			fmt.Fprintf(opts.stdout(), "%s %s is not in the registry, so I cannot check for updates.\n", entry.Name, entry.Version)
			continue
		}
		constraint := updateConstraint(info, entry)
		selected, err := SelectVersion(lib, constraint)
		if err != nil {
			fmt.Fprintf(opts.stdout(), "%s %s: %s\n", entry.Name, entry.Version, firstLine(err.Error()))
			continue
		}
		locked, _ := ParseVersion(entry.Version)
		candidate, _ := ParseVersion(selected.Version)
		if candidate.Compare(locked) <= 0 {
			fmt.Fprintf(opts.stdout(), "%s %s is already the latest.\n", entry.Name, entry.Version)
			continue
		}
		pending = append(pending, pendingUpdate{entry, lib, selected})
	}
	// A native update is a new consent decision, checked before
	// anything is installed so an update never half-applies.
	if !opts.AllowNative {
		for _, update := range pending {
			if (update.entry.Native || update.lib.Native) && !update.lib.Official && !update.entry.Official {
				return fmt.Errorf("Oops — updating %s would install new native Go code, which will run with your program. Nothing was updated.\nFix: only update native libraries from sources you trust, and say so explicitly: tricks tiki update %s --allow-native", update.entry.Name, update.entry.Name)
			}
		}
	}
	installer := &installer{opts: opts, dir: dir, lock: lock, info: info, visiting: map[string]bool{}}
	for _, update := range pending {
		err := installer.installOne(spec{
			raw: update.entry.Name, name: update.entry.Name,
			constraint: update.selected.Version, source: update.lib.Source(),
			explicit: true, ref: update.selected.Ref,
			expectedChecksum: update.selected.Checksum,
			official:         update.lib.Official,
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(opts.stdout(), "Updated %s %s -> %s\n", update.entry.Name, update.entry.Version, update.selected.Version)
	}
	if installer.changed {
		if err := WriteLock(dir, installer.lock); err != nil {
			return err
		}
		if err := installer.writeNeeds(); err != nil {
			return err
		}
	}
	return nil
}

// updateConstraint is the range an update may move inside: a
// caret needs line caps it; anything else (no needs line, or
// the exact version Tiki recorded) means newest stable.
func updateConstraint(info *Info, entry LockEntry) string {
	if info == nil {
		return ""
	}
	for _, dep := range info.Dependencies {
		if dep.Name == entry.Name && strings.HasPrefix(dep.Constraint, "^") {
			return dep.Constraint
		}
	}
	return ""
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimPrefix(line, "Oops — ")
}
