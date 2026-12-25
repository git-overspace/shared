package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"git.overspace/utils/config"
)

func TestFilenamePrefersLocalAndUserConfiguration(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("tests Linux configuration paths")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	const app = "overnode-test-filename"
	userConfig := filepath.Join(home, ".config", app, "config.toml")
	if got := config.Filename(app); got != userConfig {
		t.Fatalf("fallback = %q, want %q", got, userConfig)
	}
	legacy := filepath.Join(home, "."+app, "config.toml")
	local := filepath.Join("."+app, "config.toml")
	for _, filename := range []string{userConfig, legacy, local} {
		if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := config.Filename(app); got != filename {
			t.Errorf("Filename() = %q, want %q", got, filename)
		}
	}
}
