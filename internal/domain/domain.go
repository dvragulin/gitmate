package domain

import (
	"fmt"
	"strings"
	"time"
)

type Key struct {
	Instance  string `yaml:"instance"`
	ProjectID int64  `yaml:"project_id"`
}

func (k Key) String() string { return fmt.Sprintf("%s/%d", k.Instance, k.ProjectID) }

type Project struct {
	Key
	Starred, StarOnly                                                bool `json:"-"`
	Name, Path, NamespacePath, Namespace, Description, DefaultBranch string
	SSH, HTTP, Web, Visibility                                       string
	Provider                                                         string
	Archived, Available                                              bool
	LastActivity                                                     time.Time
	Topics                                                           []string
}

type Group struct {
	Instance             string
	ID                   int64
	Name, Path, FullPath string
	ParentID             int64
}

type Assignment struct {
	Key           `yaml:",inline"`
	Workspace     string `yaml:"workspace"`
	WorkspacePath string `yaml:"workspace_path"`
	LocalOnly     bool   `yaml:"local_only,omitempty"`
	NamespaceRoot string `yaml:"namespace_root,omitempty"`
	ProjectPath   string `yaml:"project_path,omitempty"`
	RelativePath  string `yaml:"relative_path"`
	Managed       bool   `yaml:"managed"`
	Origin        string `yaml:"origin,omitempty"`
}

type GitStatus struct {
	Branch, Upstream                  string
	Detached, Unborn, Dirty           bool
	Ahead, Behind, Changed, Untracked int
}

type Repository struct {
	Key
	Present                                bool
	Git                                    GitStatus
	StatusError, FetchStatus, FetchError   string
	LastFetch, LastFetchAttempt, NextFetch time.Time
	Failures                               int
}

type OpStatus string

const (
	Pending     OpStatus = "PENDING"
	Running     OpStatus = "RUNNING"
	Success     OpStatus = "SUCCESS"
	Failed      OpStatus = "FAILED"
	Cancelled   OpStatus = "CANCELLED"
	Interrupted OpStatus = "INTERRUPTED"
)

type Operation struct {
	ID int64
	Key
	Kind                       string
	Status                     OpStatus
	Created, Started, Finished time.Time
	Attempts                   int
	Error, Progress            string
}

type InstanceState struct {
	LastStarred                             time.Time
	Name, URL, Status, Error, Provider      string
	LastAttempt, LastSuccess, NextDiscovery time.Time
	Stale                                   bool
}

type Row struct {
	RemoteKey        Key
	Multiple         bool
	WorkspaceOffline bool
	Project
	Assignment                     *Assignment
	Repo                           Repository
	LocalPath                      string
	Stale, Checking, SourceOffline bool
	Operation                      *Operation
}

func (r Row) SourceName() string {
	if r.RemoteKey.Instance != "" {
		return r.RemoteKey.Instance
	}
	return r.Instance
}

func (r Row) Flags() []string {
	var flags []string
	if r.WorkspaceOffline {
		flags = append(flags, "OFFLINE")
	} else if r.Checking {
		flags = append(flags, "CHECKING")
	} else if !r.Repo.Present && r.Repo.StatusError == "" {
		if r.Assignment != nil && r.Assignment.Managed {
			flags = append(flags, "MISSING")
		} else {
			flags = append(flags, "REMOTE")
		}
	} else if r.Repo.Present && r.Repo.StatusError == "" {
		if r.ProjectID < 0 && r.RemoteKey.Instance == "" && r.Assignment != nil {
			if r.Assignment.LocalOnly {
				flags = append(flags, "LOCAL ONLY")
			} else {
				flags = append(flags, "UNLINKED")
			}
		}
		git := r.Repo.Git
		switch {
		case git.Detached:
			flags = append(flags, "DETACHED")
		case git.Upstream == "":
			flags = append(flags, "NO UPSTREAM")
		case git.Ahead == 0 && git.Behind == 0:
			flags = append(flags, "SYNCED")
		}
		if git.Ahead > 0 {
			flags = append(flags, fmt.Sprintf("↑%d", git.Ahead))
		}
		if git.Behind > 0 {
			flags = append(flags, fmt.Sprintf("↓%d", git.Behind))
		}
		if git.Dirty {
			flags = append(flags, "*")
		}
	}
	if r.Stale {
		flags = append(flags, "STALE")
	}
	if !r.Available {
		flags = append(flags, "UNAVAILABLE")
	}
	if r.Archived {
		flags = append(flags, "ARCHIVED")
	}
	if r.Operation != nil {
		switch {
		case r.Operation.Status == Pending:
			flags = append(flags, "QUEUED")
		case r.Operation.Status == Running && r.Operation.Kind == "clone":
			flags = append(flags, "CLONING")
		case r.Operation.Status == Running && r.Operation.Kind == "fetch":
			flags = append(flags, "FETCHING")
		case r.Operation.Status == Running && r.Operation.Kind == "delete":
			flags = append(flags, "DELETING")
		case r.Operation.Status == Running && r.Operation.Kind == "pull":
			flags = append(flags, "PULLING")
		}
	}
	if r.Repo.StatusError != "" || r.Repo.FetchError != "" ||
		(r.Operation != nil && (r.Operation.Status == Failed || r.Operation.Status == Interrupted)) {
		flags = append(flags, "ERROR")
	}
	return flags
}

func (r Row) Workspace() string {
	if r.Assignment != nil {
		return r.Assignment.Workspace
	}
	return ""
}

func (r Row) Status(name string) bool {
	switch name {
	case "dirty":
		return r.Repo.Present && r.Repo.Git.Dirty
	case "outdated":
		return r.Repo.Present && r.Repo.Git.Behind > 0
	case "ahead":
		return r.Repo.Present && r.Repo.Git.Ahead > 0
	}
	for _, flag := range r.Flags() {
		if strings.ReplaceAll(strings.ToLower(flag), " ", "_") == name {
			return true
		}
	}
	return false
}
