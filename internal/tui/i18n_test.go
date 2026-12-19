package tui

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTranslationCatalog(t *testing.T) {
	// English text is the lookup key. Decode as a stream to catch duplicate keys.
	dec := json.NewDecoder(bytes.NewReader(russianJSON))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	format := regexp.MustCompile("%.")
	var english, russianUI model
	english.settings.ui.Language = "en"
	russianUI.settings.ui.Language = "ru"
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		key := tok.(string)
		var ru string
		if err := dec.Decode(&ru); err != nil {
			t.Fatal(err)
		}
		if seen[key] || strings.TrimSpace(key) == "" || strings.TrimSpace(ru) == "" {
			t.Errorf("duplicate or empty translation for %q", key)
		}
		seen[key] = true
		if english.tr(key) != key || russianUI.tr(key) != ru {
			t.Errorf("language lookup for %q", key)
		}
		if !slices.Equal(format.FindAllString(key, -1), format.FindAllString(ru, -1)) {
			t.Errorf("format mismatch for %q", key)
		}
	}
	// Check literal calls separately from dynamic labels and repository data.
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fs := token.NewFileSet()
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fs, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "tr" && sel.Sel.Name != "trf") {
				return true
			}
			arg, ok := call.Args[0].(*ast.BasicLit)
			if !ok || arg.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(arg.Value)
			if err != nil || !seen[key] {
				t.Errorf("%v: missing translation for %q", fs.Position(arg.Pos()), key)
			}
			if sel.Sel.Name == "trf" && !call.Ellipsis.IsValid() && len(format.FindAllString(strings.ReplaceAll(key, "%%", ""), -1)) != len(call.Args)-1 {
				t.Errorf("%v: wrong number of format arguments for %q", fs.Position(arg.Pos()), key)
			}
			return true
		})
	}
}
