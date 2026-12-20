package tui

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type suggestion struct {
	entry
	value string
	caret int
}

// Keep the completed input separate from the label shown in the menu.
// A completion replaces only the token under the caret.
type inputToken struct {
	before, prefix, after string
}

func tokenAt(input string, caret int) inputToken {
	runes := []rune(input)
	caret = max(0, min(caret, len(runes)))
	start := 0
	quoted, escaped := false, false
	for i, r := range runes {
		switch {
		case escaped:
			escaped = false
		case quoted && r == '\\':
			escaped = true
		case r == '"':
			quoted = !quoted
		case unicode.IsSpace(r) && !quoted:
			if i >= caret {
				return inputToken{string(runes[:start]), string(runes[start:caret]), string(runes[i:])}
			}
			start = i + 1
		}
	}
	return inputToken{string(runes[:start]), string(runes[start:caret]), ""}
}

func (t inputToken) choice(label, description, token string) suggestion {
	before := t.before + token
	return suggestion{entry: entry{id: token, cells: []string{label, description}}, value: before + t.after, caret: utf8.RuneCountInString(before)}
}

func (m model) suggestions() []suggestion {
	if m.mode == "actions" || m.mode == "help" {
		return m.choices()
	}
	value, caret := m.input.Value(), m.input.Position()
	token := tokenAt(value, caret)
	if m.mode == "filter" {
		return m.filterSuggestions(token)
	}
	if before := strings.TrimSpace(token.before); before == "" || before == ":" {
		name := strings.TrimPrefix(token.prefix, ":")
		rows := m.commandEntries(name)
		var options []suggestion
		for _, row := range rows {
			next := token.before + row.command
			if row.command == "workspace" && token.after == "" {
				next += " "
			}
			options = append(options, suggestion{entry: row, value: next + token.after, caret: utf8.RuneCountInString(next)})
		}
		return options
	}
	args := strings.Fields(strings.TrimPrefix(strings.TrimSpace(token.before), ":"))
	switch name := args[0]; {
	case name == "workspace":
		start := strings.IndexFunc(value, unicode.IsSpace)
		if start < 0 {
			return nil
		}
		head := value[:start] + " "
		rest := strings.TrimSpace(value[start:])
		options := make([]suggestion, 0, len(m.workspaceNames()))
		for _, space := range m.workspaceNames() {
			if hasFoldPrefix(space, rest) {
				full := head + space
				options = append(options, suggestion{entry: entry{id: space, command: full, cells: []string{space, m.tr("Workspace")}},
					value: full, caret: utf8.RuneCountInString(full)})
			}
		}
		return options
	case name == "starred" && len(args) == 1:
		var options []suggestion
		for _, scope := range starScopes {
			if hasFoldPrefix(scope.name, token.prefix) {
				choice := token.choice(scope.name, scope.description, scope.name)
				choice.command = choice.value
				options = append(options, choice)
			}
		}
		return append(options, m.filterSuggestions(token)...)
	case hasProjects(name):
		return m.filterSuggestions(token)
	case m.settings.aliases[name] != "":
		target, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(m.settings.aliases[name]), ":"), " ")
		if hasProjects(target) {
			return m.filterSuggestions(token)
		}
	}
	return nil
}

func hasFoldPrefix(value, prefix string) bool {
	return strings.HasPrefix(strings.ToLower(value), strings.ToLower(prefix))
}

func (m model) filterSuggestions(token inputToken) []suggestion {
	var options []suggestion
	input, negated := strings.CutPrefix(token.prefix, "!")
	sign := ""
	if negated {
		sign = "!"
	}
	field, prefix, structured := strings.Cut(input, ":")
	if !structured {
		for _, candidate := range filterFields {
			if hasFoldPrefix(candidate, field) {
				options = append(options, token.choice(sign+candidate+":", m.tr("Filter field"), sign+candidate+":"))
			}
		}
		return options
	}
	var values []string
	field = strings.ToLower(field)
	switch field {
	case "provider":
		values = []string{"gitlab", "github"}
	case "branch":
		branches := map[string]bool{}
		for _, r := range m.snapshot.Rows {
			if r.Repo.Git.Branch != "" {
				branches[r.Repo.Git.Branch] = true
			}
		}
		values = sortedKeys(branches)
	case "instance":
		for _, instance := range m.snapshot.Instances {
			values = append(values, instance.Name)
		}
	case "workspace":
		values = m.workspaceNames()
	case "status":
		values = filterStatuses
	case "local", "archived":
		values = []string{"true", "false"}
	}
	prefix = strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(prefix, "\""), "\""), `\"`, `"`)
	for _, value := range values {
		if !hasFoldPrefix(value, prefix) {
			continue
		}
		exprValue := value
		if strings.IndexFunc(value, func(r rune) bool { return r == '"' || unicode.IsSpace(r) }) >= 0 {
			exprValue = strconv.Quote(value)
		}
		expr := sign + field + ":" + exprValue
		options = append(options, token.choice(expr, m.tr("Filter value"), expr))
	}
	return options
}

func (m model) currentSuggestion(rows []suggestion) (suggestion, bool) {
	choices := slices.DeleteFunc(slices.Clone(rows), func(item suggestion) bool { return item.section })
	if len(choices) == 0 {
		return suggestion{}, false
	}
	return choices[min(m.suggestionCursor, len(choices)-1)], true
}

func (m *model) pickSuggestion(key string) bool {
	switch key {
	case "down", "up", "pgdown", "pgup":
		if (key == "pgup" || key == "pgdown") && !m.searchWindow() {
			return false
		}
		choices := 0
		for _, item := range m.suggestions() {
			if !item.section {
				choices++
			}
		}
		delta := 1
		if key == "pgup" || key == "pgdown" {
			delta = max(1, m.height-footerHeight-4)
		}
		if key == "up" || key == "pgup" {
			delta = -delta
		}
		m.suggestionCursor = max(0, min(m.suggestionCursor+delta, choices-1))
		m.suggestionMoved = true
	case "tab":
		if choice, ok := m.currentSuggestion(m.suggestions()); ok {
			m.input.SetValue(choice.value)
			m.input.SetCursor(choice.caret)
			m.suggestionCursor, m.suggestionMoved = 0, false
		}
	default:
		return false
	}
	return true
}
