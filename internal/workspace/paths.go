package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"golang.org/x/sys/unix"
)

func validRelative(path string) bool {
	for _, part := range strings.Split(path, "/") {
		if !config.ValidSegment(part) {
			return false
		}
	}
	return true
}

func Relative(projectPath, namespaceRoot string) (string, error) {
	if !validRelative(projectPath) {
		return "", fmt.Errorf("invalid project path %q", projectPath)
	}
	if namespaceRoot == "" {
		return projectPath, nil
	}
	if !validRelative(namespaceRoot) || !strings.HasPrefix(projectPath, namespaceRoot+"/") {
		return "", fmt.Errorf("%q is outside the root group %q", projectPath, namespaceRoot)
	}
	return strings.TrimPrefix(projectPath, namespaceRoot+"/"), nil
}

// ProposedAssignment resolves the path choice without touching the filesystem.
// Assign checks the complete plan for conflicts before it can be committed.
func ProposedAssignment(project domain.Project, current domain.Assignment, space, namespace string, keep bool) (domain.Assignment, error) {
	next := current
	next.Key, next.Workspace = project.Key, space
	if next.RelativePath == "" || !keep {
		path, err := Relative(project.NamespacePath, namespace)
		if err != nil {
			return domain.Assignment{}, err
		}
		next.NamespaceRoot, next.RelativePath, next.ProjectPath = namespace, path, ""
	}
	return next, nil
}

func AssignmentPath(root string, a domain.Assignment) string {
	return filepath.Join(root, filepath.FromSlash(a.RelativePath))
}

// PathConflicts returns one conflicting peer for every duplicate or nested
// checkout. Preview and commit use the same case and Unicode normalization.
func PathConflicts(root string, paths map[domain.Key]string) map[domain.Key]domain.Key {
	byPath := make(map[string]domain.Key, len(paths))
	issues := make(map[domain.Key]domain.Key)
	for key, path := range paths {
		folded := config.Fold(path)
		if other, found := byPath[folded]; found {
			issues[key], issues[other] = other, key
		} else {
			byPath[folded] = key
		}
	}
	root = config.Fold(root)
	for path, key := range byPath {
		for parent := filepath.Dir(path); parent != root && parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if other, found := byPath[parent]; found {
				issues[key], issues[other] = other, key
				break
			}
		}
	}
	return issues
}

func (w *Workspace) Path(a domain.Assignment) string {
	return CheckoutPath(a)
}

func CheckoutPath(a domain.Assignment) string {
	return AssignmentPath(a.WorkspacePath, a)
}

func splitPath(path string) []string { return strings.Split(strings.TrimPrefix(path, "/"), "/") }

// openDir walks from / using directory descriptors and never follows a symlink.
func openDir(path string, create bool) (int, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return -1, fmt.Errorf("invalid absolute path %q", path)
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	if path == "/" {
		return fd, nil
	}
	for _, part := range splitPath(path) {
		next, openErr := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(openErr, unix.ENOENT) && create {
			openErr = unix.Mkdirat(fd, part, 0755)
			if openErr == nil || errors.Is(openErr, unix.EEXIST) {
				next, openErr = unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			}
		}
		_ = unix.Close(fd)
		if openErr != nil {
			return -1, fmt.Errorf("%s (%s): %w", path, part, openErr)
		}
		fd = next
	}
	return fd, nil
}

type identity struct {
	Device uint64 `yaml:"device"`
	Inode  uint64 `yaml:"inode"`
}

func directoryID(path string) (identity, error) {
	fd, err := openDir(path, false)
	if err != nil {
		return identity{}, err
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return identity{}, err
	}
	return identity{uint64(st.Dev), uint64(st.Ino)}, nil
}

func (w *Workspace) checkPath(path string) (bool, error) {
	var root string
	for _, r := range *w.roots.Load() {
		if strings.HasPrefix(path, r.Path+"/") {
			root = r.Path
			break
		}
	}
	return checkUnder(root, path)
}

func checkUnder(root, path string) (bool, error) {
	if root == "" {
		return false, errors.New("workspace not found")
	}
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == "." || !validRelative(filepath.ToSlash(relative)) {
		return false, fmt.Errorf("path is outside the workspace or has an invalid component: %q", path)
	}
	fd, err := openDir(root, false)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		var metadata unix.Stat_t
		err := unix.Fstatat(fd, ".git", &metadata, unix.AT_SYMLINK_NOFOLLOW)
		if !errors.Is(err, os.ErrNotExist) {
			_ = unix.Close(fd)
			if err != nil {
				return false, err
			}
			return false, fmt.Errorf("path is inside another Git repository: %s", path)
		}
		dir := os.NewFile(uintptr(fd), "workspace")
		names, readErr := dir.Readdirnames(-1)
		if readErr != nil {
			_ = dir.Close()
			return false, readErr
		}
		found := false
		for _, name := range names {
			if name == part {
				found = true
				continue
			}
			if config.Fold(name) == config.Fold(part) {
				_ = dir.Close()
				return false, fmt.Errorf("case or Unicode collision: %q and %q in %s", name, part, path)
			}
		}
		if !found {
			_ = dir.Close()
			return false, nil
		}
		next, openErr := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		_ = dir.Close()
		if openErr != nil {
			return false, fmt.Errorf("%s (%s): expected a regular directory: %w", path, part, openErr)
		}
		fd = next
	}
	_ = unix.Close(fd)
	return true, nil
}

func (w *Workspace) Present(a domain.Assignment) (bool, error) { return w.checkPath(w.Path(a)) }

func renameDirectory(from, to string, expected identity) error {
	src, err := openDir(filepath.Dir(from), false)
	if err != nil {
		return err
	}
	defer unix.Close(src)
	dst, err := openDir(filepath.Dir(to), true)
	if err != nil {
		return err
	}
	defer unix.Close(dst)
	old, newName := filepath.Base(from), filepath.Base(to)
	var st unix.Stat_t
	if err := unix.Fstatat(src, old, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || (identity{uint64(st.Dev), uint64(st.Ino)}) != expected {
		return fmt.Errorf("source directory changed: %s", from)
	}
	if err := renameExclusive(src, old, dst, newName); err != nil {
		return fmt.Errorf("move %s → %s: %w", from, to, err)
	}
	return errors.Join(unix.Fsync(src), unix.Fsync(dst))
}

func collision(a, b string) bool {
	a, b = config.Fold(a), config.Fold(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
