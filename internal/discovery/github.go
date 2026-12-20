package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"gitmate/internal/config"
	"gitmate/internal/domain"
)

type githubRepo struct {
	ID       int64
	Name     string
	FullName string `json:"full_name"`
	Owner    struct {
		ID    int64
		Login string
	}
	Description       string
	DefaultBranch     string `json:"default_branch"`
	SSH               string `json:"ssh_url"`
	HTTPS             string `json:"clone_url"`
	Web               string `json:"html_url"`
	Archived, Private bool
	Visibility        string
	PushedAt          time.Time `json:"pushed_at"`
	Topics            []string
}

func GitHubCatalog(ctx context.Context, inst config.Instance, progress func(string, int, int)) ([]domain.Project, []domain.Group, error) {
	return githubCatalog(ctx, inst, false, progress)
}

func githubCatalog(ctx context.Context, inst config.Instance, starred bool, progress func(string, int, int)) ([]domain.Project, []domain.Group, error) {
	token := strings.TrimSpace(os.Getenv(inst.TokenEnv))
	if token == "" {
		return nil, nil, fmt.Errorf("environment variable %s is not set", inst.TokenEnv)
	}
	base, err := url.Parse(inst.URL)
	if err != nil || !config.SecureAPIURL(base) {
		return nil, nil, errors.New("GitHub API requires HTTPS except on a loopback IP")
	}
	if base.Path == "" {
		base.Path = "/"
	}
	endpoint := base.JoinPath("user", "repos")
	query := url.Values{"affiliation": {"owner,organization_member"}, "per_page": {"100"}, "sort": {"full_name"}}
	if starred {
		endpoint = base.JoinPath("user", "starred")
		query = url.Values{"per_page": {"100"}}
	}
	client := retryablehttp.NewClient()
	client.Logger = nil
	client.RetryMax = 2
	client.ErrorHandler = retryablehttp.PassthroughErrorHandler
	client.HTTPClient = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !sameAPIOrigin(endpoint, req.URL) || len(via) > 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}}

	var projects []domain.Project
	var groups []domain.Group
	seen := make(map[int64]bool)
	owners := make(map[int64]bool)
	for page := 1; ; page++ {
		if progress != nil {
			progress("repositories", page, len(projects))
		}
		query.Set("page", strconv.Itoa(page))
		endpoint.RawQuery = query.Encode()
		repos, next, err := githubPage(ctx, client, endpoint, token)
		if err != nil {
			return nil, nil, err
		}
		for _, repo := range repos {
			owner, name, ok := strings.Cut(repo.FullName, "/")
			if repo.ID <= 0 || repo.Owner.ID <= 0 || !ok || !strings.EqualFold(owner, repo.Owner.Login) ||
				!config.ValidSegment(owner) || !config.ValidSegment(name) || seen[repo.ID] {
				return nil, nil, errors.New("invalid or duplicate GitHub repository record")
			}
			seen[repo.ID] = true
			visibility := repo.Visibility
			if visibility == "" {
				visibility = "public"
				if repo.Private {
					visibility = "private"
				}
			}
			projects = append(projects, domain.Project{Key: domain.Key{Instance: inst.Name, ProjectID: repo.ID},
				Name: repo.Name, Path: name, Namespace: owner, NamespacePath: repo.FullName, Description: repo.Description,
				DefaultBranch: repo.DefaultBranch, SSH: repo.SSH, HTTP: repo.HTTPS, Web: repo.Web, Archived: repo.Archived,
				Available: true, Visibility: visibility, LastActivity: repo.PushedAt, Topics: repo.Topics})
			if !owners[repo.Owner.ID] {
				owners[repo.Owner.ID] = true
				groups = append(groups, domain.Group{Instance: inst.Name, ID: repo.Owner.ID, Name: owner, Path: owner, FullPath: owner})
			}
		}
		if next == "" {
			return projects, groups, nil
		}
		link, err := endpoint.Parse(next)
		if err != nil || !sameAPIOrigin(endpoint, link) || link.Path != endpoint.Path ||
			link.Query().Get("page") != strconv.Itoa(page+1) {
			return nil, nil, errors.New("invalid GitHub pagination link")
		}
		// Rebuild the query from the original affiliation rather than from the Link header.
	}
}

func sameAPIOrigin(a, b *url.URL) bool {
	return b.User == nil && a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host)
}

func githubPage(ctx context.Context, client *retryablehttp.Client, endpoint *url.URL, token string) ([]githubRepo, string, error) {
	req, err := retryablehttp.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, "", errors.New("could not create GitHub request")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		return nil, "", errors.New("GitHub API is unreachable or the connection was interrupted")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusForbidden && resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, "", errors.New("GitHub API rate limit reached")
	default:
		return nil, "", fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}
	var repos []githubRepo
	if err := json.NewDecoder(resp.Body).Decode(&repos); err != nil || repos == nil {
		return nil, "", errors.New("GitHub API returned an invalid repository list")
	}
	return repos, paginationLink(resp.Header), nil
}
