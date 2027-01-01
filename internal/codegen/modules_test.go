package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const modulesProgram = `use files
use json
use http
use time
use math
use env
use text

a User has
    Name text
    IsAdmin = no

ali = User Name "Ali"
data = turn ali into json or else ""
back = read json data as User or else User Name "unknown"
many = read json data as list of User or else [] of User
say "[back.Name] [many.length]"
try
    write data to file "user.json"
    append "\n" to file "user.json"
    content = read file "user.json"
    say content
    delete file "user.json"
catch problem
    say problem
say file "user.json" exists
page = fetch "https://example.com" or else ""
reply = send data to url "https://example.com/users" or else ""
say "[page.length] [reply.length]"
moment = now
stamp = format time today as "2006-01-02"
say "[moment] [stamp]"
wait 0 seconds
whole = round 3.7
root = square root of 16
pick = random between 1 and 10
chance = random between 0.0 and 1.0
say "[whole] [root] [pick] [chance]"
port = get setting "PORT" or else "8080"
shout = uppercase of port
quiet = lowercase of shout
clean = trim quiet
parts = split clean by ","
joined = join parts with ", "
say joined
`

func TestGenerateStandardModules(t *testing.T) {
	out := generate(t, modulesProgram)
	for _, want := range []string{
		`"encoding/json"`,
		`"net/http"`,
		`"math/rand/v2"`,
		`"time"`,
		"tricksToJSON(ali)",
		"tricksReadJSON(data, User{IsAdmin: false})",
		"tricksReadJSON(data, []User{})",
		"tricksWriteFile(\"user.json\", data)",
		"tricksAppendFile(\"user.json\",",
		"tricksReadFile(\"user.json\")",
		"tricksDeleteFile(\"user.json\")",
		"tricksFileExists(\"user.json\")",
		"tricksFetch(\"https://example.com\")",
		"tricksSend(\"https://example.com/users\", data)",
		"moment := time.Now()",
		"tricksToday().Format(\"2006-01-02\")",
		"tricksTimeText(moment)",
		"time.Sleep(time.Duration(0) * time.Second)",
		"int(math.Round(3.7))",
		"math.Sqrt(float64(16))",
		"tricksRandomNumber(1, 10)",
		"tricksRandomDecimal(0.0, 1.0)",
		"tricksGetSetting(\"PORT\")",
		"strings.ToUpper(port)",
		"strings.ToLower(shout)",
		"strings.TrimSpace(quiet)",
		"strings.Split(clean, \",\")",
		"strings.Join(parts, \", \")",
		"json.MarshalIndent(value, \"\", \"  \")",
		"http.Client{Timeout: 30 * time.Second}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

// TestGenerateStandardModulesCompiles builds the generated Go, so
// every helper and import is proven together. It never runs the
// program, so the http phrases need no network.
func TestGenerateStandardModulesCompiles(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out := generate(t, modulesProgram)
	dir := t.TempDir()
	mainGo := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainGo, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	build := exec.Command(goPath, "build", "-o", filepath.Join(dir, "program"), mainGo)
	build.Env = append(os.Environ(),
		"CGO_ENABLED=0",
		"GOTOOLCHAIN=local",
	)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated Go does not compile: %v\n%s\n%s", err, output, out)
	}
}
