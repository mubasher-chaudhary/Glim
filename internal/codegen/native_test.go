package codegen

import (
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

func TestNativeGoName(t *testing.T) {
	for name, want := range map[string]string{
		"new_uuid": "NewUUID", "is_uuid": "IsUUID",
		"hash_text": "HashText", "fetch_url": "FetchURL",
		"describe": "Describe",
	} {
		if got := NativeGoName(name); got != want {
			t.Errorf("NativeGoName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestGenerateNativeWrappers(t *testing.T) {
	api := "a Stamp has\n    Id text\n    Count number\n\n" +
		"native to make_stamp count number returns Stamp\n" +
		"native to normalize_uuid value text returns text can fail\n" +
		"native to Stamp.label returns text\n"
	main := "use uuid\n" +
		"stamp = make_stamp 3\n" +
		"say stamp.label\n" +
		"clean = normalize_uuid \"x\" or else \"bad\"\n" +
		"say clean\n"
	known := &parser.KnownDeclarations{}
	for _, file := range []struct{ name, source string }{
		{"tiki_libs/uuid/api.trx", api}, {"main.trx", main},
	} {
		decls, err := parser.ScanDeclarations(file.name, file.source)
		if err != nil {
			t.Fatal(err)
		}
		known.Merge(decls)
	}
	apiProgram, err := parser.ParseWithKnown("tiki_libs/uuid/api.trx", api, known)
	if err != nil {
		t.Fatal(err)
	}
	mainProgram, err := parser.ParseWithKnown("main.trx", main, known)
	if err != nil {
		t.Fatal(err)
	}
	joined := parser.JoinPrograms(mainProgram, []*parser.Program{apiProgram})
	out, err := GenerateWithNativeLibs("main.trx", main, joined,
		[]string{"uuid"},
		[]checker.NativeLib{{Name: "uuid", APIFile: "tiki_libs/uuid/api.trx"}})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, want := range []string{
		`_tricksNative_uuid "tiki.local/uuid"`,
		"func make_stamp(count int) Stamp {",
		"_tricksNative_uuid.MakeStamp(int64(count))",
		"Count: int(_tricksIn.Count)",
		"func normalize_uuid(value string) (string, error) {",
		"_tricksValue, _tricksErr := _tricksNative_uuid.NormalizeUUID(value)",
		"func (stamp Stamp) label() string {",
		"_tricksReceiver := _tricksNative_uuid.Stamp{Id: stamp.Id, Count: int64(stamp.Count)}",
		"_tricksReceiver.Label()",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}
