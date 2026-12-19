package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitmate/internal/domain"
)

func TestDeleteRecoveryNeverRemovesFiles(t *testing.T) {
	w, _, _ := setup(t)
	a := domain.Assignment{Key: domain.Key{Instance: "demo", ProjectID: 1}, Workspace: "source", WorkspacePath: w.resolve("source"), RelativePath: "team/repo", Managed: true}
	w.items[a.Key] = a
	if err := os.MkdirAll(filepath.Join(w.Path(a), ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	target, err := w.DeleteTarget(a.Key)
	if err != nil {
		t.Fatal(err)
	}
	d := deletion{Target: target, Staged: filepath.Join(filepath.Dir(target.Path), deletePrefix+"example"), OperationID: 12}
	if err := w.stageDelete(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	results := w.Recover()
	if len(results) != 1 || results[0].Completed || !strings.Contains(results[0].Message, d.Staged) {
		t.Fatal(results)
	}
	if _, err := os.Stat(filepath.Join(d.Staged, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PrepareClone(a.Key, 13, a.Origin); err == nil {
		t.Fatal("clone accepted before recovery")
	}
	if err := os.Rename(d.Staged, target.Path); err != nil {
		t.Fatal(err)
	}
	results = w.Recover()
	if len(results) != 1 || results[0].Completed {
		t.Fatal(results)
	}
	if _, err := w.DeleteTarget(a.Key); err != nil {
		t.Fatal(err)
	}
	if err := w.stageDelete(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(d.Staged); err != nil {
		t.Fatal(err)
	}
	results = w.Recover()
	if len(results) != 1 || !results[0].Completed || results[0].OperationID != 12 {
		t.Fatal(results)
	}
	if after, ok := w.Get(a.Key); ok {
		t.Fatal(after)
	}
	if again := w.Recover(); len(again) != 0 {
		t.Fatal(again)
	}
}
