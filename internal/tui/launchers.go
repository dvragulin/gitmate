package tui

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gitmate/internal/config"
)

func terminalEditor(tool config.Tool) bool {
	return slices.Contains([]string{"vi", "vim", "nvim", "nano", "hx", "helix", "micro", "emacs", "kak"}, filepath.Base(tool.Command))
}

func launcherName(tool config.Tool) string {
	if runtime.GOOS == "darwin" && tool.IsVSCodeCLI() {
		return "Visual Studio Code"
	}
	if tool.Command == "open" && len(tool.Args) >= 2 && tool.Args[0] == "-a" {
		return tool.Args[1]
	}
	return tool.Command
}

func customLauncher(value string) config.Tool {
	if runtime.GOOS == "darwin" && (!strings.Contains(value, "/") || strings.HasSuffix(value, ".app")) {
		return config.Tool{Command: "open", Args: []string{"-a", value, "{path}"}}
	}
	return config.Tool{Command: value, Args: []string{"{path}"}}
}

func cycleLauncher(kind string, current, original config.Tool, delta int) config.Tool {
	choices := []config.Tool{original}
	apps := []string{"Visual Studio Code", "Cursor", "Zed", "Sublime Text", "GoLand", "IntelliJ IDEA", "PyCharm", "WebStorm", "Xcode"}
	if kind == "terminal" {
		apps = []string{"iTerm", "Terminal", "Ghostty", "Warp", "WezTerm", "Alacritty", "kitty"}
	}
	if runtime.GOOS != "darwin" {
		apps = []string{"code", "codium", "cursor", "zed", "subl"}
		if kind == "terminal" {
			return cycleTool(append(choices,
				config.Tool{Command: "gnome-terminal", Args: []string{"--working-directory", "{path}"}},
				config.Tool{Command: "konsole", Args: []string{"--workdir", "{path}"}},
				config.Tool{Command: "kitty", Args: []string{"--directory", "{path}"}},
				config.Tool{Command: "alacritty", Args: []string{"--working-directory", "{path}"}}), current, delta)
		}
	}
	for _, app := range apps {
		if launcherName(original) != app {
			choices = append(choices, customLauncher(app))
		}
	}
	return cycleTool(choices, current, delta)
}

func cycleTool(choices []config.Tool, current config.Tool, delta int) config.Tool {
	i := slices.IndexFunc(choices, func(t config.Tool) bool { return launcherName(t) == launcherName(current) })
	if i < 0 {
		return choices[0]
	}
	return choices[(i+len(choices)+delta)%len(choices)]
}
