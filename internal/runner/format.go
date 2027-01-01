package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/format"
)

// FormatTarget formats a .trx file, or every .trx file in a
// folder, in place. With checkOnly it writes nothing and returns
// the files that need formatting. Every file is formatted in
// memory first: if any file does not parse, nothing is written.
func FormatTarget(target string, checkOnly bool) (changed []string, err error) {
	files, err := formatFiles(target)
	if err != nil {
		return nil, err
	}
	type pending struct {
		path string
		data []byte
		mode os.FileMode
	}
	var writes []pending
	for _, path := range files {
		data, err := readSource(path)
		if err != nil {
			return nil, err
		}
		formatted, err := format.Source(path, string(data))
		if err != nil {
			return nil, err
		}
		if formatted != string(data) {
			changed = append(changed, path)
			info, statErr := os.Stat(path)
			mode := os.FileMode(0o644)
			if statErr == nil {
				mode = info.Mode()
			}
			writes = append(writes, pending{path, []byte(formatted), mode})
		}
	}
	if checkOnly {
		return changed, nil
	}
	for _, write := range writes {
		if err := os.WriteFile(write.path, write.data, write.mode); err != nil {
			return changed, fmt.Errorf("Oops — I could not write %q: %w", write.path, err)
		}
	}
	return changed, nil
}

// FormatSourceText formats source from stdin (tricks format -).
func FormatSourceText(source string) (string, error) {
	return format.Source("stdin.trx", source)
}

func formatFiles(target string) ([]string, error) {
	if target == "" {
		target = "."
	}
	stat, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("Oops — I can't find the file or folder %q.\nFix: check the name and folder, then try again. Tricks files end in .trx, like main.trx, or give a project folder.", target)
		}
		return nil, fmt.Errorf("Oops — I could not look at %q: %w", target, err)
	}
	if !stat.IsDir() {
		if !strings.HasSuffix(target, ".trx") {
			return nil, fmt.Errorf("Oops — %q is not a Tricks file.\nFix: give a .trx file, like main.trx, or a project folder.", target)
		}
		return []string{target}, nil
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not list the folder %q: %w", target, err)
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".trx") {
			files = append(files, filepath.Join(target, entry.Name()))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("Oops — the folder %q has no .trx files to format.\nFix: run tricks format in a project folder, or name a .trx file.", target)
	}
	return files, nil
}
