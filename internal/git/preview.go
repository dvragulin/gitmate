package git

import (
	"bytes"
	"context"
	"errors"
	"strings"
)

type limitedOutput struct {
	buf   bytes.Buffer
	limit int
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if o.limit > 0 {
		p = p[:min(n, o.limit-o.buf.Len())]
	}
	_, err := o.buf.Write(p)
	return n, err
}

func (m Manager) Preview(ctx context.Context, path, tab string) (string, error) {
	var args []string
	switch tab {
	case "README":
		files, err := m.command(ctx, "preview", path, "ls-tree", "--name-only", "HEAD")
		if err != nil {
			return "", err
		}
		for _, file := range strings.Split(string(files), "\n") {
			switch strings.ToLower(file) {
			case "readme.md", "readme", "readme.rst", "readme.txt", "readme.adoc":
				args = []string{"cat-file", "blob", "HEAD:" + file}
			}
			if args != nil {
				break
			}
		}
		if args == nil {
			return "No README in HEAD", nil
		}
	case "Changes":
		args = []string{"status", "--short", "--branch", "--ignore-submodules=all"}
	case "Commits":
		args = []string{"log", "-n", "25", "--no-color", "--format=%h %ar %s"}
	case "Branches":
		args = []string{"for-each-ref", "--count=100", "--sort=-committerdate", "--format=%(HEAD) %(refname:short) %(upstream:track)", "refs/heads/"}
	default:
		return "", errors.New("unknown preview tab")
	}
	data, err := m.command(ctx, "preview", path, args...)
	return string(data), err
}
