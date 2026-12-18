package discovery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gitmate/internal/config"
)

func TestGitHubCatalogKeepsAffiliationAcrossPages(t *testing.T) {
	t.Setenv("TEST_GITHUB_TOKEN", "test-token")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/repos" || r.URL.Query().Get("affiliation") != "owner,organization_member" ||
			r.URL.Query().Get("per_page") != "100" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Errorf("unexpected GitHub request path or query: %s", r.URL.RequestURI())
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		switch r.URL.Query().Get("page") {
		case "1":
			w.Header().Set("Link", `</user/repos?page=2&affiliation=collaborator>; rel="next"`)
			fmt.Fprint(w, `[{"id":1,"name":"local","full_name":"alice/local","owner":{"id":12,"login":"alice"},"private":true,"archived":true,"ssh_url":"git@github.com:alice/local.git","clone_url":"https://github.com/alice/local.git"}]`)
		case "2":
			fmt.Fprint(w, `[{"id":2,"name":"tool","full_name":"team/tool","owner":{"id":13,"login":"team"},"default_branch":"main","topics":["devops"]}]`)
		default:
			http.Error(w, "invalid page", http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	var pages []int
	projects, groups, err := GitHubCatalog(context.Background(), config.Instance{Name: "gh", URL: srv.URL, TokenEnv: "TEST_GITHUB_TOKEN"},
		func(_ string, page, _ int) { pages = append(pages, page) })
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 || len(groups) != 2 || len(pages) != 2 ||
		projects[0].NamespacePath != "alice/local" || projects[0].Visibility != "private" || !projects[0].Archived ||
		projects[0].SSH != "git@github.com:alice/local.git" || projects[1].Namespace != "team" ||
		projects[1].DefaultBranch != "main" || groups[1].FullPath != "team" {
		t.Fatalf("unexpected GitHub catalog: %+v %+v", projects, groups)
	}
}

func TestGitHubCatalogRejectsCrossOriginPaginationAndRedirects(t *testing.T) {
	t.Setenv("TEST_GITHUB_TOKEN", "test-token")
	var visited atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visited.Store(true)
	}))
	defer target.Close()
	for _, redirect := range []bool{false, true} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if redirect {
				http.Redirect(w, r, target.URL+"/user/repos?page=2", http.StatusFound)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=2>; rel="next"`, target.URL))
			fmt.Fprint(w, `[{"id":1,"name":"local","full_name":"alice/local","owner":{"id":12,"login":"alice"}}]`)
		}))
		projects, _, err := GitHubCatalog(context.Background(), config.Instance{Name: "gh", URL: srv.URL, TokenEnv: "TEST_GITHUB_TOKEN"}, nil)
		srv.Close()
		if err == nil || len(projects) > 0 || visited.Load() || strings.Contains(err.Error(), "test-token") {
			t.Fatalf("expected a safe GitHub failure for redirect=%v: %v", redirect, err)
		}
	}
}
