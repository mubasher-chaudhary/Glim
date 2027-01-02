package tiki

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeVendoredLib creates a native library with one vendored
// dependency, in the shape go mod vendor leaves: require lines
// in go/go.mod, go/vendor/modules.txt, and the dependency code
// under go/vendor/<module path> with no go.mod of its own. This
// is how the official tui library ships Bubble Tea.
func writeVendoredLib(t *testing.T, dir string) string {
	t.Helper()
	writeNativeLib(t, dir, "stamp", "1.0.0", stampAPI,
		"package stamp\n\n"+
			"import \"example.com/greetdep\"\n\n"+
			"func NewStamp() string { return greetdep.Greeting() }\n"+
			"func NormalizeStamp(value string) (string, error) { return value, nil }\n")
	writeLibFile(t, dir, "go/go.mod",
		"module tiki.local/stamp\n\ngo 1.22\n\nrequire example.com/greetdep v1.2.3\n")
	writeLibFile(t, dir, "go/vendor/modules.txt",
		"# example.com/greetdep v1.2.3\n## explicit; go 1.22\nexample.com/greetdep\n")
	writeLibFile(t, dir, "go/vendor/example.com/greetdep/greet.go",
		"package greetdep\n\nfunc Greeting() string { return \"hi\" }\n")
	return dir
}

func writeLibFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A vendored native library validates, and the vendored tree is
// part of the checksum, so tampering with a vendored file is
// visible.
func TestValidateVendoredNativeLib(t *testing.T) {
	root := t.TempDir()
	lib := writeVendoredLib(t, filepath.Join(root, "stamp"))
	if _, err := ValidateLib(lib); err != nil {
		t.Fatalf("ValidateLib vendored: %v", err)
	}
	before, err := ChecksumDir(lib)
	if err != nil {
		t.Fatal(err)
	}
	writeLibFile(t, lib, "go/vendor/example.com/greetdep/greet.go",
		"package greetdep\n\nfunc Greeting() string { return \"tampered\" }\n")
	after, err := ChecksumDir(lib)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Errorf("checksum did not change when a vendored file changed")
	}
}

// The vendoring rule is exact-cover: requires and modules.txt
// must agree, imports must be vendored, subfolders live only
// under go/vendor/, and the library's own code keeps the old
// rules (no cgo, no build tags).
func TestValidateVendoredNativeLibRefusals(t *testing.T) {
	cases := map[string]struct {
		mutate func(t *testing.T, dir string)
		want   string
	}{
		"require without modules.txt": {
			mutate: func(t *testing.T, dir string) {
				if err := os.RemoveAll(filepath.Join(dir, "go", "vendor")); err != nil {
					t.Fatal(err)
				}
			},
			want: "no go/vendor/modules.txt",
		},
		"vendored module not required": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/go.mod", "module tiki.local/stamp\n\ngo 1.22\n")
			},
			want: "does not require it",
		},
		"version mismatch": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/vendor/modules.txt",
					"# example.com/greetdep v9.9.9\n## explicit; go 1.22\nexample.com/greetdep\n")
			},
			want: "vendors v9.9.9",
		},
		"import of non-vendored package": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/stamp.go",
					"package stamp\n\n"+
						"import _ \"example.com/other\"\n\n"+
						"func NewStamp() string { return \"\" }\n"+
						"func NormalizeStamp(value string) (string, error) { return value, nil }\n")
			},
			want: "not in go/vendor/modules.txt",
		},
		"missing vendored package": {
			mutate: func(t *testing.T, dir string) {
				if err := os.RemoveAll(filepath.Join(dir, "go", "vendor", "example.com")); err != nil {
					t.Fatal(err)
				}
			},
			want: "is missing",
		},
		"go code in non-vendor subfolder": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/helper/helper.go", "package helper\n")
			},
			want: "subfolders only under go/vendor/",
		},
		"cgo in own code": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/stamp.go",
					"package stamp\n\nimport \"C\"\n\n"+
						"func NewStamp() string { return \"\" }\n"+
						"func NormalizeStamp(value string) (string, error) { return value, nil }\n")
			},
			want: "cgo",
		},
		"build tag in own code": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/stamp.go",
					"//go:build linux\n\npackage stamp\n\n"+
						"func NewStamp() string { return \"\" }\n"+
						"func NormalizeStamp(value string) (string, error) { return value, nil }\n")
			},
			want: "build constraint",
		},
		"replace line in go.mod": {
			mutate: func(t *testing.T, dir string) {
				writeLibFile(t, dir, "go/go.mod",
					"module tiki.local/stamp\n\ngo 1.22\n\n"+
						"require example.com/greetdep v1.2.3\n\n"+
						"replace example.com/greetdep => ./elsewhere\n")
			},
			want: "may only declare",
		},
	}
	for name, c := range cases {
		dir := writeVendoredLib(t, filepath.Join(t.TempDir(), "stamp"))
		c.mutate(t, dir)
		if _, err := ValidateLib(dir); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want mention of %q", name, err, c.want)
		}
	}
}

// The raised file-count cap fits a vendored tree: a library
// with more files than the old 500-file cap validates, while
// the caps themselves stay finite disk-fill guards.
func TestVendoredTreeSizeCaps(t *testing.T) {
	if MaxLibFiles != 5000 || MaxLibBytes != 64<<20 ||
		MaxLibFileBytes != 2<<20 || MaxDownloadBytes != 64<<20 {
		t.Errorf("caps = files %d, total %d, per-file %d, download %d; "+
			"want 5000 / 64MiB / 2MiB / 64MiB",
			MaxLibFiles, MaxLibBytes, MaxLibFileBytes, MaxDownloadBytes)
	}
	lib := writeVendoredLib(t, filepath.Join(t.TempDir(), "stamp"))
	for i := 0; i < 600; i++ {
		writeLibFile(t, lib,
			fmt.Sprintf("go/vendor/example.com/greetdep/file%03d.go", i),
			"package greetdep\n")
	}
	if _, err := ValidateLib(lib); err != nil {
		t.Errorf("ValidateLib with a 600-file vendor tree: %v", err)
	}
}

// tui is an official name like web: a folder that merely calls
// itself tui may not install under that name.
func TestInstallOfficialTUIImpersonationRefused(t *testing.T) {
	if !IsOfficialName("tui") {
		t.Fatalf("tui is not in OfficialNames %v", OfficialNames)
	}
	root := t.TempDir()
	fake := writeNativeLib(t, filepath.Join(root, "fake-tui"), "tui", "9.9.9",
		"native to new_stamp returns text\n",
		"package tui\n\nfunc NewStamp() string { return \"fake\" }\n")
	project := filepath.Join(root, "app")
	writeProject(t, project)
	for _, allow := range []bool{false, true} {
		opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
			BundledDir: filepath.Join(root, "no-libs"), Stdout: &bytes.Buffer{},
			AllowNative: allow}
		if _, err := Install(opts, []string{fake}); err == nil ||
			!strings.Contains(err.Error(), "Official Tricks library") ||
			!strings.Contains(err.Error(), "tiki install tui") {
			t.Errorf("install fake tui (allow=%v) err = %v, want impersonation refusal", allow, err)
		}
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "tui")); !os.IsNotExist(err) {
		t.Errorf("refused impersonation left files behind")
	}
}

// Vendored trees carry inert generator scripts (x/sys ships
// mkall.sh): allowed under go/vendor/, banned everywhere else,
// and built binaries stay banned even in the vendor tree.
func TestVendoredScriptException(t *testing.T) {
	lib := writeVendoredLib(t, filepath.Join(t.TempDir(), "stamp"))
	writeLibFile(t, lib, "go/vendor/example.com/greetdep/mkall.sh", "#!/bin/sh\n")
	if _, err := ValidateLib(lib); err != nil {
		t.Errorf("vendored .sh refused: %v", err)
	}
	writeLibFile(t, lib, "go/vendor/example.com/greetdep/tool.exe", "MZ")
	if _, err := ValidateLib(lib); err == nil ||
		!strings.Contains(err.Error(), "looks executable") {
		t.Errorf("vendored .exe err = %v, want executable refusal", err)
	}
	if err := os.Remove(filepath.Join(lib, "go", "vendor",
		"example.com", "greetdep", "tool.exe")); err != nil {
		t.Fatal(err)
	}
	writeLibFile(t, lib, "setup.sh", "#!/bin/sh\n")
	if _, err := ValidateLib(lib); err == nil ||
		!strings.Contains(err.Error(), "looks executable") {
		t.Errorf("top-level .sh err = %v, want executable refusal", err)
	}
}
