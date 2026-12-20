package discovery

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	gitlab "gitlab.com/gitlab-org/api/client-go"
	"gitmate/internal/config"
	"gitmate/internal/domain"
)

const pageSize = 100

func Catalog(ctx context.Context, instance config.Instance, progress func(resource string, page, loaded int)) ([]domain.Project, []domain.Group, error) {
	return gitlabCatalog(ctx, instance, false, progress)
}

// Starred uses the signed-in user's stars independently of project membership.
func Starred(ctx context.Context, source config.Source, progress func(string, int, int)) ([]domain.Project, error) {
	load := gitlabCatalog
	if source.Provider == config.GitHubProvider {
		load = githubCatalog
	}
	projects, _, err := load(ctx, source.Instance, true, progress)
	return projects, err
}

func gitlabCatalog(ctx context.Context, instance config.Instance, starred bool, progress func(string, int, int)) ([]domain.Project, []domain.Group, error) {
	token := os.Getenv(instance.TokenEnv)
	if strings.TrimSpace(token) == "" {
		return nil, nil, fmt.Errorf("environment variable %s is not set", instance.TokenEnv)
	}
	base, err := url.Parse(instance.URL)
	if err != nil || !config.SecureAPIURL(base) {
		return nil, nil, errors.New("GitLab API requires HTTPS except on a loopback IP")
	}
	client, err := gitlab.NewClient(token, gitlab.WithBaseURL(instance.URL), gitlab.WithCustomRetryMax(3), gitlab.WithCustomRetry(retryablehttp.DefaultRetryPolicy),
		gitlab.WithHTTPClient(&http.Client{
			Transport: paginationTransport{http.DefaultTransport}, Timeout: 30 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Scheme != base.Scheme || !strings.EqualFold(req.URL.Host, base.Host) || req.URL.User != nil || len(via) > 5 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		}))
	if err != nil {
		return nil, nil, errors.New("could not initialize the GitLab API client")
	}
	projects, firstStatus, err := listProjects(ctx, client, instance.Name, true, starred, progress)
	if firstStatus == http.StatusBadRequest || firstStatus == http.StatusUnprocessableEntity {
		projects, _, err = listProjects(ctx, client, instance.Name, false, starred, progress)
	}
	if err != nil {
		return nil, nil, err
	}
	if starred {
		return projects, nil, nil
	}
	groups, err := groups(ctx, client, instance.Name, progress)
	return projects, groups, err
}

// Normalize Link parameters before passing them to the SDK; GitLab proxies
// can append optional parameters or provide malformed headers.
type paginationTransport struct{ http.RoundTripper }

func (t paginationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.RoundTripper.RoundTrip(req)
	if err != nil {
		return resp, err
	}
	if resp.StatusCode == http.StatusTooManyRequests && resp.Header.Get("RateLimit-Reset") == "" {
		retry := resp.Header.Get("Retry-After")
		if seconds, err := strconv.Atoi(retry); err == nil && seconds >= 0 {
			resp.Header.Set("RateLimit-Reset", strconv.FormatInt(time.Now().Unix()+int64(seconds), 10))
		} else if reset, err := http.ParseTime(retry); err == nil {
			resp.Header.Set("RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		}
	}
	next := paginationLink(resp.Header)
	resp.Header.Del("Link")
	if next != "" {
		resp.Header.Set("Link", "<"+next+">;rel=\"next\"")
	}
	return resp, nil
}

func paginationLink(header http.Header) string {
	for _, value := range header.Values("Link") {
		for _, part := range strings.Split(value, ",") {
			address, params, ok := strings.Cut(part, ">")
			address = strings.TrimSpace(address)
			if !ok || !strings.HasPrefix(address, "<") {
				continue
			}
			for _, param := range strings.Split(params, ";") {
				name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
				if ok && name == "rel" && strings.Trim(value, "\" ") == "next" {
					return address[1:]
				}
			}
		}
	}
	return ""
}

func listProjects(ctx context.Context, client *gitlab.Client, name string, keyset, starred bool, progress func(string, int, int)) ([]domain.Project, int, error) {
	opt := &gitlab.ListProjectsOptions{ListOptions: gitlab.ListOptions{PerPage: pageSize},
		OrderBy: gitlab.Ptr("id"), Sort: gitlab.Ptr("asc")}
	if starred {
		opt.Starred = gitlab.Ptr(true)
	}
	if keyset {
		opt.Pagination = "keyset"
	} else {
		opt.Page = 1
	}
	var result []domain.Project
	seen := make(map[int]bool)
	for page := 1; ; page++ {
		if progress != nil {
			progress("projects", page, len(result))
		}
		items, resp, err := client.Projects.ListProjects(opt, gitlab.WithContext(ctx))
		if err != nil {
			firstStatus := 0
			if len(result) == 0 && resp != nil {
				firstStatus = resp.StatusCode
			}
			return nil, firstStatus, pageError(ctx, "projects", resp)
		}
		if items == nil {
			return nil, 0, errors.New("projects: invalid GitLab project list")
		}
		maxID := 0
		for _, item := range items {
			if item == nil || item.ID <= 0 || item.PathWithNamespace == "" || seen[item.ID] {
				return nil, 0, errors.New("projects: invalid or duplicate GitLab API record")
			}
			seen[item.ID] = true
			maxID = max(maxID, item.ID)
			p := domain.Project{Key: domain.Key{Instance: name, ProjectID: int64(item.ID)},
				Name: item.Name, Path: item.Path, NamespacePath: item.PathWithNamespace, Description: item.Description,
				DefaultBranch: item.DefaultBranch, SSH: item.SSHURLToRepo, HTTP: item.HTTPURLToRepo, Web: item.WebURL,
				Archived: item.Archived, Visibility: string(item.Visibility), Topics: item.Topics, Available: true}
			if item.Namespace != nil {
				p.Namespace = item.Namespace.FullPath
			}
			if item.LastActivityAt != nil {
				p.LastActivity = *item.LastActivityAt
			}
			result = append(result, p)
		}
		if keyset && resp.NextLink == "" && (resp.NextPage > 0 || resp.CurrentPage > 0) {
			return listProjects(ctx, client, name, false, starred, progress)
		}
		if keyset && (resp.NextLink != "" || len(items) == pageSize) {
			cursor := maxID
			if resp.NextLink != "" {
				link, err := url.Parse(resp.NextLink)
				if err != nil {
					return nil, 0, errors.New("projects: invalid GitLab pagination link")
				}
				query := link.Query()
				if query.Get("id_after") == "" && query.Get("page") != "" {
					return listProjects(ctx, client, name, false, starred, progress)
				}
				cursor, err = strconv.Atoi(query.Get("id_after"))
				if err != nil || cursor != maxID {
					return nil, 0, errors.New("projects: invalid GitLab pagination cursor")
				}
			}
			if cursor <= 0 || opt.IDAfter != nil && cursor <= *opt.IDAfter {
				return nil, 0, errors.New("projects: GitLab pagination cursor did not advance")
			}
			opt.IDAfter = &cursor
			continue
		}
		next, err := nextPage(resp, opt.Page, len(items))
		if err != nil {
			return nil, 0, err
		}
		if next == 0 {
			return result, 0, nil
		}
		opt.Page = next
	}
}

func groups(ctx context.Context, client *gitlab.Client, name string, progress func(string, int, int)) ([]domain.Group, error) {
	opt := &gitlab.ListGroupsOptions{ListOptions: gitlab.ListOptions{PerPage: pageSize, Page: 1},
		AllAvailable: gitlab.Ptr(true), OrderBy: gitlab.Ptr("id"), Sort: gitlab.Ptr("asc")}
	var result []domain.Group
	seen := make(map[int]bool)
	for {
		if progress != nil {
			progress("groups", opt.Page, len(result))
		}
		items, resp, err := client.Groups.ListGroups(opt, gitlab.WithContext(ctx))
		if err != nil {
			return nil, pageError(ctx, "groups", resp)
		}
		for _, item := range items {
			if item == nil || item.ID <= 0 || item.FullPath == "" {
				return nil, errors.New("groups: invalid GitLab API record")
			}
			if seen[item.ID] {
				return nil, errors.New("groups: duplicate record during GitLab pagination")
			}
			seen[item.ID] = true
			result = append(result, domain.Group{Instance: name, ID: int64(item.ID), Name: item.Name, Path: item.Path,
				FullPath: item.FullPath, ParentID: int64(item.ParentID)})
		}
		next, err := nextPage(resp, opt.Page, len(items))
		if err != nil {
			return nil, err
		}
		if next == 0 {
			return result, nil
		}
		opt.Page = next
	}
}

func nextPage(resp *gitlab.Response, page, count int) (int, error) {
	next := resp.NextPage
	if next == 0 && resp.NextLink != "" {
		link, err := url.Parse(resp.NextLink)
		if err != nil {
			return 0, errors.New("invalid GitLab pagination link")
		}
		next, err = strconv.Atoi(link.Query().Get("page"))
		if err != nil || next <= 0 {
			return 0, errors.New("invalid GitLab pagination page")
		}
	}
	if next == 0 && (resp.TotalPages > page || count == pageSize && resp.TotalPages == 0) {
		next = page + 1
	}
	if next != 0 && next != page+1 {
		return 0, errors.New("unexpected GitLab pagination sequence")
	}
	return next, nil
}

func pageError(ctx context.Context, resource string, resp *gitlab.Response) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if resp == nil {
		return fmt.Errorf("%s: GitLab is unreachable or the connection was interrupted", resource)
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%s: GitLab rejected the API token (HTTP %d)", resource, resp.StatusCode)
	}
	if resp.StatusCode == http.StatusOK {
		return fmt.Errorf("%s: GitLab returned an invalid response", resource)
	}
	return fmt.Errorf("%s: GitLab returned HTTP %d", resource, resp.StatusCode)
}
