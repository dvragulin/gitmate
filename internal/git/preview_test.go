package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPreviewReadsOnlyCommittedReadmeAndLimitsOutput(t *testing.T) {
	path := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = path
		cmd.Env = append(Environment(gitOverride), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, data)
		}
	}
	git("init", "-b", "main")
	file := filepath.Join(path, "README.md")
	if err := os.WriteFile(file, []byte("# Project\n"+strings.Repeat("x", 150000)), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md")
	git("-c", "user.name=Test", "-c", "user.email=test@example.test", "commit", "-m", "Initial commit")
	if err := os.WriteFile(file, []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	for tab, want := range map[string]string{"README": "# Project", "Branches": "main", "Changes": "README.md", "Commits": "Initial commit"} {
		data, err := (Manager{}).Preview(context.Background(), path, tab)
		if err != nil || !strings.Contains(data, want) || len(data) > 128<<10 {
			t.Fatalf("%s: length %d, err=%v", tab, len(data), err)
		}
	}
}

func TestProgressOnlyEmitsGitPhaseAndPercent(t *testing.T) {
	var got []string
	w := progressWriter{emit: func(s string) { got = append(got, s) }}
	for _, s := range []string{"remote: noise 50%\nReceiving obje", "cts:  12% (3/25) arbitrary text\r", "Receiving objects: 100%\nResolving deltas: 100%\r"} {
		if n, err := w.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatal("short write")
		}
	}
	if !slices.Equal(got, []string{"Receiving objects: 12%", "Receiving objects: 100%", "Resolving deltas: 100%"}) {
		t.Fatalf("progress: %v", got)
	}
}
