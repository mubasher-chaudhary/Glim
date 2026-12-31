package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFormatTargetInPlaceAndCheck(t *testing.T) {
	dir := t.TempDir()
	messy := filepath.Join(dir, "main.glim")
	clean := filepath.Join(dir, "clean.glim")
	writeFile(t, messy, "age=16\nsay age")
	writeFile(t, clean, "name = \"Ali\"\nsay name\n")

	changed, err := FormatTarget(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != messy {
		t.Fatalf("check changed = %v, want [%s]", changed, messy)
	}
	data, _ := os.ReadFile(messy)
	if string(data) != "age=16\nsay age" {
		t.Fatal("check mode wrote to the file")
	}

	changed, err = FormatTarget(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 {
		t.Fatalf("format changed = %v", changed)
	}
	data, _ = os.ReadFile(messy)
	if string(data) != "age = 16\nsay age\n" {
		t.Fatalf("formatted file = %q", data)
	}

	changed, err = FormatTarget(dir, true)
	if err != nil || len(changed) != 0 {
		t.Fatalf("second check changed = %v, err = %v", changed, err)
	}
}

func TestFormatTargetParseErrorLeavesFilesUntouched(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "a.glim")
	bad := filepath.Join(dir, "b.glim")
	writeFile(t, good, "age=16\nsay age\n")
	writeFile(t, bad, "if age >\n    say \"x\"\n")

	if _, err := FormatTarget(dir, false); err == nil {
		t.Fatal("expected parse error")
	}
	data, _ := os.ReadFile(good)
	if string(data) != "age=16\nsay age\n" {
		t.Fatal("a file was written despite the parse error")
	}
}

func TestFormatSourceText(t *testing.T) {
	out, err := FormatSourceText("x=1+2\nsay x\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "x = 1 + 2") {
		t.Fatalf("out = %q", out)
	}
}
