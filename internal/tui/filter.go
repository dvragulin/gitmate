package tui

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gitmate/internal/domain"
)

type expression struct {
	field, value            string
	boolean, exclude, fuzzy bool
}

var filterFields = []string{"instance", "workspace", "status", "local", "archived", "provider", "branch", "path"}

var filterStatuses = []string{
	"remote", "checking", "missing", "queued", "deleting", "cloning", "synced", "fetching", "pulling", "error", "stale",
	"offline", "local_only", "unlinked", "unavailable", "archived", "no_upstream", "detached", "dirty", "outdated", "ahead",
}

func parseFilter(text string) ([]expression, error) { return (&model{}).parseFilter(text) }

func (m *model) parseFilter(text string) ([]expression, error) {
	var filter []expression
	terms, err := filterTerms(strings.ToLower(text))
	if err != nil {
		return nil, errors.New(m.tr(err.Error()))
	}
	for _, term := range terms {
		term, exclude := strings.CutPrefix(term, "!")
		field, value, structured := strings.Cut(term, ":")
		if !structured {
			text, fuzzy := strings.CutPrefix(term, "~")
			if text == "" {
				return nil, errors.New(m.trf("enter a search term"))
			}
			filter = append(filter, expression{value: text, exclude: exclude, fuzzy: fuzzy})
			continue
		}
		if value == "" {
			return nil, errors.New(m.trf("filter %q requires a value", field))
		}
		expr := expression{field: field, value: value, exclude: exclude}
		switch field {
		case "instance", "workspace", "provider", "branch", "path":
		case "status":
			if !slices.Contains(filterStatuses, value) {
				return nil, errors.New(m.trf("unknown status %q", value))
			}
		case "local", "archived":
			if value != "true" && value != "false" {
				return nil, errors.New(m.trf("%s expects true or false", field))
			}
			expr.boolean, _ = strconv.ParseBool(value)
		default:
			return nil, errors.New(m.trf("unknown filter field %q", field))
		}
		filter = append(filter, expr)
	}
	return filter, nil
}

func matches(row domain.Row, filter []expression) bool { ok, _ := matchScore(row, filter); return ok }

func matchScore(row domain.Row, filter []expression) (bool, int) {
	rank := 0
	for _, expr := range filter {
		var match bool
		switch expr.field {
		case "instance":
			match = strings.EqualFold(row.SourceName(), expr.value)
		case "provider":
			match = strings.EqualFold(row.Provider, expr.value) || row.Provider == "" && expr.value == "gitlab"
		case "branch":
			match = strings.Contains(strings.ToLower(row.Repo.Git.Branch), expr.value)
		case "path":
			match = strings.Contains(strings.ToLower(row.LocalPath), expr.value)
		case "workspace":
			match = strings.EqualFold(row.Workspace(), expr.value)
		case "status":
			match = row.Status(expr.value)
		case "local":
			match = row.Repo.Present == expr.boolean
		case "archived":
			match = row.Archived == expr.boolean
		default:
			if expr.fuzzy {
				result, _ := fuzzy(row.NamespacePath, expr.value, false)
				match = result.Start >= 0
				if match && !expr.exclude {
					rank -= result.Score
				}
				break
			}
			words := []string{row.NamespacePath, row.Name, row.Path, row.LocalPath, row.Description}
			match = slices.ContainsFunc(words, func(s string) bool { return strings.Contains(strings.ToLower(s), expr.value) }) ||
				slices.ContainsFunc(row.Topics, func(s string) bool { return strings.Contains(strings.ToLower(s), expr.value) })
		}
		if match == expr.exclude {
			return false, 0
		}
	}
	return true, rank
}

func filterTerms(text string) ([]string, error) {
	var terms []string
	var term strings.Builder
	quoted, escaped := false, false
	for _, r := range text {
		switch {
		case escaped:
			if r != '"' && r != '\\' {
				term.WriteRune('\\')
			}
			term.WriteRune(r)
			escaped = false
		case quoted && r == '\\':
			escaped = true
		case r == '"':
			quoted = !quoted
		case unicode.IsSpace(r) && !quoted:
			if term.Len() > 0 {
				terms = append(terms, term.String())
				term.Reset()
			}
		default:
			term.WriteRune(r)
		}
	}
	if quoted {
		return nil, fmt.Errorf("unclosed quote in filter")
	}
	if term.Len() > 0 {
		terms = append(terms, term.String())
	}
	return terms, nil
}
