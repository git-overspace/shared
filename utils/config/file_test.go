package config_test

import (
	"errors"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git.overspace/utils/config"
)

type ProxyTimeouts struct {
	DialTimeout time.Duration `comment:"Connection timeout."`
}

func TestFileRoundTrip(t *testing.T) {
	type settings struct {
		Proxy struct {
			ProxyTimeouts
			ProxyURL *url.URL
			Rules    map[string]string `comment:"Routing rules."`
		}
	}
	want := settings{}
	want.Proxy.DialTimeout = 3 * time.Second
	want.Proxy.ProxyURL = &url.URL{Scheme: "http", Host: "proxy.test:3128"}
	want.Proxy.Rules = map[string]string{"api.example.test": "HTTP/451", "192.0.2.0/24": "RESET", "*": "DIRECT"}
	filename := filepath.Join(t.TempDir(), "settings", "config.toml")
	if err := config.Save(&want, filename); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"# Connection timeout.", `dial_timeout = "3s"`, "# Routing rules.", "[proxy.rules]"} {
		if !strings.Contains("\n"+string(data), "\n"+line+"\n") {
			t.Errorf("missing unindented line %q in generated TOML:\n%s", line, data)
		}
	}

	var got settings
	if err := config.Load(&got, filename); err != nil {
		t.Fatal(err)
	}
	if got.Proxy.DialTimeout != want.Proxy.DialTimeout || got.Proxy.ProxyURL == nil || *got.Proxy.ProxyURL != *want.Proxy.ProxyURL ||
		!maps.Equal(got.Proxy.Rules, want.Proxy.Rules) {
		t.Errorf("loaded proxy = %+v, want %+v", got.Proxy, want.Proxy)
	}
}

func TestSaveDoesNotOverwriteExistingFile(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config.toml")
	const original = "[unfinished\n"
	if err := os.WriteFile(filename, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	settings := struct{ Address string }{Address: "127.0.0.1:5080"}
	if err := config.Save(&settings, filename); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("Save() = %v, want fs.ErrExist", err)
	}
	data, err := os.ReadFile(filename)
	if err != nil || string(data) != original {
		t.Errorf("existing file = %q, %v; want %q", data, err, original)
	}
}

func TestLoadResolvesPathFields(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	directory := filepath.Join(home, "settings")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	const document = `certificate_path = "./tls/site.pem"
[[routes]]
log_path = "~/logs/route.log"
name = "./unchanged"
`
	if err := os.WriteFile(filepath.Join(directory, "config.toml"), []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	var got struct {
		CertificatePath string
		Routes          []struct {
			LogPath string
			Name    string
		}
	}
	if err := config.Load(&got, "~/settings/config.toml"); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(directory, "tls", "site.pem"); got.CertificatePath != want {
		t.Errorf("certificate_path = %q, want %q", got.CertificatePath, want)
	}
	if want := filepath.Join(home, "logs", "route.log"); len(got.Routes) != 1 || got.Routes[0].LogPath != want || got.Routes[0].Name != "./unchanged" {
		t.Errorf("routes = %+v, want one route with path %q and unchanged name", got.Routes, want)
	}
}
