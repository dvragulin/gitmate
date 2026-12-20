package storage

import (
	"database/sql"
	"path/filepath"
	"testing"

	"gitmate/internal/domain"
)

func TestUpgradeCatalogWithStars(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "catalog.db")
	old, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.ExecContext(ctx, initialSchema+`
        PRAGMA user_version=1;
        INSERT INTO instances(name,url) VALUES('lab','https://gitlab.example.org'),('hub','https://api.github.com');
        INSERT INTO sync_state(instance,status,last_success) VALUES('lab','ONLINE',1234),('hub','ONLINE',5678);
        INSERT INTO projects(instance,project_id,name,namespace_path,archived,available,data)
        VALUES('lab',7,'tool','team/tool',0,1,'{"Instance":"lab","ProjectID":7,"NamespacePath":"team/tool"}');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = old.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(instance string) domain.Project {
		t.Helper()
		p, err := s.Project(ctx, domain.Key{Instance: instance, ProjectID: 7})
		must(err)
		return p
	}
	lab := read("lab")
	if lab.NamespacePath != "team/tool" || !lab.Available || lab.Starred || lab.StarOnly {
		t.Fatal("original project changed during upgrade", lab)
	}
	hub := domain.Project{Key: domain.Key{Instance: "hub", ProjectID: 7}, NamespacePath: "other/example"}
	must(s.ApplyStarred(ctx, "hub", []domain.Project{hub}))
	must(s.ApplyStarred(ctx, "lab", []domain.Project{lab}))
	if err = s.ApplyStarred(ctx, "lab", []domain.Project{hub}); err == nil {
		t.Fatal("accepted a different source's project")
	}
	if !read("lab").Starred {
		t.Fatal("failed transaction cleared old stars")
	}
	must(s.ApplyStarred(ctx, "lab", nil))
	if read("lab").Starred || !read("hub").Starred || !read("hub").StarOnly {
		t.Fatal("source memberships must be independent")
	}
	catalog, err := s.Catalog(ctx)
	must(err)
	if len(catalog.Projects) != 2 || len(catalog.Instances) != 2 {
		t.Fatal("unexpected catalog after migration")
	}
	for _, source := range catalog.Instances {
		if source.LastStarred.IsZero() || source.LastSuccess.UnixMilli() != map[string]int64{"hub": 5678, "lab": 1234}[source.Name] {
			t.Fatal("stars changed discovery time", source)
		}
	}
}
