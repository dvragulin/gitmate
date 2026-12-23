package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gitmate/internal/config"
)

// A submodule is eligible only when its worktree and private Git directory
// belong to the same checkout. Keep its reviewed HEAD and branch state too.
type DeletionSubmodule struct {
	Path        string
	gitDir      string
	fingerprint [32]byte
}

func (m Manager) VerifyDeletable(ctx context.Context, path string, expected []string) ([]DeletionSubmodule, error) {
	if err := m.Verify(ctx, path, expected); err != nil {
		return nil, err
	}
	if err := m.verifyRoot(ctx, path, "delete"); err != nil {
		return nil, err
	}
	return m.deletionSubmodules(ctx, path, filepath.Join(path, ".git"))
}

type gitlink struct {
	path, oid string
}

func validModulePath(path string) bool {
	for part := range strings.SplitSeq(path, "/") {
		if !config.ValidSegment(part) {
			return false
		}
	}
	return true
}

// Git stores submodule metadata by name, which can differ from its path.
func (m Manager) registeredModules(ctx context.Context, root string) (map[string]gitlink, error) {
	file := filepath.Join(root, ".gitmodules")
	if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("cannot verify submodule registrations in .gitmodules")
	}
	registrations, err := m.command(ctx, "read submodules", root, "config", "--no-includes", "--file", file, "--null", "--list")
	if err != nil {
		return nil, err
	}
	index, err := m.command(ctx, "read gitlinks", root, "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	links := map[string]string{}
	for record := range bytes.SplitSeq(index, []byte{0}) {
		if !bytes.HasPrefix(record, []byte("160000 ")) {
			continue
		}
		header, path, ok := strings.Cut(string(record), "\t")
		fields := strings.Fields(header)
		if ok && len(fields) == 3 && fields[2] == "0" {
			links[path] = fields[1]
		}
	}
	modules := map[string]gitlink{}
	for field := range bytes.SplitSeq(registrations, []byte{0}) {
		key, path, _ := strings.Cut(string(field), "\n")
		if !strings.HasPrefix(key, "submodule.") || !strings.HasSuffix(key, ".path") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".path")
		if !validModulePath(name) || !validModulePath(path) || modules[name].path != "" {
			return nil, errors.New("invalid or duplicate submodule registration")
		}
		modules[name] = gitlink{path, links[path]}
	}
	return modules, nil
}

func (m Manager) deletionSubmodules(ctx context.Context, root, gitDir string) ([]DeletionSubmodule, error) {
	dir := filepath.Join(gitDir, "modules")
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("unsafe submodule storage directory")
	}
	registered, err := m.registeredModules(ctx, root)
	if err != nil {
		return nil, err
	}

	// Walk the metadata, not just .gitmodules. Orphaned and deinitialized
	// repositories can still hold local commits and must not be discarded.
	var result []DeletionSubmodule
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == dir {
			return nil
		}
		name := strings.TrimPrefix(path, dir+string(filepath.Separator))
		if !d.IsDir() {
			return fmt.Errorf("unverified submodule data in %s", path)
		}
		link, ok := registered[name]
		if !ok {
			// A submodule name can contain multiple path components.
			return nil
		}
		sub, err := m.reviewSubmodule(ctx, filepath.Join(root, link.path), path, link.oid)
		if err != nil {
			return fmt.Errorf("submodule %s: %w", link.path, err)
		}
		result = append(result, sub)
		children, err := m.deletionSubmodules(ctx, sub.Path, path)
		if err != nil {
			return fmt.Errorf("submodule %s: %w", link.path, err)
		}
		result = append(result, children...)
		return filepath.SkipDir
	})
	return result, err
}

func (m Manager) reviewSubmodule(ctx context.Context, path, gitDir, oid string) (DeletionSubmodule, error) {
	var sub DeletionSubmodule
	if oid == "" {
		return sub, errors.New("missing or conflicted gitlink in parent index")
	}
	if actual, err := filepath.EvalSymlinks(path); err != nil || actual != path {
		return sub, errors.New("missing or redirected working directory")
	}
	if info, err := os.Lstat(filepath.Join(path, ".git")); err != nil || !info.Mode().IsRegular() {
		return sub, errors.New("expected an initialized submodule with a .git file")
	}
	if err := verifyGitDir(gitDir, "delete"); err != nil {
		return sub, err
	}
	out, err := m.command(ctx, "verify submodule", path, "rev-parse", "--absolute-git-dir", "--show-toplevel", "HEAD")
	if err != nil {
		return sub, err
	}
	head, matches := strings.CutPrefix(string(out), gitDir+"\n"+path+"\n")
	if !matches {
		return sub, errors.New("Git directory or worktree does not match the parent checkout")
	}
	if head != oid+"\n" {
		return sub, errors.New("HEAD differs from the commit recorded in the parent index")
	}
	out, err = m.command(ctx, "submodule status", path, "status", "--porcelain=v2", "--branch", "--show-stash", "--untracked-files=all", "--ignore-submodules=none", "-z")
	if err != nil {
		return sub, err
	}
	status, err := ParseStatus(out)
	if err != nil {
		return sub, err
	}
	if status.Dirty {
		return sub, errors.New("uncommitted changes or untracked files")
	}
	if bytes.Contains(out, []byte("# stash ")) {
		return sub, errors.New("local stashes would be lost")
	}
	local, err := m.command(ctx, "check submodule commits", path, "rev-list", "--max-count=1", "HEAD", "--branches", "--not", "--remotes")
	if err != nil {
		return sub, err
	}
	if len(local) > 0 {
		return sub, errors.New("commits missing from remote-tracking branches")
	}
	return DeletionSubmodule{Path: path, gitDir: gitDir, fingerprint: sha256.Sum256(out)}, nil
}
