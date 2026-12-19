package tools

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"gitmate/internal/config"
	"gitmate/internal/git"
)

type Tools struct {
	Config    config.Tools
	TokenEnvs []string
}

func (t Tools) Command(ctx context.Context, name, path, address string) (*exec.Cmd, error) {
	var tool config.Tool
	switch name {
	case "lazygit":
		tool = t.Config.Lazygit
	case "editor":
		tool = t.Config.Editor
	case "terminal":
		tool = t.Config.Terminal
	case "file_manager":
		tool = t.Config.FileManager
	case "browser":
		tool = t.Config.Browser
	case "clipboard":
		tool = t.Config.Clipboard
	default:
		return nil, fmt.Errorf("unknown external tool %q", name)
	}
	if strings.TrimSpace(tool.Command) == "" {
		return nil, fmt.Errorf("configure tools.%s.command", name)
	}
	binary, err := exec.LookPath(tool.Command)
	// Older configurations used the optional VS Code shell command.
	if err != nil && runtime.GOOS == "darwin" && name == "editor" && tool.IsVSCodeCLI() {
		tool = config.DefaultEditor()
		binary, err = exec.LookPath(tool.Command)
	}
	if err != nil {
		return nil, fmt.Errorf("executable %q not found: %w", tool.Command, err)
	}
	args := make([]string, len(tool.Args))
	replace := strings.NewReplacer("{path}", path, "{url}", address)
	for i, item := range tool.Args {
		args[i] = replace.Replace(item)
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = git.Environment(t.TokenEnvs)
	if name == "lazygit" || name == "terminal" || name == "editor" {
		cmd.Dir = path
	}
	if name == "clipboard" {
		cmd.Stdin = strings.NewReader(path)
	}
	return cmd, nil
}
