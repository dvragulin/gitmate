package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"gitmate/internal/domain"
)

type Manager struct {
	Progress  func(string)
	Redact    func(string) string
	TokenEnvs []string
}

type CommandError struct {
	Action, Message string
	Auth            bool
}

func (e *CommandError) Error() string { return e.Action + ": " + e.Message }

func Environment(blocked []string) []string {
	env := make([]string, 0)
	for _, value := range os.Environ() {
		name, _, _ := strings.Cut(value, "=")
		if !slices.Contains(blocked, name) {
			env = append(env, value)
		}
	}
	return env
}

var gitOverride = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX", "GIT_CONFIG",
	"GIT_ALLOW_PROTOCOL", "GIT_TERMINAL_PROMPT", "GIT_ASKPASS", "SSH_ASKPASS", "GCM_INTERACTIVE", "GIT_OPTIONAL_LOCKS",
	"LC_ALL", "GIT_TRACE", "GIT_CURL_VERBOSE", "GIT_TRACE_PACKET", "GIT_TRACE_CURL", "GIT_TRACE2", "GIT_TRACE2_EVENT", "GIT_TRACE2_PERF",
}

func (m Manager) command(ctx context.Context, action, dir string, arguments ...string) ([]byte, error) {
	gitArgs := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}
	if dir != "" {
		gitArgs = append(gitArgs, "-C", dir)
	}
	cmd := exec.CommandContext(ctx, "git", append(gitArgs, arguments...)...)
	blocked := append(slices.Clone(gitOverride), m.TokenEnvs...)
	cmd.Env = append(Environment(blocked), "LC_ALL=C", "GIT_ALLOW_PROTOCOL=ssh:https:http", "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=/usr/bin/false",
		"SSH_ASKPASS=/usr/bin/false", "GCM_INTERACTIVE=never", "GIT_OPTIONAL_LOCKS=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" && os.Getenv("GIT_SSH") == "" {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	var stderr remainder
	cmd.Stderr = &stderr
	if m.Progress != nil {
		cmd.Stderr = io.MultiWriter(&stderr, &progressWriter{emit: m.Progress})
	}
	var output limitedOutput
	if action == "preview" {
		output.limit = 128 << 10
	}
	cmd.Stdout = &output
	err := cmd.Run()
	out := output.buf.Bytes()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil {
		return out, nil
	}
	message := strings.TrimSpace(string(stderr))
	if message == "" {
		message = err.Error()
	}
	lower := strings.ToLower(message)
	auth := slices.ContainsFunc([]string{"permission denied (publickey", "authentication failed", "could not read username",
		"could not read password", "http basic: access denied", "access forbidden", "returned error: 401",
		"returned error: 403", "host key verification failed", "repository not found"}, func(s string) bool { return strings.Contains(lower, s) })
	// Git can print the URL received from a configured credential helper.
	message = credentials.ReplaceAllString(message, "${1}[REDACTED]@")
	if m.Redact != nil {
		message = m.Redact(message)
	}
	if action == "pull" && strings.Contains(lower, "fast-forward") {
		message = "branches have diverged. Open Lazygit to resolve them manually"
	}
	return nil, &CommandError{Action: action, Message: message, Auth: auth}
}

type remainder []byte

func (b *remainder) Write(data []byte) (int, error) {
	const limit = 8192
	if len(data) >= limit {
		*b = append((*b)[:0], data[len(data)-limit:]...)
	} else {
		if extra := len(*b) + len(data) - limit; extra > 0 {
			*b = append((*b)[:0], (*b)[extra:]...)
		}
		*b = append(*b, data...)
	}
	return len(data), nil
}

var credentials = regexp.MustCompile(`(?i)(https?://)[^/\s]+@`)
var scpURL = regexp.MustCompile(`^([a-zA-Z0-9._-]+@)?([a-zA-Z0-9][a-zA-Z0-9._-]*|\[[0-9a-fA-F:]+\]):([^:\\]+)$`)

func ValidateURL(value, protocol string) error {
	if value == "" || strings.HasPrefix(value, "-") || strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return errors.New("missing or invalid repository URL")
	}
	if matches := scpURL.FindStringSubmatch(value); matches != nil && !strings.Contains(value, "://") {
		if (protocol == "" || protocol == "ssh") && !strings.HasPrefix(matches[1], "-") && !strings.HasPrefix(matches[3], "-") {
			return nil
		}
		return errors.New("Git URL does not match the selected protocol")
	}
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || strings.HasPrefix(u.Hostname(), "-") || u.Path == "" || u.Path == "/" ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Scheme != "ssh" && u.Scheme != "http" && u.Scheme != "https") ||
		(protocol != "" && protocol != u.Scheme) {
		return errors.New("repository URL must use SSH or HTTP(S) without a query or fragment")
	}
	if u.User != nil && (u.Scheme != "ssh" || strings.HasPrefix(u.User.Username(), "-")) {
		return errors.New("repository URL contains credentials")
	}
	if _, hasPassword := u.User.Password(); hasPassword {
		return errors.New("repository URL contains a password")
	}
	return nil
}

func HTTPURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && u.RawQuery == "" && !u.ForceQuery && strings.IndexFunc(value, unicode.IsControl) < 0
}

func OriginEqual(a, b string) bool {
	key := OriginKey(a)
	return key != "" && key == OriginKey(b)
}

func OriginKey(value string) string {
	if ValidateURL(value, "") != nil {
		return ""
	}
	if matches := scpURL.FindStringSubmatch(value); matches != nil && !strings.Contains(value, "://") {
		value = "ssh://" + matches[1] + matches[2] + "/" + strings.TrimPrefix(matches[3], "/")
	}
	u, _ := url.Parse(value)
	u.Host = strings.ToLower(u.Host)
	if (u.Scheme == "https" && u.Port() == "443") || (u.Scheme == "http" && u.Port() == "80") ||
		(u.Scheme == "ssh" && u.Port() == "22") {
		u.Host = strings.ToLower(u.Hostname())
		if strings.Contains(u.Host, ":") {
			u.Host = "[" + u.Host + "]"
		}
	}
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), ".git")
	u.RawPath = ""
	return u.String()
}

// InspectOrigin never persists unsupported URLs, which may contain credentials.
// An empty value is reserved for a checkout with no origin.
func (m Manager) InspectOrigin(ctx context.Context, path string) (string, error) {
	out, err := m.command(ctx, "origin", path, "remote")
	if err != nil {
		return "", err
	}
	if !slices.Contains(strings.Fields(string(out)), "origin") {
		return "", nil
	}
	out, err = m.command(ctx, "origin", path, "config", "--get-all", "remote.origin.url")
	if err != nil {
		return "", err
	}
	origin := strings.TrimSuffix(string(out), "\n")
	if ValidateURL(origin, "") != nil {
		return fmt.Sprintf("digest/%x", sha256.Sum256(out)), nil
	}
	return origin, nil
}

func (m Manager) Clone(ctx context.Context, remote, destination string) error {
	if err := ValidateURL(remote, ""); err != nil {
		return err
	}
	_, err := m.command(ctx, "clone", "", "clone", "--progress", "--no-recurse-submodules", "--", remote, destination)
	return err
}

func (m Manager) Verify(ctx context.Context, path string, expected []string) error {
	info, err := os.Lstat(filepath.Join(path, ".git"))
	if err != nil || !info.IsDir() {
		return errors.New("checkout does not contain a regular .git directory")
	}
	out, err := m.command(ctx, "origin", path, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if strings.TrimSuffix(string(out), "\n") != path {
		return errors.New("Git points to a worktree outside the project directory")
	}
	if len(expected) == 0 || len(expected) == 1 && strings.HasPrefix(expected[0], "digest/") {
		origin, err := m.InspectOrigin(ctx, path)
		if err != nil {
			return err
		}
		if len(expected) == 0 && origin == "" || slices.Contains(expected, origin) {
			return nil
		}
		return errors.New("local Git origin changed")
	}
	out, err = m.command(ctx, "origin", path, "config", "--get-all", "remote.origin.url")
	if err != nil {
		return err
	}
	origin := strings.TrimSuffix(string(out), "\n")
	if !slices.ContainsFunc(expected, func(value string) bool { return OriginEqual(origin, value) }) {
		return errors.New("local Git origin does not match the expected remote")
	}
	return nil
}

func (m Manager) VerifyMovable(ctx context.Context, path string, expected []string) error {
	if err := m.Verify(ctx, path, expected); err != nil {
		return err
	}
	return m.verifyRoot(ctx, path, "move")
}

func (m Manager) verifyRoot(ctx context.Context, path, action string) error {
	if err := verifyGitDir(filepath.Join(path, ".git"), action); err != nil {
		return err
	}
	out, err := m.command(ctx, "verify worktree", path, "config", "--list", "--name-only", "--null")
	if err != nil {
		return err
	}
	if bytes.Contains(out, []byte("core.worktree\x00")) {
		return fmt.Errorf("cannot safely %s a checkout with core.worktree configured", action)
	}
	return nil
}

func verifyGitDir(dir, action string) error {
	names := []string{"worktrees", "objects/info/alternates", "commondir"}
	if action == "move" {
		names = append(names, "modules")
	}
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.IsDir() && name == "worktrees" {
			entries, err := os.ReadDir(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				continue
			}
		}
		return fmt.Errorf("cannot safely %s a checkout with .git/%s", action, name)
	}
	return nil
}

func (m Manager) Fetch(ctx context.Context, path string) error {
	_, err := m.command(ctx, "fetch", path, "fetch", "--progress", "--no-recurse-submodules", "--", "origin")
	return err
}

func (m Manager) Pull(ctx context.Context, path string) error {
	out, err := m.command(ctx, "pull", path, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return err
	}
	branch := strings.TrimSuffix(string(out), "\n")
	out, err = m.command(ctx, "pull", path, "config", "--get", "branch."+branch+".remote")
	if err != nil || strings.TrimSpace(string(out)) != "origin" {
		return errors.New("pull: the current branch must track a branch on origin")
	}
	_, err = m.command(ctx, "pull", path, "-c", "pull.rebase=false", "-c", "merge.autoStash=false",
		"pull", "--progress", "--ff-only", "--no-recurse-submodules")
	return err
}

// ReviewStatus binds the confirmation to HEAD, branch state and the
// porcelain records, including untracked paths even if hidden by Git config.
func (m Manager) ReviewStatus(ctx context.Context, path string) (domain.GitStatus, [32]byte, error) {
	out, err := m.command(ctx, "status", path, "status", "--porcelain=v2", "--branch", "--untracked-files=all", "-z")
	if err != nil {
		return domain.GitStatus{}, [32]byte{}, err
	}
	status, err := ParseStatus(out)
	return status, sha256.Sum256(out), err
}

func (m Manager) Status(ctx context.Context, path string) (domain.GitStatus, error) {
	out, err := m.command(ctx, "status", path, "status", "--porcelain=v2", "--branch", "-z")
	if err != nil {
		return domain.GitStatus{}, err
	}
	return ParseStatus(out)
}

func ParseStatus(data []byte) (domain.GitStatus, error) {
	var status domain.GitStatus
	records := bytes.Split(data, []byte{0})
	for i := 0; i < len(records); i++ {
		line := string(records[i])
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			status.Branch = strings.TrimPrefix(line, "# branch.head ")
			status.Detached = status.Branch == "(detached)"
		case strings.HasPrefix(line, "# branch.upstream "):
			status.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case line == "# branch.oid (initial)":
			status.Unborn = true
		case strings.HasPrefix(line, "# branch.ab "):
			parts := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
			if len(parts) != 2 || !strings.HasPrefix(parts[0], "+") || !strings.HasPrefix(parts[1], "-") {
				return status, errors.New("invalid Git ahead/behind count")
			}
			a, aErr := strconv.Atoi(parts[0][1:])
			b, bErr := strconv.Atoi(parts[1][1:])
			if aErr != nil || bErr != nil || a < 0 || b < 0 {
				return status, errors.New("invalid Git ahead/behind count")
			}
			status.Ahead, status.Behind = a, b
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "u "):
			status.Changed++
		case strings.HasPrefix(line, "2 "):
			status.Changed++
			i++ // Renames contain the old name in a second NUL-delimited field.
		case strings.HasPrefix(line, "? "):
			status.Untracked++
		}
	}
	status.Dirty = status.Changed+status.Untracked > 0
	return status, nil
}
