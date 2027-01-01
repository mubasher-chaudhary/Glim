package checker

import (
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// checkNative joins an api.trx and a main.trx the way the runner
// joins an installed native library with a program.
func checkNative(t *testing.T, api, main string) (*Info, error) {
	t.Helper()
	known := &parser.KnownDeclarations{}
	for _, file := range []struct{ name, source string }{
		{"tiki_libs/uuid/api.trx", api},
		{"main.trx", main},
	} {
		decls, err := parser.ScanDeclarations(file.name, file.source)
		if err != nil {
			t.Fatalf("ScanDeclarations %s: %v", file.name, err)
		}
		known.Merge(decls)
	}
	apiProgram, err := parser.ParseWithKnown("tiki_libs/uuid/api.trx", api, known)
	if err != nil {
		t.Fatalf("Parse api: %v", err)
	}
	mainProgram, err := parser.ParseWithKnown("main.trx", main, known)
	if err != nil {
		t.Fatalf("Parse main: %v", err)
	}
	joined := parser.JoinPrograms(mainProgram, []*parser.Program{apiProgram})
	return CheckWithNativeLibs("main.trx", main, joined,
		[]string{"uuid"},
		[]NativeLib{{Name: "uuid", APIFile: "tiki_libs/uuid/api.trx"}})
}

func TestCheckNativeDeclarations(t *testing.T) {
	api := "native to new_uuid returns text\n" +
		"native to normalize_uuid value text returns text can fail\n"
	info, err := checkNative(t, api,
		"use uuid\nid = new_uuid\nsay id\nclean = normalize_uuid id or else \"bad\"\nsay clean\n")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	sig := info.Tasks["new_uuid"]
	if sig == nil || !sig.Native || sig.NativeLib != "uuid" || sig.CanFail {
		t.Fatalf("new_uuid sig = %+v", sig)
	}
	if !info.Tasks["normalize_uuid"].CanFail {
		t.Errorf("normalize_uuid should can fail")
	}
	// Unhandled native failure is the usual strict error.
	_, err = checkNative(t, api, "use uuid\nclean = normalize_uuid \"x\"\nsay clean\n")
	if err == nil || !strings.Contains(err.Error(), "can fail") {
		t.Errorf("unhandled failure err = %v", err)
	}
}

func TestCheckNativeOutsideLibraryRefused(t *testing.T) {
	checkErr(t, "native to new_uuid returns text\nsay new_uuid\n",
		"only be declared in the api.trx of a native Tiki library", "--allow-native")
}

func TestCheckNativeSignatureRules(t *testing.T) {
	main := "use uuid\nsay new_uuid\n"
	for name, api := range map[string]string{
		"untyped input":  "native to hash_text value returns text\nnative to new_uuid returns text\n",
		"no return type": "native to new_uuid\n",
		"anything type":  "native to watch value anything returns text\nnative to new_uuid returns text\n",
		"map number key": "native to lookup table map of number to text returns text\nnative to new_uuid returns text\n",
		"unknown group":  "native to describe user User returns text\nnative to new_uuid returns text\n",
	} {
		if _, err := checkNative(t, api, main); err == nil {
			t.Errorf("%s: expected error, got none", name)
		} else if !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%s: error has no Fix: %v", name, err)
		}
	}
	// A group declared in api.trx may cross, fields included.
	api := "a Stamp has\n    Id text\n    Count number\n\n" +
		"native to make_stamp returns Stamp\n" +
		"native to Stamp.label returns text\n"
	info, err := checkNative(t, api,
		"use uuid\nstamp = make_stamp\nsay stamp.label\nsay stamp.Count\n")
	if err != nil {
		t.Fatalf("group crossing: %v", err)
	}
	if info.Methods["Stamp"]["label"] == nil || !info.Methods["Stamp"]["label"].Native {
		t.Errorf("native method sig missing: %+v", info.Methods)
	}
}
