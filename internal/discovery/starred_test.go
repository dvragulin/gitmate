package discovery

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"gitmate/internal/config"
)

func TestStarredPages(t *testing.T) {
	t.Setenv("TEST_STARS", "fixture")
	for _, provider := range []string{config.GitHubProvider, config.GitLabProvider} {
		t.Run(provider, func(t *testing.T) {
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.Method != "GET" || q.Get("per_page") != "100" {
					t.Error("wrong request")
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/user/starred":
					if provider != config.GitHubProvider || q.Has("affiliation") || r.Header.Get("Authorization") != "Bearer fixture" {
						t.Error("wrong GitHub scope or token")
					}
					if q.Get("page") == "1" {
						w.Header().Set("Link", `</user/starred?page=2>; rel="next"`)
					}
					fmt.Fprintf(w, `[{"id":%s,"full_name":"other/example%s","owner":{"id":7,"login":"other"}}]`, q.Get("page"), q.Get("page"))
				case "/api/v4/projects":
					if provider != config.GitLabProvider || q.Get("starred") != "true" || r.Header.Get("PRIVATE-TOKEN") != "fixture" {
						t.Error("wrong GitLab scope or token")
					}
					if q.Get("pagination") == "keyset" {
						http.Error(w, "unsupported", http.StatusBadRequest)
						return
					}
					if q.Get("page") == "1" {
						w.Header().Set("X-Next-Page", "2")
					}
					fmt.Fprintf(w, `[{"id":%s,"path_with_namespace":"group/repo%s"}]`, q.Get("page"), q.Get("page"))
				default:
					t.Errorf("unexpected endpoint %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer host.Close()
			source := config.Source{Instance: config.Instance{Name: "demo", URL: host.URL, TokenEnv: "TEST_STARS"}, Provider: provider}
			result, err := Starred(t.Context(), source, nil)
			if err != nil || len(result) != 2 || result[1].ProjectID != 2 || result[1].Instance != "demo" {
				t.Fatalf("%v %v", result, err)
			}
		})
	}
}
