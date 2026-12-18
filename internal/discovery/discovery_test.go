package discovery

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gitmate/internal/config"
)

func TestRateLimitAndOffsetFallback(t *testing.T) {
	var projectCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v4/projects":
			projectCalls.Add(1)
			if r.URL.Query().Get("pagination") == "keyset" {
				http.Error(w, "unsupported", 400)
				return
			}
			if projectCalls.Load() == 2 {
				w.Header().Set("Retry-After", "0")
				http.Error(w, "slow down", 429)
				return
			}
			if r.URL.Query().Get("page") == "1" {
				w.Header().Set("X-Next-Page", "2")
			}
			w.Header().Set("X-Page", r.URL.Query().Get("page"))
			fmt.Fprintf(w, `[{"id":%s,"path_with_namespace":"team/project%s"}]`, r.URL.Query().Get("page"), r.URL.Query().Get("page"))
		case "/api/v4/groups":
			fmt.Fprint(w, "[]")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("TEST_DISCOVERY_TOKEN", "sensitive")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var progress []string
	p, g, err := Catalog(ctx, config.Instance{Name: "test", URL: server.URL, TokenEnv: "TEST_DISCOVERY_TOKEN"}, func(resource string, page, count int) {
		progress = append(progress, fmt.Sprintf("%s:%d:%d", resource, page, count))
	})
	if err != nil || len(p) != 2 || len(g) != 0 || projectCalls.Load() != 4 {
		t.Fatalf("projects=%+v groups=%+v calls=%d err=%v", p, g, projectCalls.Load(), err)
	}
	if got := strings.Join(progress, " "); got != "projects:1:0 projects:1:0 projects:2:1 groups:1:0" {
		t.Fatalf("unexpected pagination progress: %s", got)
	}
}

func TestRedirectKeepsTokenOnConfiguredOrigin(t *testing.T) {
	var reached atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Store(true)
		fmt.Fprint(w, "[]")
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer source.Close()
	t.Setenv("TEST_DISCOVERY_TOKEN", "sensitive")
	_, _, err := Catalog(context.Background(), config.Instance{Name: "test", URL: source.URL, TokenEnv: "TEST_DISCOVERY_TOKEN"}, nil)
	if err == nil || reached.Load() {
		t.Fatalf("untrusted redirect was followed: %v", err)
	}
}
