package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/domain"
	"golang.org/x/sys/unix"
)

// Custom paths are always relative to a workspace. Validate the original
// components before Join can collapse an empty segment or a parent reference.
func CustomAssignment(project domain.Project, current domain.Assignment, space, path string, batch bool) (domain.Assignment, error) {
	if batch {
		path = strings.TrimSuffix(path, "/") + "/" + filepath.Base(project.NamespacePath)
	}
	if !validRelative(path) || strings.HasPrefix(path, "~/") {
		return domain.Assignment{}, errors.New("Enter a relative path inside the workspace")
	}
	current.Key, current.Workspace = project.Key, space
	current.RelativePath, current.NamespaceRoot = path, ""
	// A custom leaf can no longer be reconstructed by adding a removed prefix.
	if project.ProjectID > 0 && validRelative(project.NamespacePath) {
		current.ProjectPath = project.NamespacePath
	}
	return current, nil
}

// Probe only reads the filesystem. Commit checks the reviewed paths again
// under the workspace lock before creating a journal.
func Probe(c *Change, clone bool) error {
	if c.From != "" && c.From != c.To && collision(c.From, c.To) {
		return errors.New("Source and destination overlap")
	}
	exists, err := checkUnder(c.After.WorkspacePath, c.To)
	if err != nil {
		return err
	}
	if exists {
		return errors.New("Destination already exists")
	}
	if c.From == "" || c.From == c.To {
		return nil
	}
	present, err := checkUnder(c.Before.WorkspacePath, c.From)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}
	if clone {
		return errors.New("Checkout already exists at the original path")
	}
	src, err := directoryID(c.From)
	if err != nil {
		return err
	}
	parent := filepath.Dir(c.To)
	for {
		id, err := directoryID(parent)
		if errors.Is(err, os.ErrNotExist) && parent != "/" {
			parent = filepath.Dir(parent)
			continue
		}
		if err != nil {
			return err
		}
		if src.Device != id.Device {
			return errors.New("Move requires the same filesystem")
		}
		break
	}
	c.Move = true
	c.ID = src
	return nil
}

// FreeSpace also works for a new root that the first clone will create.
func FreeSpace(root string) int64 {
	for root != "" {
		fd, err := openDir(root, false)
		if errors.Is(err, os.ErrNotExist) && root != "/" {
			root = filepath.Dir(root)
			continue
		}
		if err != nil {
			return -1
		}
		defer unix.Close(fd)
		var stat unix.Statfs_t
		if unix.Fstatfs(fd, &stat) != nil {
			return -1
		}
		return int64(stat.Bavail) * int64(stat.Bsize)
	}
	return -1
}

// CompleteDirectory never follows a symlink or offers a repository as a parent.
func CompleteDirectory(root, input string) ([]string, error) {
	parent, prefix := filepath.Split(input)
	if parent != "" && !validRelative(strings.TrimSuffix(parent, "/")) {
		return nil, errors.New("Enter a relative path inside the workspace")
	}
	fd, err := openDir(filepath.Join(root, parent), false)
	if err != nil {
		return nil, err
	}
	dir := os.NewFile(uintptr(fd), "workspace")
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var matches []string
	for _, e := range entries {
		name := e.Name()
		if strings.EqualFold(name, ".git") {
			return nil, nil
		}
		if !e.IsDir() || !config.ValidSegment(name) || !strings.HasPrefix(config.Fold(name), config.Fold(prefix)) || strings.HasPrefix(name, clonePrefix) || strings.HasPrefix(name, deletePrefix) {
			continue
		}
		child, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			continue
		}
		var st unix.Stat_t
		err = unix.Fstatat(child, ".git", &st, unix.AT_SYMLINK_NOFOLLOW)
		_ = unix.Close(child)
		if errors.Is(err, os.ErrNotExist) {
			matches = append(matches, parent+name+"/")
		}
	}
	slices.Sort(matches)
	return matches, nil
}
