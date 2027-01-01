package runner

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// releaseServer fakes the GitHub latest-release API plus the
// installer download, so upgrade tests never touch the network.
func releaseServer(t *testing.T, tag string) *httptest.Server {
	t.Helper()
	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		version := strings.TrimPrefix(tag, "v")
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://example.invalid/releases/%s","assets":[{"name":"tricks-setup-%s-windows-amd64.exe","browser_download_url":%q},{"name":"tricks.exe","browser_download_url":%q}]}`,
			tag, tag, version, server.URL+"/setup.exe", server.URL+"/tricks.exe")
	})
	mux.HandleFunc("/setup.exe", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("fake installer"))
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"0.0.5", "0.1.0", -1},
		{"v0.1.0", "0.1.0", 0},
		{"0.2.0", "0.1.9", 1},
		{"1.0", "1.0.0", 0},
	} {
		got, err := compareVersions(tc.a, tc.b)
		if err != nil || got != tc.want {
			t.Errorf("compareVersions(%q,%q) = %d,%v want %d", tc.a, tc.b, got, err, tc.want)
		}
	}
}

func TestUpgradeCheckOnly(t *testing.T) {
	server := releaseServer(t, "v0.1.0")
	var out bytes.Buffer
	err := Upgrade(UpgradeOptions{
		Current: "0.0.5", APIURL: server.URL + "/latest",
		GOOS: "windows", CheckOnly: true, Stdout: &out,
		Launch: func(string) error { t.Fatal("check-only must not launch"); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Tricks 0.1.0 is available (you have 0.0.5)") {
		t.Errorf("output: %s", out.String())
	}
}

func TestUpgradeUpToDate(t *testing.T) {
	server := releaseServer(t, "v0.0.5")
	var out bytes.Buffer
	err := Upgrade(UpgradeOptions{
		Current: "0.0.5", APIURL: server.URL + "/latest",
		GOOS: "windows", Stdout: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "up to date") {
		t.Errorf("output: %s", out.String())
	}
}

func TestUpgradeWindowsDownloadsAndLaunches(t *testing.T) {
	server := releaseServer(t, "v0.1.0")
	dir := t.TempDir()
	launched := ""
	var out bytes.Buffer
	err := Upgrade(UpgradeOptions{
		Current: "0.0.5", APIURL: server.URL + "/latest",
		GOOS: "windows", TempDir: dir, Stdout: &out,
		Launch: func(path string) error { launched = path; return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "tricks-setup-0.1.0-windows-amd64.exe")
	if launched != want {
		t.Errorf("launched %q want %q", launched, want)
	}
	data, err := os.ReadFile(want)
	if err != nil || string(data) != "fake installer" {
		t.Errorf("downloaded file: %q %v", data, err)
	}
}

func TestUpgradeNonWindowsPrintsLink(t *testing.T) {
	server := releaseServer(t, "v0.1.0")
	var out bytes.Buffer
	err := Upgrade(UpgradeOptions{
		Current: "0.0.5", APIURL: server.URL + "/latest",
		GOOS: "linux", Stdout: &out,
		Launch: func(string) error { t.Fatal("must not launch off Windows"); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "https://example.invalid/releases/v0.1.0") {
		t.Errorf("output: %s", out.String())
	}
}

func TestDoctorReports(t *testing.T) {
	var out bytes.Buffer
	Doctor(&out)
	for _, want := range []string{"Tricks doctor", "Tricks version:", "Cache folder", "tricks upgrade --check"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("doctor output missing %q:\n%s", want, out.String())
		}
	}
}
