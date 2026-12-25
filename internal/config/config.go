package config

import (
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/sys/unix"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Version    int          `yaml:"version"`
	Workspaces []Workspace  `yaml:"workspaces"`
	GitLab     InstanceList `yaml:"gitlab"`
	GitHub     InstanceList `yaml:"github,omitempty"`
	Workers    Workers      `yaml:"workers"`
	Sync       Sync         `yaml:"sync"`
	Tools      Tools        `yaml:"tools"`
	Logging    Logging      `yaml:"logging"`
	UI         UI           `yaml:"ui"`
}

type Workspace struct {
	Name    string `yaml:"name"`
	Path    string `yaml:"path"`
	Default bool   `yaml:"default,omitempty"`
}

const (
	GitLabProvider = "GitLab"
	GitHubProvider = "GitHub"
)

type InstanceList struct {
	Instances []Instance `yaml:"instances"`
}

type Source struct {
	Instance
	Provider string
}

func (c Config) Sources() []Source {
	var list []Source
	for _, group := range []struct {
		provider  string
		instances []Instance
	}{{GitLabProvider, c.GitLab.Instances}, {GitHubProvider, c.GitHub.Instances}} {
		for _, inst := range group.instances {
			if inst.CloneProtocol == "" {
				inst.CloneProtocol = "ssh"
			}
			if group.provider == GitHubProvider && inst.URL == "" {
				inst.URL = "https://api.github.com"
			}
			list = append(list, Source{Instance: inst, Provider: group.provider})
		}
	}
	return list
}

type Instance struct {
	Name          string `yaml:"name"`
	URL           string `yaml:"url"`
	TokenEnv      string `yaml:"token_env"`
	CloneProtocol string `yaml:"clone_protocol"`
}

type Workers struct {
	API   int `yaml:"api"`
	Clone int `yaml:"clone"`
	Fetch int `yaml:"fetch"`
}

type Period struct {
	Enabled   bool          `yaml:"enabled"`
	Interval  time.Duration `yaml:"interval"`
	OnStartup bool          `yaml:"on_startup"`
}

type Sync struct {
	Starred   Period `yaml:"starred"`
	Discovery Period `yaml:"discovery"`
	Fetch     Period `yaml:"fetch"`
	Status    struct {
		Enabled  bool          `yaml:"enabled"`
		Interval time.Duration `yaml:"interval"`
	} `yaml:"status"`
}

type Tool struct {
	Command string   `yaml:"command"`
	Args    []string `yaml:"args"`
}

func (t Tool) IsVSCodeCLI() bool {
	return t.Command == "code" && slices.Equal(t.Args, []string{"{path}"})
}

func DefaultEditor() Tool {
	if runtime.GOOS == "darwin" {
		return Tool{"open", []string{"-a", "Visual Studio Code", "{path}"}}
	}
	return Tool{"code", []string{"{path}"}}
}

type Tools struct {
	Lazygit     Tool `yaml:"lazygit"`
	Editor      Tool `yaml:"editor"`
	Terminal    Tool `yaml:"terminal"`
	FileManager Tool `yaml:"file_manager"`
	Browser     Tool `yaml:"browser"`
	Clipboard   Tool `yaml:"clipboard"`
}

type Logging struct {
	Level      string `yaml:"level"`
	MaxSizeMB  int    `yaml:"max_size_mb"`
	MaxBackups int    `yaml:"max_backups"`
}

type Theme struct {
	ProjectFocusFG string `yaml:"projectFocusFg,omitempty"`
	Background     string `yaml:"background,omitempty"`
	Foreground     string `yaml:"foreground,omitempty"`
	Accent         string `yaml:"accent,omitempty"`
	Muted          string `yaml:"muted,omitempty"`
	CursorBG       string `yaml:"cursorBg,omitempty"`
	CursorFG       string `yaml:"cursorFg,omitempty"`

	SelectedBG  string `yaml:"selectedBg,omitempty"`
	SelectedFG  string `yaml:"selectedFg,omitempty"`
	ShortcutsFG string `yaml:"shortcutsFg,omitempty"`
	ArchivedFG  string `yaml:"archivedFg,omitempty"`
	DirtyFG     string `yaml:"dirtyFg,omitempty"`
	ErrorFG     string `yaml:"errorFg,omitempty"`
	BehindFG    string `yaml:"behindFg,omitempty"`
	RunningFG   string `yaml:"runningFg,omitempty"`
	MatchFG     string `yaml:"matchFg,omitempty"`
}

type UI struct {
	Language          string   `yaml:"language"`
	Icons             string   `yaml:"icons"`
	Tabs              []string `yaml:"tabs"`
	ScrollOffset      int      `yaml:"scrollOffset"`
	HighlightTreePath bool     `yaml:"highlightTreePath"`
	TreeGuides        bool     `yaml:"treeGuides"`
	CompactFolders    bool     `yaml:"compactFolders"`
	DefaultTree       bool     `yaml:"defaultTree"`
	ShowScrollbar     bool     `yaml:"showScrollbar"`
	AutoScan          bool     `yaml:"autoScan"`
	GroupDiskUsage    bool     `yaml:"groupDiskUsage"`
	ShowDashboard     bool     `yaml:"showDashboard"`
	LiveSearch        bool     `yaml:"liveSearch"`
	ConfirmFetch      bool     `yaml:"confirmFetch"`
	SquareBorders     bool     `yaml:"squareBorders"`

	Theme        Theme         `yaml:"theme,omitempty"`
	Skin         string        `yaml:"skin"`
	EnableMouse  bool          `yaml:"enableMouse"`
	Reactive     bool          `yaml:"reactive"`
	SidebarWidth int           `yaml:"sidebarWidth"`
	RefreshRate  time.Duration `yaml:"refreshRate"`
}

type Paths struct {
	Dir, Config, Assignments, DB, Log, Journal string
}

func Defaults() Config {
	var cfg Config
	cfg.Version = 1
	cfg.Workspaces = []Workspace{{Name: "default", Path: "~/GIT", Default: true}}
	cfg.Workers = Workers{API: 8, Clone: 3, Fetch: 4}
	cfg.Sync.Starred = Period{Enabled: true, Interval: 6 * time.Hour}
	cfg.Sync.Discovery = Period{Enabled: true, Interval: 15 * time.Minute, OnStartup: false}
	cfg.Sync.Fetch = Period{Enabled: true, Interval: time.Hour, OnStartup: true}
	cfg.Sync.Status.Enabled, cfg.Sync.Status.Interval = true, 30*time.Second
	cfg.Tools = Tools{
		Lazygit:     Tool{"lazygit", []string{"-p", "{path}"}},
		Editor:      DefaultEditor(),
		Terminal:    Tool{"open", []string{"-a", "Terminal", "{path}"}},
		FileManager: Tool{"open", []string{"{path}"}},
		Browser:     Tool{"open", []string{"{url}"}},
		Clipboard:   Tool{"pbcopy", nil},
	}
	if runtime.GOOS == "linux" {
		linuxTools(&cfg.Tools)
	}
	cfg.Logging = Logging{"info", 10, 3}
	cfg.UI = UI{
		Language: "en", Icons: "nerd", Skin: "auto",
		Tabs:        []string{"projects", "local", "remote", "starred", "hidden", "outdated", "issues"},
		DefaultTree: true, HighlightTreePath: true, TreeGuides: true, CompactFolders: true,
		ShowDashboard: true, ShowScrollbar: true, GroupDiskUsage: true, AutoScan: true,
		ScrollOffset: 3, SidebarWidth: 32, LiveSearch: true, EnableMouse: true,
		Reactive: true, RefreshRate: time.Second,
	}
	return cfg
}

func ResolvePaths() (Paths, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		base = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(base) {
		return Paths{}, errors.New("XDG_CONFIG_HOME must be an absolute path")
	}
	dir := filepath.Join(base, "gitmate")
	return Paths{dir, filepath.Join(dir, "config.yaml"), filepath.Join(dir, "assignments.yaml"),
		filepath.Join(dir, "catalog.db"), filepath.Join(dir, "logs", "gitmate.log"),
		filepath.Join(dir, "workspace-journal.yaml")}, nil
}

// Lock holds the same inode for the life of the process. The lock file stays
// in place so a second process cannot acquire a lock on a replacement inode.
func (p Paths) Lock() (func(), error) {
	for _, path := range []string{p.Dir, filepath.Dir(p.Log)} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s: expected a regular directory", path)
		}
		if err := os.Chmod(path, 0700); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(p.Dir, "gitmate.lock")
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_CREAT|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = unix.Close(fd)
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errors.New("another GitMate instance is using this directory")
		}
		return nil, err
	}
	return func() { _ = unix.Close(fd) }, nil
}

func Load(path string) (Config, error) {
	cfg := Defaults()
	if err := EnsureYAML(path, cfg); err != nil {
		return Config{}, err
	}
	if err := PrivateFile(path); err != nil {
		return Config{}, err
	}
	return ReadConfig(path)
}

// ReadConfig validates existing settings without initializing or modifying them.
func ReadConfig(path string) (Config, error) {
	cfg := Defaults()
	if err := ReadExistingYAML(path, &cfg); err != nil {
		return Config{}, err
	}
	cfg.normalizeWorkspaces()
	for i := range cfg.GitLab.Instances {
		if cfg.GitLab.Instances[i].CloneProtocol == "" {
			cfg.GitLab.Instances[i].CloneProtocol = "ssh"
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

var instanceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
var envName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func ValidInstance(name string) bool { return instanceName.MatchString(name) }

// SecureAPIURL permits HTTPS and cleartext only to a literal loopback IP
// for local development and tests. A hostname must never opt into cleartext.
func SecureAPIURL(u *url.URL) bool {
	if u == nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	addr, err := netip.ParseAddr(u.Hostname())
	return err == nil && addr.IsLoopback() && u.Scheme == "http"
}

func (c Config) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported configuration version %d", c.Version)
	}
	if len(c.Workspaces) == 0 {
		return errors.New("at least one workspace is required")
	}
	names := make(map[string]bool)
	var roots []string
	hasDefault := false
	for _, w := range c.Workspaces {
		if !ValidSegment(w.Name) || names[Fold(w.Name)] {
			return fmt.Errorf("invalid or duplicate workspace %q", w.Name)
		}
		names[Fold(w.Name)] = true
		if w.Default && hasDefault {
			return errors.New("only one default workspace is allowed")
		}
		hasDefault = hasDefault || w.Default
		root, err := ExpandRoot(w.Path)
		if err != nil {
			return err
		}
		root = Fold(root) + "/"
		if strings.Contains(root, "/.git/") {
			return errors.New("workspace cannot be inside .git")
		}
		for _, prev := range roots {
			if strings.HasPrefix(root, prev) || strings.HasPrefix(prev, root) {
				return fmt.Errorf("workspace %q overlaps another workspace", w.Name)
			}
		}
		roots = append(roots, root)
	}
	clear(names)
	for _, inst := range c.Sources() {
		if !ValidInstance(inst.Name) || names[Fold(inst.Name)] {
			return fmt.Errorf("invalid or duplicate source name %q", inst.Name)
		}
		names[Fold(inst.Name)] = true
		u, err := url.Parse(inst.URL)
		if err != nil || !SecureAPIURL(u) {
			return fmt.Errorf("%s %s: use an HTTPS API URL without credentials, a query, or a fragment (HTTP is allowed only for a loopback IP)", inst.Provider, inst.Name)
		}
		if !envName.MatchString(inst.TokenEnv) {
			return fmt.Errorf("%s %s: set token_env to the name of an environment variable", inst.Provider, inst.Name)
		}
		if inst.CloneProtocol != "ssh" && inst.CloneProtocol != "https" && inst.CloneProtocol != "http" {
			return fmt.Errorf("%s %s: clone_protocol must be ssh, https, or http", inst.Provider, inst.Name)
		}
	}
	for _, item := range []struct {
		name  string
		value int
	}{
		{"workers.api", c.Workers.API}, {"workers.clone", c.Workers.Clone}, {"workers.fetch", c.Workers.Fetch},
	} {
		if item.value < 1 {
			return fmt.Errorf("%s must be positive", item.name)
		}
	}
	for _, item := range []struct {
		name  string
		value time.Duration
	}{
		{"sync.starred.interval", c.Sync.Starred.Interval},
		{"sync.discovery.interval", c.Sync.Discovery.Interval}, {"sync.fetch.interval", c.Sync.Fetch.Interval},
		{"sync.status.interval", c.Sync.Status.Interval},
		{"ui.refreshRate", c.UI.RefreshRate},
	} {
		if item.value <= 0 {
			return fmt.Errorf("%s must be a positive Go duration", item.name)
		}
	}
	if c.UI.Language != "en" && c.UI.Language != "ru" {
		return errors.New("ui.language must be en or ru")
	}
	if !slices.Contains([]string{"nerd", "unicode", "off"}, c.UI.Icons) {
		return errors.New("ui.icons must be nerd, unicode or off")
	}
	if c.UI.ScrollOffset < 0 {
		return errors.New("ui.scrollOffset must be non-negative")
	}
	if len(c.UI.Tabs) == 0 {
		return errors.New("ui.tabs needs at least one view")
	}
	for i, name := range c.UI.Tabs {
		if !slices.Contains([]string{"projects", "local", "remote", "starred", "dirty", "outdated", "issues", "unassigned", "selected", "hidden"}, name) || slices.Contains(c.UI.Tabs[:i], name) {
			return fmt.Errorf("invalid or duplicate catalog tab %q", name)
		}
	}
	if !ValidSegment(c.UI.Skin) {
		return errors.New("ui.skin must be a skin name")
	}
	if c.UI.SidebarWidth < 25 || c.UI.SidebarWidth > 55 {
		return errors.New("ui.sidebarWidth must be between 25 and 55 terminal columns")
	}
	if !slices.Contains([]string{"debug", "info", "warn", "error"}, strings.ToLower(c.Logging.Level)) ||
		c.Logging.MaxBackups < 1 || c.Logging.MaxSizeMB < 1 {
		return errors.New("logging: use debug, info, warn, or error and positive values for max_size_mb and max_backups")
	}
	return nil
}

func ExpandRoot(raw string) (string, error) {
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		raw = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(raw, "~"), "/"))
	}
	if !filepath.IsAbs(raw) || filepath.Clean(raw) == string(filepath.Separator) || strings.ContainsRune(raw, 0) {
		return "", errors.New("workspace path must be an absolute directory path or start with ~/")
	}
	return filepath.Clean(raw), nil
}

var fold = cases.Fold()

func Fold(s string) string { return fold.String(norm.NFC.String(s)) }

func ValidSegment(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.EqualFold(s, ".git") &&
		!strings.ContainsAny(s, "/\\:") && strings.TrimSpace(s) == s && strings.IndexFunc(s, unicode.IsControl) < 0
}

func RegularFile(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: expected a regular file", path)
	}
	return info, nil
}

func PrivateFile(path string) error {
	info, err := RegularFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode().Perm() != 0600 {
		return os.Chmod(path, 0600)
	}
	return nil
}

func ReadYAML(path string, value any) error {
	if err := PrivateFile(path); err != nil {
		return err
	}
	return decodeYAML(path, value)
}

func ReadExistingYAML(path string, value any) error {
	if _, err := RegularFile(path); err != nil {
		return err
	}
	return decodeYAML(path, value)
}

func decodeYAML(path string, value any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	dec := yaml.NewDecoder(file)
	dec.KnownFields(true)
	if err := dec.Decode(value); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%s: expected exactly one YAML document", path)
	}
	return nil
}

func EnsureYAML(path string, value any) error {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		err = writeYAML(path, value, false, nil)
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		return err
	} else {
		return err
	}
}

func WriteYAML(path string, value any) error {
	return writeYAML(path, value, true, nil)
}

func (c *Config) normalizeWorkspaces() {
	if len(c.Workspaces) > 0 && !slices.ContainsFunc(c.Workspaces, func(w Workspace) bool { return w.Default }) {
		c.Workspaces[0].Default = true
	}
}

// UpdateWorkspaces preserves unrelated edits and refuses stale writes.
func UpdateWorkspaces(path string, expected, next []Workspace) error {
	original, err := os.Lstat(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := ReadYAML(path, &doc); err != nil {
		return err
	}
	cfg := Defaults()
	if err := doc.Decode(&cfg); err != nil {
		return err
	}
	cfg.normalizeWorkspaces()
	if !slices.Equal(cfg.Workspaces, expected) {
		return errors.New("workspace configuration changed on disk. Restart GitMate before editing workspaces")
	}
	cfg.Workspaces = next
	if err := cfg.Validate(); err != nil {
		return err
	}
	root := doc.Content[0]
	node, err := field(root, "workspaces")
	if err != nil {
		return err
	}
	if err = replaceField(node, next); err != nil {
		return err
	}
	return writeYAML(path, &doc, true, original)
}

func writeYAML(path string, value any, replace bool, original os.FileInfo) error {
	data, err := yaml.Marshal(value)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".gitmate-yaml-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if original != nil {
		current, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !os.SameFile(original, current) || !current.ModTime().Equal(original.ModTime()) || current.Size() != original.Size() {
			return errors.New("configuration changed while saving. Retry the edit")
		}
	}
	if replace {
		err = os.Rename(temp.Name(), path)
	} else {
		err = os.Link(temp.Name(), path)
	}
	if err != nil {
		return err
	}
	return SyncDir(dir)
}

func SyncDir(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}
