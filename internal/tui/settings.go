package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"gitmate/internal/config"
	"gitmate/themes"

	"gopkg.in/yaml.v3"
)

type Settings struct {
	Version string
	ui      config.UI
	dir     string
	palette palette
	theme   string
	warning string
	aliases map[string]string
	hotkeys map[string]hotkey
	views   map[string]viewSettings
}

type hotkey struct {
	Shortcut    string `yaml:"shortCut"`
	Description string `yaml:"description"`
	Command     string `yaml:"command"`
}

type viewSettings struct {
	Columns []string `yaml:"columns"`
}

func LoadSettings(dir string, ui config.UI) Settings {
	s := Settings{dir: dir, ui: ui, palette: defaultPalette(), theme: "default"}
	var issues []error
	if name, p, err := loadSkin(dir, ui.Skin); err != nil {
		issues = append(issues, err)
	} else if name != "" {
		s.theme, s.palette = name, p
	}
	if err := s.palette.override(ui.Theme); err != nil {
		issues = append(issues, err)
	}
	var aliases struct{ Aliases map[string]string }
	if err := readOptionalYAML(dir, "aliases.yaml", &aliases); err != nil {
		issues = append(issues, err)
	}
	s.aliases = aliases.Aliases
	var keys struct {
		Hotkeys map[string]hotkey `yaml:"hotKeys"`
	}
	if err := readOptionalYAML(dir, "hotkeys.yaml", &keys); err != nil {
		issues = append(issues, err)
	}
	s.hotkeys = make(map[string]hotkey)
	for _, id := range sortedKeys(keys.Hotkeys) {
		h := keys.Hotkeys[id]
		key := normalizeShortcut(h.Shortcut)
		if key == "" || strings.TrimSpace(h.Command) == "" {
			issues = append(issues, fmt.Errorf("hotkeys.yaml: %s requires shortCut and command", id))
			continue
		}
		if _, taken := s.hotkeys[key]; taken {
			issues = append(issues, fmt.Errorf("hotkeys.yaml: shortcut %s is already assigned", h.Shortcut))
			continue
		}
		s.hotkeys[key] = h
	}
	var views struct{ Views map[string]viewSettings }
	if err := readOptionalYAML(dir, "views.yaml", &views); err != nil {
		issues = append(issues, err)
	}
	s.views = views.Views
	if len(issues) > 0 {
		s.warning = issues[0].Error()
	}
	return s
}

func readOptionalYAML(dir, name string, into any) error {
	if dir == "" {
		return nil
	}
	return readSettingsYAML(filepath.Join(dir, name), into, true)
}

func readSettingsYAML(path string, into any, optional bool) error {
	content, err := os.ReadFile(path)
	if optional && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(content, into); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func k9sDirs() []string {
	var dirs []string
	if dir := os.Getenv("K9S_CONFIG_DIR"); dir != "" {
		dirs = append(dirs, dir)
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "k9s"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		if runtime.GOOS == "darwin" {
			dirs = append(dirs, filepath.Join(home, "Library", "Application Support", "k9s"))
		}
		dirs = append(dirs, filepath.Join(home, ".config", "k9s"))
	}
	return dirs
}

func loadSkin(dir, name string) (string, palette, error) {
	if name == "default" || name == "" {
		return "", palette{}, nil
	}
	dirs := k9sDirs()
	if name == "auto" {
		name = os.Getenv("K9S_SKIN")
		for _, root := range dirs {
			if name != "" {
				break
			}
			var source struct {
				K9s struct {
					UI   struct{ Skin string }
					Skin string
				}
			}
			if err := readSettingsYAML(filepath.Join(root, "config.yaml"), &source, true); err != nil {
				return "", palette{}, err
			}
			name = source.K9s.UI.Skin
			if name == "" {
				name = source.K9s.Skin
			}
		}
		if name == "" || name == "default" {
			return "", palette{}, nil
		}
	}
	if !config.ValidSegment(name) {
		return "", palette{}, fmt.Errorf("invalid skin name %q", name)
	}
	if dir != "" {
		data, err := os.ReadFile(filepath.Join(dir, "themes", name+".yaml"))
		if err == nil {
			return nativeTheme(name, data)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", palette{}, err
		}
	}
	var paths []string
	if dir != "" {
		paths = append(paths, filepath.Join(dir, "skins", name+".yaml"))
	}
	for _, root := range dirs {
		paths = append(paths, filepath.Join(root, "skins", name+".yaml"), filepath.Join(root, name+".yaml"))
	}
	for _, path := range paths {
		var skin skinFile
		if err := readSettingsYAML(path, &skin, false); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return "", palette{}, err
		}
		if skin.K9s == nil {
			return "", palette{}, fmt.Errorf("%s: missing k9s section", filepath.Base(path))
		}
		p, err := skin.palette()
		if err != nil {
			return "", palette{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		return name, p, nil
	}
	if data, err := themes.Files.ReadFile(name + ".yaml"); err == nil {
		return nativeTheme(name, data)
	}
	return "", palette{}, fmt.Errorf("skin %q was not found in the GItmate or K9s skin directories", name)
}

func nativeTheme(name string, data []byte) (string, palette, error) {
	var t config.Theme
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&t); err != nil {
		return "", palette{}, fmt.Errorf("%s.yaml: %w", name, err)
	}
	p := defaultPalette()
	if err := p.override(t); err != nil {
		return "", palette{}, fmt.Errorf("%s.yaml: %w", name, err)
	}
	return name, p, nil
}

func normalizeShortcut(shortcut string) string {
	shortcut = strings.TrimSpace(shortcut)
	replaced := strings.NewReplacer("-", "+", "Control+", "Ctrl+").Replace(shortcut)
	parts := strings.Split(strings.ToLower(replaced), "+")
	if len(parts) == 2 && parts[0] == "shift" && len(parts[1]) == 1 {
		if digit, err := strconv.Atoi(parts[1]); err == nil {
			return string(")!@#$%^&*("[digit])
		}
		return strings.ToUpper(parts[1])
	}
	if len(parts) > 1 {
		return strings.ReplaceAll(strings.ToLower(replaced), "control+", "ctrl+")
	}
	if len(shortcut) == 1 {
		return shortcut
	}
	return strings.ToLower(shortcut)
}
