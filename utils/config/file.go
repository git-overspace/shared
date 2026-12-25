package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Filename имя файла конфигурации по умалчиванию.
func Filename(appName string) string {
	configPath := func(base, dir string) string {
		if base == "" {
			return ""
		}
		return filepath.Join(base, dir, "config.toml")
	}

	candidates := []string{configPath(".", "."+appName)}
	var fallback string
	switch runtime.GOOS {
	case "linux":
		home, _ := os.UserHomeDir()
		fallback = configPath(home, filepath.Join(".config", appName))
		candidates = append(candidates, configPath(home, "."+appName), fallback, configPath("/etc", appName))
	case "darwin":
		userDir, _ := os.UserConfigDir()
		fallback = configPath(userDir, appName)
		candidates = append(candidates, fallback, configPath("/Library/Application Support", appName))
	case "windows":
		fallback = configPath(os.Getenv("APPDATA"), appName)
		candidates = append(candidates, fallback,
			configPath(os.Getenv("LOCALAPPDATA"), appName), configPath(os.Getenv("PROGRAMDATA"), appName))
	}

	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return fallback
}

// Load заполняет cfg конфигурацией из файла.
func Load(cfg any, filename string) error {
	filename, err := configFilename(filename)
	if err != nil {
		return err
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		return err
	}

	values, err := (tomlFormat{}).Decode(data)
	if err != nil {
		return err
	}
	if err := resolveFilePaths(values, filepath.Dir(filename)); err != nil {
		return err
	}
	if err := decodeValues(values, cfg); err != nil {
		return err
	}
	return nil
}

// Save создаёт TOML-файл конфигурации и недостающие родительские каталоги.
// Существующий файл не перезаписывается.
func Save(cfg any, filename string) error {
	filename, err := configFilename(filename)
	if err != nil {
		return err
	}
	data, err := Encode(cfg, tomlFormat{})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(filename))
	}
	return nil
}

func configFilename(filename string) (string, error) {
	extension := filepath.Ext(filename)
	if !strings.EqualFold(extension, ".toml") {
		return "", fmt.Errorf("unsupported file extension %q: expected .toml", extension)
	}
	return expandHome(filename)
}

func expandHome(path string) (string, error) {
	relative, ok := strings.CutPrefix(path, "~/")
	if !ok {
		return path, nil
	}
	homePath, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot resolve home: %w", err)
	}
	if homePath == "" {
		return "", fmt.Errorf("wrong path %s; home path isn't set", path)
	}
	return filepath.Join(homePath, relative), nil
}

func resolveFilePaths(value any, directory string) error {
	switch value := value.(type) {
	case map[string]any:
		for key, child := range value {
			if path, ok := child.(string); ok && strings.HasSuffix(key, "_path") {
				switch {
				case strings.HasPrefix(path, "./"):
					path = filepath.Join(directory, path)
				case strings.HasPrefix(path, "~/"):
					expanded, err := expandHome(path)
					if err != nil {
						return fmt.Errorf("resolve configuration path %q: %w", key, err)
					}
					path = expanded
				default:
					continue
				}
				absolute, err := filepath.Abs(path)
				if err != nil {
					return fmt.Errorf("resolve configuration path %q: %w", key, err)
				}
				value[key] = absolute
				continue
			}
			if err := resolveFilePaths(child, directory); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range value {
			if err := resolveFilePaths(child, directory); err != nil {
				return err
			}
		}
	case []map[string]any:
		for _, child := range value {
			if err := resolveFilePaths(child, directory); err != nil {
				return err
			}
		}
	}
	return nil
}
