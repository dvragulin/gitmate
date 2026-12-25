package app

import (
	"gitmate/internal/config"
	"gitmate/internal/domain"
)

// Visible applies saved preferences independently of the view's own filter.
func (s *Snapshot) Visible(view string, row domain.Row) bool {
	visibility := s.Visibility
	hidden := visibility.HiddenProjects[row.Key]
	if view == "hidden" {
		return hidden
	}
	return !hidden && (!visibility.HideArchived || !row.Archived)
}

// InScope matches a catalog view before search or visibility filters.
func (s *Snapshot) InScope(view string, row domain.Row) bool {
	switch view {
	case "projects":
		return !row.StarOnly
	case "starred":
		return row.Starred
	case "hidden":
		return s.Visibility.HiddenProjects[row.Key]
	case "gitlab":
		return row.Provider != config.GitHubProvider && (row.ProjectID > 0 || row.RemoteKey.Instance != "")
	case "github":
		return row.Provider == config.GitHubProvider
	case "local":
		return row.Repo.Present
	case "remote":
		return !row.Repo.Present
	case "issues":
		return ProjectIssue(&row)
	case "dirty":
		return row.Status("dirty")
	case "outdated":
		return row.Status("outdated")
	case "unassigned":
		return row.Assignment == nil
	case "workspace":
		return row.Assignment != nil
	default:
		return true
	}
}

func ProjectIssue(r *domain.Row) bool {
	g := r.Repo.Git
	return r.Repo.StatusError != "" || r.Repo.FetchError != "" || r.Operation != nil && (r.Operation.Status == domain.Failed || r.Operation.Status == domain.Interrupted) ||
		!r.Checking && !r.Repo.Present && r.Assignment != nil && r.Assignment.Managed || r.Repo.Present && g.Ahead > 0 && g.Behind > 0
}
